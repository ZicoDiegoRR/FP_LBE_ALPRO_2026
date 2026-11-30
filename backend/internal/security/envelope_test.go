package security

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io"
	"testing"
)

func newTestManager(t *testing.T) *EnvelopeManager {
	t.Helper()
	key := make([]byte, AES256KeySize)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		t.Fatal(err)
	}
	mgr, err := NewEnvelopeManagerFromBase64(base64.StdEncoding.EncodeToString(key), "v1")
	if err != nil {
		t.Fatal(err)
	}
	return mgr
}

func TestEnvelopeRoundTripAndTamperChecks(t *testing.T) {
	mgr := newTestManager(t)
	plaintext := []byte("Dokumen rahasia PMO: KTP & Surat Tugas 1234567890")
	aad := "owner:1:vault_test"

	pkg, err := mgr.EncryptFile(plaintext, aad)
	if err != nil {
		t.Fatalf("EncryptFile gagal: %v", err)
	}
	if !bytes.HasPrefix(pkg.CipherBlob, []byte(EnvelopeMagic)) {
		t.Fatalf("header magic tidak sesuai")
	}

	// 1. Dekripsi valid
	got, err := mgr.DecryptFile(pkg.CipherBlob, pkg.WrappedDEK, pkg.DEKNonce, aad)
	if err != nil {
		t.Fatalf("DecryptFile valid gagal: %v", err)
	}
	if !bytes.Equal(got, plaintext) {
		t.Fatalf("plaintext tidak cocok")
	}

	// 2. Perubahan 1 bit pada ciphertext -> gagal autentikasi
	tamperedBlob := append([]byte(nil), pkg.CipherBlob...)
	tamperedBlob[len(tamperedBlob)-1] ^= 0x01
	if _, err := mgr.DecryptFile(tamperedBlob, pkg.WrappedDEK, pkg.DEKNonce, aad); !errors.Is(err, ErrDecryptionFailed) {
		t.Fatalf("seharusnya gagal pada ciphertext yang diubah, got: %v", err)
	}

	// 3. Nonce tidak valid -> gagal autentikasi
	badNonce := append([]byte(nil), pkg.DEKNonce...)
	badNonce[0] ^= 0xFF
	if _, err := mgr.DecryptFile(pkg.CipherBlob, pkg.WrappedDEK, badNonce, aad); !errors.Is(err, ErrDecryptionFailed) {
		t.Fatalf("seharusnya gagal pada nonce tidak valid, got: %v", err)
	}

	// 4. AAD berbeda -> gagal autentikasi
	if _, err := mgr.DecryptFile(pkg.CipherBlob, pkg.WrappedDEK, pkg.DEKNonce, "owner:2:vault_test"); !errors.Is(err, ErrDecryptionFailed) {
		t.Fatalf("seharusnya gagal pada AAD berbeda, got: %v", err)
	}
}

func TestX25519ShareRoundTrip(t *testing.T) {
	ownerPub, ownerEncPriv, ownerNonce, ownerSalt, err := GenerateEncryptedKeypair("pass-pemilik")
	if err != nil {
		t.Fatal(err)
	}
	recipPub, recipEncPriv, recipNonce, recipSalt, err := GenerateEncryptedKeypair("pass-penerima")
	if err != nil {
		t.Fatal(err)
	}

	info := "pmo-share-doc-42"
	ownerWrapKey, err := DeriveShareWrapKey(ownerEncPriv, ownerNonce, ownerSalt, "pass-pemilik", recipPub, info)
	if err != nil {
		t.Fatalf("owner DeriveShareWrapKey gagal: %v", err)
	}
	recipWrapKey, err := DeriveShareWrapKey(recipEncPriv, recipNonce, recipSalt, "pass-penerima", ownerPub, info)
	if err != nil {
		t.Fatalf("recipient DeriveShareWrapKey gagal: %v", err)
	}
	if !bytes.Equal(ownerWrapKey, recipWrapKey) {
		t.Fatalf("shared wrap key X25519 tidak identik")
	}

	// Passphrase salah -> gagal
	if _, err := DeriveShareWrapKey(recipEncPriv, recipNonce, recipSalt, "pass-salah", ownerPub, info); !errors.Is(err, ErrShareCrypto) {
		t.Fatalf("seharusnya gagal dengan passphrase salah, got: %v", err)
	}
}
