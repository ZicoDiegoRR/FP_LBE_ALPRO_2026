package security

import (
	"bytes"
	"crypto/rand"
	"testing"
)

func TestLegacyCiphersRoundTripAndTamper(t *testing.T) {
	dek := make([]byte, 32)
	_, _ = rand.Read(dek)

	plaintext := []byte("Dokumen Rahasia PMO - Pengujian Akademik Cipher Legacy (DES & RC4)")

	// 1. DES-CBC-HMAC
	t.Run("DES-CBC-HMAC", func(t *testing.T) {
		ciphertext, err := EncryptDESCBC(dek, plaintext)
		if err != nil {
			t.Fatalf("gagal enkripsi DES: %v", err)
		}
		if bytes.Equal(ciphertext, plaintext) {
			t.Fatal("ciphertext sama dengan plaintext")
		}

		decrypted, err := DecryptDESCBC(dek, ciphertext)
		if err != nil {
			t.Fatalf("gagal dekripsi DES: %v", err)
		}
		if !bytes.Equal(decrypted, plaintext) {
			t.Fatalf("hasil dekripsi tidak sama: got %s, want %s", string(decrypted), string(plaintext))
		}

		// Uji tamper
		tampered := append([]byte(nil), ciphertext...)
		tampered[len(tampered)-5] ^= 0xFF
		_, err = DecryptDESCBC(dek, tampered)
		if err == nil {
			t.Fatal("dekripsi dengan data tertamper harus gagal HMAC")
		}
	})

	// 2. RC4-HMAC
	t.Run("RC4-HMAC", func(t *testing.T) {
		ciphertext, err := EncryptRC4(dek, plaintext)
		if err != nil {
			t.Fatalf("gagal enkripsi RC4: %v", err)
		}
		if bytes.Equal(ciphertext, plaintext) {
			t.Fatal("ciphertext sama dengan plaintext")
		}

		decrypted, err := DecryptRC4(dek, ciphertext)
		if err != nil {
			t.Fatalf("gagal dekripsi RC4: %v", err)
		}
		if !bytes.Equal(decrypted, plaintext) {
			t.Fatalf("hasil dekripsi tidak sama: got %s, want %s", string(decrypted), string(plaintext))
		}

		// Uji tamper
		tampered := append([]byte(nil), ciphertext...)
		tampered[len(tampered)-3] ^= 0xAA
		_, err = DecryptRC4(dek, tampered)
		if err == nil {
			t.Fatal("dekripsi dengan data tertamper harus gagal HMAC")
		}
	})
}
