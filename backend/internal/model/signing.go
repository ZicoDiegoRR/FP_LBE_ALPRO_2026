package model

type SigningKey struct {
	UserID              int64  `json:"user_id"`
	Algorithm           string `json:"algorithm"`
	PublicKeyPEM        string `json:"public_key_pem"`
	EncryptedPrivateKey []byte `json:"-"`
	PrivNonce           []byte `json:"-"`
	KDFSalt             []byte `json:"-"`
	CreatedAt           string `json:"created_at"`
}

type PDFSignatureRecord struct {
	ID           int64  `json:"id"`
	SignerID     int64  `json:"signer_id"`
	SignerEmail  string `json:"signer_email,omitempty"`
	OriginalName string `json:"original_name"`
	DocSHA256    string `json:"doc_sha256"`
	SignatureHex string `json:"signature_hex"`
	SignedAt     string `json:"signed_at"`
}
