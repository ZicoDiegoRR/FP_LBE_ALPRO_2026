package crypto

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
)

// KeyWrapPrefixV1 menandai ciphertext kunci yang dienkripsi menggunakan
// skema versi 1 (AES-256-GCM + Base64). Prefix ini membedakan kunci terenkripsi
// dari data plaintext lama sekaligus memudahkan rotasi Master Key di masa depan.
const KeyWrapPrefixV1 = "v1:"

// IsWrappedKey memeriksa apakah string kunci sudah dibungkus dengan skema keywrap.
func IsWrappedKey(value string) bool {
	return strings.HasPrefix(value, KeyWrapPrefixV1)
}

// WrapKey mengenkripsi kunci sensitif (mis. RSA Private Key PEM atau per-file AES key)
// menggunakan Master Key / KEK 32-byte berbasis AES-256-GCM.
// Output berformat "v1:<base64(nonce || ciphertext || gcm_tag)>".
func WrapKey(plain []byte, masterKey []byte) (string, error) {
	if len(plain) == 0 {
		return "", errors.New("data kunci yang akan dienkripsi tidak boleh kosong")
	}
	if len(masterKey) != 32 {
		return "", errors.New("master key (KEK) harus berukuran 32 byte untuk AES-256-GCM")
	}

	ciphertext, err := EncryptAES(plain, masterKey)
	if err != nil {
		return "", fmt.Errorf("gagal membungkus kunci dengan KEK: %w", err)
	}

	return KeyWrapPrefixV1 + base64.StdEncoding.EncodeToString(ciphertext), nil
}

// UnwrapKey mendekripsi string kunci hasil WrapKey menggunakan Master Key / KEK 32-byte.
// Jika input tidak memiliki prefix versi ("v1:"), fungsi melakukan fallback aman
// dengan mengembalikan byte data asli untuk kompatibilitas data plaintext lama di DB.
func UnwrapKey(wrapped string, masterKey []byte) ([]byte, error) {
	if wrapped == "" {
		return nil, errors.New("data kunci terbungkus tidak boleh kosong")
	}

	// Fallback aman untuk data lama yang belum terenkripsi (tanpa prefix versi)
	if !strings.HasPrefix(wrapped, KeyWrapPrefixV1) {
		return []byte(wrapped), nil
	}

	if len(masterKey) != 32 {
		return nil, errors.New("master key (KEK) harus berukuran 32 byte untuk AES-256-GCM")
	}

	encoded := strings.TrimPrefix(wrapped, KeyWrapPrefixV1)
	cipherBytes, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("format base64 kunci terbungkus tidak valid: %w", err)
	}

	plain, err := DecryptAES(cipherBytes, masterKey)
	if err != nil {
		return nil, fmt.Errorf("gagal membuka kunci dengan KEK: %w", err)
	}

	return plain, nil
}
