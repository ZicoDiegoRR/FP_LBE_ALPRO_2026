package security

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
)

const (
	EnvelopeMagic   = "PMOE"
	FormatVersionV1 = byte(0x01)
	AlgAES256GCM    = byte(0x01)
	GCMNonceSize    = 12
	AES256KeySize   = 32
	HeaderSizeV1    = 4 + 1 + 1 + 1 + GCMNonceSize // 19 byte
)

var (
	ErrInvalidMasterKey = errors.New("master key harus 32 byte (AES-256)")
	ErrInvalidFormat    = errors.New("format berkas terenkripsi tidak valid")
	ErrDecryptionFailed = errors.New("dekripsi atau autentikasi berkas gagal")
)

type EncryptedPackage struct {
	CipherBlob []byte
	WrappedDEK []byte
	DEKNonce   []byte
	FileNonce  []byte
	KeyVersion string
}

type EnvelopeManager struct {
	kek        []byte
	keyVersion string
}

func NewEnvelopeManagerFromBase64(b64Key, keyVersion string) (*EnvelopeManager, error) {
	raw, err := base64.StdEncoding.DecodeString(b64Key)
	if err != nil || len(raw) != AES256KeySize {
		return nil, ErrInvalidMasterKey
	}
	if keyVersion == "" {
		keyVersion = "v1"
	}
	kekCopy := make([]byte, AES256KeySize)
	copy(kekCopy, raw)
	clear(raw)
	return &EnvelopeManager{kek: kekCopy, keyVersion: keyVersion}, nil
}

// EncryptFile mengenkripsi plaintext dengan DEK acak unik lalu membungkus DEK dengan KEK.
func (m *EnvelopeManager) EncryptFile(plaintext []byte, aad string) (*EncryptedPackage, error) {
	dek := make([]byte, AES256KeySize)
	if _, err := io.ReadFull(rand.Reader, dek); err != nil {
		return nil, err
	}
	defer clear(dek)

	fileNonce := make([]byte, GCMNonceSize)
	if _, err := io.ReadFull(rand.Reader, fileNonce); err != nil {
		return nil, err
	}

	ciphertext, err := SealAESGCM(dek, fileNonce, plaintext, []byte(aad))
	if err != nil {
		return nil, err
	}

	dekNonce := make([]byte, GCMNonceSize)
	if _, err := io.ReadFull(rand.Reader, dekNonce); err != nil {
		return nil, err
	}

	wrappedDEK, err := SealAESGCM(m.kek, dekNonce, dek, []byte(aad))
	if err != nil {
		return nil, err
	}

	blob := make([]byte, 0, HeaderSizeV1+len(ciphertext))
	blob = append(blob, []byte(EnvelopeMagic)...)
	blob = append(blob, FormatVersionV1, AlgAES256GCM, byte(GCMNonceSize))
	blob = append(blob, fileNonce...)
	blob = append(blob, ciphertext...)

	return &EncryptedPackage{
		CipherBlob: blob,
		WrappedDEK: wrappedDEK,
		DEKNonce:   dekNonce,
		FileNonce:  fileNonce,
		KeyVersion: m.keyVersion,
	}, nil
}

// DecryptFile membuka wrapped DEK lalu mendekripsi dan memverifikasi tag GCM berkas.
func (m *EnvelopeManager) DecryptFile(cipherBlob, wrappedDEK, dekNonce []byte, aad string) ([]byte, error) {
	dek, err := m.UnwrapDEK(wrappedDEK, dekNonce, aad)
	if err != nil {
		return nil, err
	}
	defer clear(dek)

	return DecryptBlobWithDEK(cipherBlob, dek, aad)
}

// KeyVersion mengembalikan versi master key aktif
func (m *EnvelopeManager) KeyVersion() string {
	return m.keyVersion
}

// WrapDEK membungkus DEK sembarang menggunakan KEK master
func (m *EnvelopeManager) WrapDEK(dek []byte, aad string) (wrappedDEK, dekNonce []byte, err error) {
	dekNonce = make([]byte, GCMNonceSize)
	if _, err := io.ReadFull(rand.Reader, dekNonce); err != nil {
		return nil, nil, err
	}
	wrappedDEK, err = SealAESGCM(m.kek, dekNonce, dek, []byte(aad))
	return wrappedDEK, dekNonce, err
}

// UnwrapDEK membuka DEK memakai KEK untuk keperluan otorisasi berbagi oleh pemilik.
func (m *EnvelopeManager) UnwrapDEK(wrappedDEK, dekNonce []byte, aad string) ([]byte, error) {
	dek, err := OpenAESGCM(m.kek, dekNonce, wrappedDEK, []byte(aad))
	if err != nil {
		return nil, fmt.Errorf("%w: gagal membuka kunci data", ErrDecryptionFailed)
	}
	return dek, nil
}

// DecryptBlobWithDEK mendekripsi berkas menggunakan DEK plaintext di memori.
func DecryptBlobWithDEK(cipherBlob, dek []byte, aad string) ([]byte, error) {
	if len(cipherBlob) < HeaderSizeV1+16 {
		return nil, ErrInvalidFormat
	}
	if string(cipherBlob[0:4]) != EnvelopeMagic || cipherBlob[4] != FormatVersionV1 || cipherBlob[5] != AlgAES256GCM {
		return nil, ErrInvalidFormat
	}
	nonceLen := int(cipherBlob[6])
	if nonceLen != GCMNonceSize || len(cipherBlob) < 7+nonceLen+16 {
		return nil, ErrInvalidFormat
	}

	fileNonce := cipherBlob[7 : 7+nonceLen]
	ciphertextWithTag := cipherBlob[7+nonceLen:]

	plaintext, err := OpenAESGCM(dek, fileNonce, ciphertextWithTag, []byte(aad))
	if err != nil {
		return nil, ErrDecryptionFailed
	}
	return plaintext, nil
}

func SealAESGCM(key, nonce, plaintext, aad []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(nonce) != gcm.NonceSize() {
		return nil, ErrInvalidFormat
	}
	return gcm.Seal(nil, nonce, plaintext, aad), nil
}

func OpenAESGCM(key, nonce, ciphertext, aad []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, ErrDecryptionFailed
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, ErrDecryptionFailed
	}
	if len(nonce) != gcm.NonceSize() {
		return nil, ErrDecryptionFailed
	}
	pt, err := gcm.Open(nil, nonce, ciphertext, aad)
	if err != nil {
		return nil, ErrDecryptionFailed
	}
	return pt, nil
}
