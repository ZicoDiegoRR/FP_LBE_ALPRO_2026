package security

import (
	"crypto/ecdh"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"io"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/hkdf"
)

var ErrShareCrypto = errors.New("operasi kunci berbagi gagal")

// DeriveKeyFromPassphrase menurunkan kunci 32-byte dari passphrase pengguna memakai Argon2id.
func DeriveKeyFromPassphrase(passphrase string, salt []byte) []byte {
	return argon2.IDKey([]byte(passphrase), salt, 1, 64*1024, 4, AES256KeySize)
}

// GenerateEncryptedKeypair membuat X25519 keypair dan mengenkripsi private key sebelum disimpan.
func GenerateEncryptedKeypair(passphrase string) (pubKey, encPriv, privNonce, salt []byte, err error) {
	priv, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	privBytes := priv.Bytes()
	defer clear(privBytes)

	salt = make([]byte, 16)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return nil, nil, nil, nil, err
	}
	kek := DeriveKeyFromPassphrase(passphrase, salt)
	defer clear(kek)

	privNonce = make([]byte, GCMNonceSize)
	if _, err := io.ReadFull(rand.Reader, privNonce); err != nil {
		return nil, nil, nil, nil, err
	}
	encPriv, err = SealAESGCM(kek, privNonce, privBytes, []byte("pmo-x25519-priv"))
	if err != nil {
		return nil, nil, nil, nil, err
	}
	return priv.PublicKey().Bytes(), encPriv, privNonce, salt, nil
}

// DeriveShareWrapKey menghitung shared secret X25519 + HKDF-SHA256 untuk membungkus/membuka DEK.
func DeriveShareWrapKey(myEncPriv, myPrivNonce, mySalt []byte, passphrase string, peerPubBytes []byte, info string) ([]byte, error) {
	kek := DeriveKeyFromPassphrase(passphrase, mySalt)
	defer clear(kek)

	privBytes, err := OpenAESGCM(kek, myPrivNonce, myEncPriv, []byte("pmo-x25519-priv"))
	if err != nil {
		return nil, ErrShareCrypto
	}
	defer clear(privBytes)

	myPriv, err := ecdh.X25519().NewPrivateKey(privBytes)
	if err != nil {
		return nil, ErrShareCrypto
	}
	peerPub, err := ecdh.X25519().NewPublicKey(peerPubBytes)
	if err != nil {
		return nil, ErrShareCrypto
	}

	shared, err := myPriv.ECDH(peerPub)
	if err != nil {
		return nil, ErrShareCrypto
	}
	defer clear(shared)

	wrapKey := make([]byte, AES256KeySize)
	r := hkdf.New(sha256.New, shared, nil, []byte(info))
	if _, err := io.ReadFull(r, wrapKey); err != nil {
		return nil, ErrShareCrypto
	}
	return wrapKey, nil
}
