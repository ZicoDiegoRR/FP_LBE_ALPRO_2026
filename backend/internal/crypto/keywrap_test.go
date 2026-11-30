package crypto

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"strings"
	"testing"
)

func TestWrapUnwrapKey_AESKey(t *testing.T) {
	masterKey := []byte("12345678901234567890123456789012") // 32 byte KEK
	perFileKey := make([]byte, 32)
	if _, err := rand.Read(perFileKey); err != nil {
		t.Fatalf("gagal membuat per-file key acak: %v", err)
	}

	wrapped, err := WrapKey(perFileKey, masterKey)
	if err != nil {
		t.Fatalf("WrapKey gagal: %v", err)
	}

	if !IsWrappedKey(wrapped) {
		t.Fatalf("hasil WrapKey harus diawali prefix %q, dapat: %s", KeyWrapPrefixV1, wrapped)
	}

	unwrapped, err := UnwrapKey(wrapped, masterKey)
	if err != nil {
		t.Fatalf("UnwrapKey gagal: %v", err)
	}

	if !bytes.Equal(perFileKey, unwrapped) {
		t.Fatalf("hasil UnwrapKey tidak cocok dengan per-file key asli")
	}
}

func TestWrapUnwrapKey_RSAPrivateKeyPEM(t *testing.T) {
	masterKey := []byte("abcdefghijklmnopqrstuvwxyz123456") // 32 byte KEK

	_, privPEM, err := GenerateRSAKeyPair()
	if err != nil {
		t.Fatalf("GenerateRSAKeyPair gagal: %v", err)
	}

	wrapped, err := WrapKey([]byte(privPEM), masterKey)
	if err != nil {
		t.Fatalf("WrapKey untuk RSA private key gagal: %v", err)
	}

	if strings.Contains(wrapped, "BEGIN RSA PRIVATE KEY") {
		t.Fatalf("RSA private key masih terlihat dalam plaintext pada hasil WrapKey")
	}

	unwrapped, err := UnwrapKey(wrapped, masterKey)
	if err != nil {
		t.Fatalf("UnwrapKey untuk RSA private key gagal: %v", err)
	}

	if string(unwrapped) != privPEM {
		t.Fatalf("RSA private key hasil UnwrapKey tidak cocok dengan PEM asli")
	}
}

func TestWrapKey_NonDeterministic(t *testing.T) {
	masterKey := []byte("12345678901234567890123456789012")
	secret := []byte("kunci-simetris-32-byte-contoh-01")

	w1, err := WrapKey(secret, masterKey)
	if err != nil {
		t.Fatalf("WrapKey #1 gagal: %v", err)
	}
	w2, err := WrapKey(secret, masterKey)
	if err != nil {
		t.Fatalf("WrapKey #2 gagal: %v", err)
	}

	if w1 == w2 {
		t.Fatalf("WrapKey seharusnya non-deterministik karena menggunakan random GCM nonce")
	}
}

func TestWrapUnwrapKey_WrongMasterKey(t *testing.T) {
	masterKeyA := []byte("AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA")
	masterKeyB := []byte("BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB")
	secret := []byte("rahasia-kunci-file-yang-penting!")

	wrapped, err := WrapKey(secret, masterKeyA)
	if err != nil {
		t.Fatalf("WrapKey gagal: %v", err)
	}

	if _, err := UnwrapKey(wrapped, masterKeyB); err == nil {
		t.Fatalf("UnwrapKey seharusnya gagal ketika masterKey salah")
	}
}

func TestWrapUnwrapKey_TamperedCiphertext(t *testing.T) {
	masterKey := []byte("12345678901234567890123456789012")
	secret := []byte("rahasia-kunci-file-yang-penting!")

	wrapped, err := WrapKey(secret, masterKey)
	if err != nil {
		t.Fatalf("WrapKey gagal: %v", err)
	}

	rawBytes, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(wrapped, KeyWrapPrefixV1))
	if err != nil {
		t.Fatalf("decode base64 gagal: %v", err)
	}
	// Ubah 1 bit di tengah ciphertext
	rawBytes[len(rawBytes)-1] ^= 0xFF
	tampered := KeyWrapPrefixV1 + base64.StdEncoding.EncodeToString(rawBytes)

	if _, err := UnwrapKey(tampered, masterKey); err == nil {
		t.Fatalf("UnwrapKey seharusnya mendeteksi tampering melalui GCM auth tag")
	}
}

func TestWrapUnwrapKey_InvalidInputs(t *testing.T) {
	validMaster := []byte("12345678901234567890123456789012")
	shortMaster := []byte("terlalu-pendek")

	if _, err := WrapKey(nil, validMaster); err == nil {
		t.Fatalf("WrapKey seharusnya menolak plaintext kosong")
	}
	if _, err := WrapKey([]byte("abc"), shortMaster); err == nil {
		t.Fatalf("WrapKey seharusnya menolak masterKey != 32 byte")
	}
	if _, err := UnwrapKey("", validMaster); err == nil {
		t.Fatalf("UnwrapKey seharusnya menolak string kosong")
	}
	if _, err := UnwrapKey(KeyWrapPrefixV1+"!!!not-base64!!!", validMaster); err == nil {
		t.Fatalf("UnwrapKey seharusnya menolak base64 rusak")
	}
	if _, err := UnwrapKey(KeyWrapPrefixV1+"AAAA", shortMaster); err == nil {
		t.Fatalf("UnwrapKey seharusnya menolak masterKey != 32 byte")
	}
}

func TestWrapUnwrapKey_LegacyPlaintextFallback(t *testing.T) {
	masterKey := []byte("12345678901234567890123456789012")
	legacyPEM := "-----BEGIN RSA PRIVATE KEY-----\nLEGACYDATA\n-----END RSA PRIVATE KEY-----"

	if IsWrappedKey(legacyPEM) {
		t.Fatalf("data legacy tanpa prefix tidak boleh dianggap wrapped")
	}

	unwrapped, err := UnwrapKey(legacyPEM, masterKey)
	if err != nil {
		t.Fatalf("UnwrapKey fallback gagal: %v", err)
	}
	if string(unwrapped) != legacyPEM {
		t.Fatalf("hasil fallback tidak cocok dengan data legacy")
	}
}
