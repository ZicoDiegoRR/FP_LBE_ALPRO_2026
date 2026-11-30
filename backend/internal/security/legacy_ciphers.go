package security

import (
	"bytes"
	"crypto/cipher"
	"crypto/des"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rc4"
	"crypto/sha256"
	"errors"
	"io"
)

// ============================================================================
// PERINGATAN KEAMANAN AKADEMIK:
// DES (Data Encryption Standard) dan RC4 (Rivest Cipher 4) adalah cipher usang
// yang telah terbukti rentan secara kriptoanalisis (56-bit effective key pada DES,
// dan statistical bias/invariance weakness pada RC4, RFC 7465).
//
// Implementasi berikut disediakan KHUSUS untuk pemenuhan tugas akademik (Tugas 1)
// sebagai bahan perbandingan dan demonstrasi langsung.
// SISTEM PRODUKSI TIDAK BOLEH MENGGUNAKAN DES ATAU RC4 UNTUK DATA PRODUKSI.
// Untuk data produksi sebenarnya, selalu gunakan AES-256-GCM (Envelope Encryption).
// ============================================================================

var (
	ErrCiphertextTooShort = errors.New("ciphertext terlalu pendek")
	ErrHMACFailed         = errors.New("autentikasi integritas data (HMAC) gagal")
	ErrInvalidPadding     = errors.New("padding PKCS#7 tidak valid")
)

// DeriveLegacyKeys membagi DEK menjadi kunci enkripsi simetris dan kunci integritas HMAC
func DeriveLegacyKeys(dek []byte, alg string) (encKey, macKey []byte) {
	h := sha256.New()
	h.Write(dek)
	h.Write([]byte(alg))
	digest := h.Sum(nil)

	if alg == "DES" {
		encKey = digest[:8]   // DES membutuhkan kunci tepat 8 byte (64-bit, 56-bit efektif)
		macKey = digest[8:24] // 16 byte untuk HMAC-SHA256
	} else { // RC4
		encKey = digest[:16]  // 16 byte untuk RC4
		macKey = digest[16:]  // 16 byte untuk HMAC-SHA256
	}
	return
}

// EncryptDESCBC mengenkripsi plaintext menggunakan DES-CBC dengan random IV dan PKCS#7 padding,
// serta menambahkan tag autentikasi HMAC-SHA256 (Encrypt-then-MAC).
func EncryptDESCBC(dek, plaintext []byte) ([]byte, error) {
	encKey, macKey := DeriveLegacyKeys(dek, "DES")
	block, err := des.NewCipher(encKey)
	if err != nil {
		return nil, err
	}

	padded := pkcs7Pad(plaintext, des.BlockSize)
	iv := make([]byte, des.BlockSize)
	if _, err := io.ReadFull(rand.Reader, iv); err != nil {
		return nil, err
	}

	ciphertext := make([]byte, len(padded))
	mode := cipher.NewCBCEncrypter(block, iv)
	mode.CryptBlocks(ciphertext, padded)

	// Format payload: [IV 8B] + [Ciphertext NB]
	payload := append(iv, ciphertext...)
	// Tambahkan HMAC-SHA256 (Encrypt-then-MAC)
	tag := computeHMAC(macKey, payload)
	return append(payload, tag...), nil
}

// DecryptDESCBC memverifikasi HMAC dan mendekripsi berkas DES-CBC.
func DecryptDESCBC(dek, blob []byte) ([]byte, error) {
	const hmacSize = sha256.Size
	minLen := des.BlockSize + des.BlockSize + hmacSize
	if len(blob) < minLen {
		return nil, ErrCiphertextTooShort
	}

	encKey, macKey := DeriveLegacyKeys(dek, "DES")
	payloadEnd := len(blob) - hmacSize
	payload := blob[:payloadEnd]
	expectedTag := blob[payloadEnd:]

	// 1. Verifikasi HMAC
	actualTag := computeHMAC(macKey, payload)
	if !hmac.Equal(actualTag, expectedTag) {
		return nil, ErrHMACFailed
	}

	// 2. Dekripsi DES-CBC
	iv := payload[:des.BlockSize]
	ct := payload[des.BlockSize:]
	if len(ct)%des.BlockSize != 0 {
		return nil, errors.New("panjang blok DES tidak valid")
	}

	block, err := des.NewCipher(encKey)
	if err != nil {
		return nil, err
	}

	ptPadded := make([]byte, len(ct))
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(ptPadded, ct)

	return pkcs7Unpad(ptPadded, des.BlockSize)
}

// EncryptRC4 mengenkripsi plaintext menggunakan stream cipher RC4 dengan nonce dinamis,
// serta menambahkan tag autentikasi HMAC-SHA256 (Encrypt-then-MAC).
func EncryptRC4(dek, plaintext []byte) ([]byte, error) {
	encKey, macKey := DeriveLegacyKeys(dek, "RC4")

	nonce := make([]byte, 16)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}

	// Turunkan session key dari kunci utama + nonce untuk mencegah reuse keystream
	h := sha256.New()
	h.Write(encKey)
	h.Write(nonce)
	sessionKey := h.Sum(nil)[:16]

	c, err := rc4.NewCipher(sessionKey)
	if err != nil {
		return nil, err
	}

	ct := make([]byte, len(plaintext))
	c.XORKeyStream(ct, plaintext)

	payload := append(nonce, ct...)
	tag := computeHMAC(macKey, payload)
	return append(payload, tag...), nil
}

// DecryptRC4 memverifikasi HMAC dan mendekripsi berkas RC4.
func DecryptRC4(dek, blob []byte) ([]byte, error) {
	const nonceSize = 16
	const hmacSize = sha256.Size
	if len(blob) < nonceSize+hmacSize {
		return nil, ErrCiphertextTooShort
	}

	encKey, macKey := DeriveLegacyKeys(dek, "RC4")
	payloadEnd := len(blob) - hmacSize
	payload := blob[:payloadEnd]
	expectedTag := blob[payloadEnd:]

	if !hmac.Equal(computeHMAC(macKey, payload), expectedTag) {
		return nil, ErrHMACFailed
	}

	nonce := payload[:nonceSize]
	ct := payload[nonceSize:]

	h := sha256.New()
	h.Write(encKey)
	h.Write(nonce)
	sessionKey := h.Sum(nil)[:16]

	c, err := rc4.NewCipher(sessionKey)
	if err != nil {
		return nil, err
	}

	pt := make([]byte, len(ct))
	c.XORKeyStream(pt, ct)
	return pt, nil
}

func computeHMAC(key, data []byte) []byte {
	m := hmac.New(sha256.New, key)
	m.Write(data)
	return m.Sum(nil)
}

func pkcs7Pad(data []byte, blockSize int) []byte {
	pad := blockSize - (len(data) % blockSize)
	return append(append([]byte(nil), data...), bytes.Repeat([]byte{byte(pad)}, pad)...)
}

func pkcs7Unpad(data []byte, blockSize int) ([]byte, error) {
	if len(data) == 0 || len(data)%blockSize != 0 {
		return nil, ErrInvalidPadding
	}
	pad := int(data[len(data)-1])
	if pad == 0 || pad > blockSize {
		return nil, ErrInvalidPadding
	}
	for i := len(data) - pad; i < len(data); i++ {
		if data[i] != byte(pad) {
			return nil, ErrInvalidPadding
		}
	}
	return data[:len(data)-pad], nil
}
