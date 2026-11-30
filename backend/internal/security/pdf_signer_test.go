package security

import (
	"bytes"
	"testing"
)

func TestSignAndVerifyPDF(t *testing.T) {
	passphrase := "myStrongPass123!"
	signerEmail := "provider@example.com"

	// 1. Generate Keypair
	pubKeyPEM, encPriv, privNonce, kdfSalt, err := GenerateSigningKeypair(passphrase)
	if err != nil {
		t.Fatalf("GenerateSigningKeypair failed: %v", err)
	}

	// Dummy PDF bytes (valid PDF header and structure)
	dummyPDF := []byte("%PDF-1.4\n1 0 obj\n<< /Type /Catalog >>\nendobj\ntrailer\n<< /Root 1 0 R >>\n%%EOF")

	// 2. Sign PDF
	signedPDF, sigHex, docHash, err := SignPDF(dummyPDF, encPriv, privNonce, kdfSalt, passphrase, signerEmail)
	if err != nil {
		t.Fatalf("SignPDF failed: %v", err)
	}
	if len(sigHex) == 0 || len(docHash) == 0 {
		t.Fatal("signature or docHash is empty")
	}
	if bytes.Equal(signedPDF, dummyPDF) {
		t.Fatal("signed PDF should have embedded signature block")
	}

	// 3. Verify Untampered PDF
	res, err := VerifySignedPDF(signedPDF, pubKeyPEM)
	if err != nil {
		t.Fatalf("VerifySignedPDF error: %v", err)
	}
	if !res.HasSignature {
		t.Fatal("should have signature")
	}
	if !res.IsValid {
		t.Fatalf("signature should be valid: %s", res.StatusMessage)
	}
	if res.IsModified {
		t.Fatal("document should not be flagged as modified")
	}
	if res.SignerEmail != signerEmail {
		t.Fatalf("expected signer %s, got %s", signerEmail, res.SignerEmail)
	}

	// 4. Verify Tampered PDF (Modified content before signature block)
	tamperedPDF := append([]byte(nil), signedPDF...)
	// Ubah satu byte di bagian awal (sebelum signature marker)
	tamperedPDF[10] ^= 0xFF

	resTampered, err := VerifySignedPDF(tamperedPDF, pubKeyPEM)
	if err != nil {
		t.Fatalf("VerifySignedPDF error on tampered: %v", err)
	}
	if !resTampered.IsModified {
		t.Fatal("tampered document MUST be flagged as modified (IsModified == true)")
	}
	if resTampered.IsValid {
		t.Fatal("tampered document MUST NOT be valid")
	}

	// 5. Verify with Wrong Public Key
	wrongPubKeyPEM, _, _, _, _ := GenerateSigningKeypair("anotherPassphrase456!")
	resWrongKey, err := VerifySignedPDF(signedPDF, wrongPubKeyPEM)
	if err != nil {
		t.Fatalf("VerifySignedPDF error: %v", err)
	}
	if resWrongKey.IsValid {
		t.Fatal("verification with wrong public key must fail")
	}
}
