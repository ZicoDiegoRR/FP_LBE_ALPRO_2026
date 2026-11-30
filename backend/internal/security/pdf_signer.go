package security

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/asn1"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"
)

var (
	ErrInvalidPassphrase   = errors.New("passphrase penandatanganan tidak valid")
	ErrSignatureNotFound   = errors.New("blok tanda tangan digital tidak ditemukan dalam dokumen")
	ErrInvalidSignature    = errors.New("format tanda tangan tidak valid")
	ErrDocumentTampered    = errors.New("isi dokumen PDF telah dimodifikasi setelah ditandatangani")
	ErrKeyMismatch         = errors.New("kunci publik tidak sesuai dengan tanda tangan")
)

const (
	SigStartMarker = "%%PMO-SIGNATURE-START%%"
	SigEndMarker   = "%%PMO-SIGNATURE-END%%"
)

type ecdsaSignature struct {
	R, S *big.Int
}

type SignatureVerificationResult struct {
	HasSignature  bool   `json:"has_signature"`
	IsValid       bool   `json:"is_valid"`
	IsModified    bool   `json:"is_modified"`
	SignerEmail   string `json:"signer_email"`
	Algorithm     string `json:"algorithm"`
	SignedAt      string `json:"signed_at"`
	DocSHA256     string `json:"doc_sha256"`
	SignatureHex  string `json:"signature_hex"`
	StatusMessage string `json:"status_message"`
}

// GenerateSigningKeypair membangkitkan pasangan kunci ECDSA-P256
// dan mengenkripsi private key menggunakan Argon2id + AES-256-GCM
func GenerateSigningKeypair(passphrase string) (pubKeyPEM string, encPrivKey, privNonce, kdfSalt []byte, err error) {
	if len(passphrase) < 8 {
		return "", nil, nil, nil, errors.New("passphrase minimal 8 karakter")
	}

	privKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return "", nil, nil, nil, err
	}

	// 1. Export Public Key ke format PKIX PEM
	pubDER, err := x509.MarshalPKIXPublicKey(&privKey.PublicKey)
	if err != nil {
		return "", nil, nil, nil, err
	}
	pubPEMBlock := &pem.Block{Type: "PUBLIC KEY", Bytes: pubDER}
	pubKeyPEM = string(pem.EncodeToMemory(pubPEMBlock))

	// 2. Export Private Key ke format SEC1 ASN.1 DER
	privDER, err := x509.MarshalECPrivateKey(privKey)
	if err != nil {
		return "", nil, nil, nil, err
	}
	defer clear(privDER)

	// 3. Lindungi Private Key dengan KDF Argon2id + AES-256-GCM
	kdfSalt = make([]byte, 16)
	if _, err := rand.Read(kdfSalt); err != nil {
		return "", nil, nil, nil, err
	}

	wrapKey := DeriveKeyFromPassphrase(passphrase, kdfSalt)
	defer clear(wrapKey)

	privNonce = make([]byte, GCMNonceSize)
	if _, err := rand.Read(privNonce); err != nil {
		return "", nil, nil, nil, err
	}

	encPrivKey, err = SealAESGCM(wrapKey, privNonce, privDER, []byte("pmo-pdf-signing-key"))
	if err != nil {
		return "", nil, nil, nil, err
	}

	return pubKeyPEM, encPrivKey, privNonce, kdfSalt, nil
}

// SignPDF menghitung hash SHA-256 dari konten asli PDF, menandatanganinya dengan ECDSA-P256,
// dan menyematkan blok metadata tanda tangan di bagian akhir PDF (trailer block).
func SignPDF(
	pdfBytes []byte,
	encPrivKey, privNonce, kdfSalt []byte,
	passphrase string,
	signerEmail string,
) (signedPDF []byte, sigHex string, docHashHex string, err error) {
	// 1. Bersihkan tanda tangan PMO sebelumnya jika sudah pernah ditandatangani
	originalBytes := stripSignatureBlock(pdfBytes)

	// 2. Buka Private Key dengan passphrase
	wrapKey := DeriveKeyFromPassphrase(passphrase, kdfSalt)
	defer clear(wrapKey)

	privDER, err := OpenAESGCM(wrapKey, privNonce, encPrivKey, []byte("pmo-pdf-signing-key"))
	if err != nil {
		return nil, "", "", ErrInvalidPassphrase
	}
	defer clear(privDER)

	privKey, err := x509.ParseECPrivateKey(privDER)
	if err != nil {
		return nil, "", "", err
	}

	// 3. Hitung Hash SHA-256 dari dokumen asli
	sum := sha256.Sum256(originalBytes)
	docHashHex = hex.EncodeToString(sum[:])

	// 4. Buat Tanda Tangan Digital ECDSA (r, s)
	r, s, err := ecdsa.Sign(rand.Reader, privKey, sum[:])
	if err != nil {
		return nil, "", "", err
	}

	sigDER, err := asn1.Marshal(ecdsaSignature{R: r, S: s})
	if err != nil {
		return nil, "", "", err
	}
	sigHex = hex.EncodeToString(sigDER)

	// 5. Sematkan blok tanda tangan di trailer PDF
	timestamp := time.Now().UTC().Format(time.RFC3339)
	var sigBlock strings.Builder
	sigBlock.WriteString("\n" + SigStartMarker + "\n")
	sigBlock.WriteString(fmt.Sprintf("%% Signer: %s\n", signerEmail))
	sigBlock.WriteString("%% Algorithm: ECDSA-P256-SHA256\n")
	sigBlock.WriteString(fmt.Sprintf("%% DocHash: %s\n", docHashHex))
	sigBlock.WriteString(fmt.Sprintf("%% Signature: %s\n", sigHex))
	sigBlock.WriteString(fmt.Sprintf("%% Timestamp: %s\n", timestamp))
	sigBlock.WriteString(SigEndMarker + "\n")

	signedPDF = append(originalBytes, []byte(sigBlock.String())...)
	return signedPDF, sigHex, docHashHex, nil
}

// VerifySignedPDF memverifikasi tanda tangan digital yang disematkan dalam PDF
// dan mendeteksi apakah isi dokumen berubah setelah penandatanganan.
func VerifySignedPDF(pdfBytes []byte, signerPubKeyPEM string) (*SignatureVerificationResult, error) {
	res := &SignatureVerificationResult{
		HasSignature: false,
		IsValid:      false,
		IsModified:   false,
	}

	// 1. Ekstrak blok tanda tangan
	contentStr := string(pdfBytes)
	startIndex := strings.LastIndex(contentStr, SigStartMarker)
	endIndex := strings.LastIndex(contentStr, SigEndMarker)

	if startIndex == -1 || endIndex == -1 || endIndex <= startIndex {
		res.StatusMessage = "Dokumen tidak memiliki tanda tangan digital PMO"
		return res, nil
	}

	res.HasSignature = true
	sigMetadataBlock := contentStr[startIndex+len(SigStartMarker) : endIndex]

	// 2. Parse fields dari metadata block
	lines := strings.Split(sigMetadataBlock, "\n")
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		trimmed = strings.TrimPrefix(trimmed, "%")
		trimmed = strings.TrimSpace(trimmed)
		if strings.HasPrefix(trimmed, "Signer:") {
			res.SignerEmail = strings.TrimSpace(strings.TrimPrefix(trimmed, "Signer:"))
		} else if strings.HasPrefix(trimmed, "Algorithm:") {
			res.Algorithm = strings.TrimSpace(strings.TrimPrefix(trimmed, "Algorithm:"))
		} else if strings.HasPrefix(trimmed, "DocHash:") {
			res.DocSHA256 = strings.TrimSpace(strings.TrimPrefix(trimmed, "DocHash:"))
		} else if strings.HasPrefix(trimmed, "Signature:") {
			res.SignatureHex = strings.TrimSpace(strings.TrimPrefix(trimmed, "Signature:"))
		} else if strings.HasPrefix(trimmed, "Timestamp:") {
			res.SignedAt = strings.TrimSpace(strings.TrimPrefix(trimmed, "Timestamp:"))
		}
	}

	// 3. Reconstruct original bytes sebelum penandatanganan
	originalBytes := []byte(contentStr[:startIndex])
	originalBytes = bytes.TrimRight(originalBytes, "\r\n ")

	// 4. Hitung ulang hash dari dokumen saat ini
	currentSum := sha256.Sum256(originalBytes)
	currentHashHex := hex.EncodeToString(currentSum[:])

	if currentHashHex != res.DocSHA256 {
		res.IsModified = true
		res.IsValid = false
		res.StatusMessage = "PERINGATAN: Integritas dokumen gagal! Isi dokumen telah dimodifikasi setelah ditandatangani."
		return res, nil
	}

	// 5. Verifikasi Kriptografis ECDSA Tanda Tangan
	block, _ := pem.Decode([]byte(signerPubKeyPEM))
	if block == nil {
		return res, errors.New("gagal mem-parsing public key PEM penandatangan")
	}

	parsedPubKey, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return res, fmt.Errorf("public key tidak valid: %w", err)
	}

	ecdsaPub, ok := parsedPubKey.(*ecdsa.PublicKey)
	if !ok {
		return res, errors.New("bukan public key ECDSA")
	}

	sigDER, err := hex.DecodeString(res.SignatureHex)
	if err != nil {
		res.StatusMessage = "Tanda tangan heksadesimal rusak"
		return res, nil
	}

	var sigStruct ecdsaSignature
	if _, err := asn1.Unmarshal(sigDER, &sigStruct); err != nil {
		res.StatusMessage = "Format ASN.1 tanda tangan tidak valid"
		return res, nil
	}

	verified := ecdsa.Verify(ecdsaPub, currentSum[:], sigStruct.R, sigStruct.S)
	if !verified {
		res.IsValid = false
		res.StatusMessage = "Tanda tangan digital tidak valid atau tidak cocok dengan kunci publik"
		return res, nil
	}

	res.IsValid = true
	res.IsModified = false
	res.StatusMessage = "Tanda tangan digital valid dan dokumen utuh (tidak mengalami perubahan)"
	return res, nil
}

func stripSignatureBlock(data []byte) []byte {
	str := string(data)
	idx := strings.LastIndex(str, SigStartMarker)
	if idx != -1 {
		return bytes.TrimRight([]byte(str[:idx]), "\r\n ")
	}
	return data
}
