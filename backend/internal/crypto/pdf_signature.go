package crypto

import (
	"bytes"
	"compress/zlib"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/binary"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math/big"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	// pdfSignatureReserveBytes adalah ukuran placeholder DER PKCS#7/CMS dalam byte (16384 karakter hex).
	pdfSignatureReserveBytes = 8192
	pdfSignatureHexLen       = pdfSignatureReserveBytes * 2
)

var (
	oidData          = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 7, 1}
	oidSignedData    = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 7, 2}
	oidSHA256        = asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 2, 1}
	oidRSAEncryption = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 1, 1}
	oidSHA256WithRSA = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 1, 11}
	oidContentType   = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 3}
	oidMessageDigest = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 4}
	oidSigningTime   = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 5}
)

// PDFSignatureInfo menyimpan hasil ekstraksi dan verifikasi tanda tangan digital tertanam pada file PDF.
type PDFSignatureInfo struct {
	Valid             bool       `json:"valid"`
	Signer            string     `json:"signer"`
	SignedAt          *time.Time `json:"signed_at,omitempty"`
	ByteRange         [4]int     `json:"byte_range"`
	SignatureHex      string     `json:"signature_hex,omitempty"`
	CertificatePEM    string     `json:"certificate_pem,omitempty"`
	PublicKeyPEM      string     `json:"public_key_pem,omitempty"`
	DocumentDigestHex string     `json:"document_digest_hex"`
	Reason            string     `json:"reason,omitempty"`
}

// --- ASN.1 CMS / PKCS#7 Structures (RFC 5652, adbe.pkcs7.detached) ---

type cmsContentInfo struct {
	ContentType asn1.ObjectIdentifier
	Content     asn1.RawValue `asn1:"explicit,tag:0"`
}

type cmsSignedData struct {
	Version          int
	DigestAlgorithms []pkix.AlgorithmIdentifier `asn1:"set"`
	EncapContentInfo cmsEncapContentInfo
	Certificates     asn1.RawValue   `asn1:"optional,tag:0"`
	SignerInfos      []cmsSignerInfo `asn1:"set"`
}

type cmsEncapContentInfo struct {
	ContentType asn1.ObjectIdentifier
}

type cmsIssuerAndSerialNumber struct {
	Issuer       asn1.RawValue
	SerialNumber *big.Int
}

type cmsSignerInfo struct {
	Version            int
	SID                cmsIssuerAndSerialNumber
	DigestAlgorithm    pkix.AlgorithmIdentifier
	SignedAttrs        asn1.RawValue `asn1:"optional,tag:0"`
	SignatureAlgorithm pkix.AlgorithmIdentifier
	Signature          []byte
}

type cmsAttribute struct {
	Type   asn1.ObjectIdentifier
	Values asn1.RawValue `asn1:"set"`
}

// ValidatePDFBytes memvalidasi bahwa berkas merupakan dokumen PDF yang sah (.pdf, header %PDF- dalam 1024 byte pertama ISO 32000, dan tidak terenkripsi password).
func ValidatePDFBytes(filename string, data []byte) error {
	if filename != "" && !strings.EqualFold(filepath.Ext(strings.TrimSpace(filename)), ".pdf") {
		return errors.New("format berkas tidak valid: hanya file berekstensi .pdf yang dapat ditandatangani")
	}
	if len(data) < 8 {
		return errors.New("isi berkas bukan dokumen PDF yang valid (ukuran terlalu kecil)")
	}
	searchLimit := len(data)
	if searchLimit > 1024 {
		searchLimit = 1024
	}
	if bytes.Index(data[:searchLimit], []byte("%PDF-")) < 0 {
		return errors.New("isi berkas bukan dokumen PDF yang valid (header %PDF- tidak ditemukan dalam 1024 byte pertama)")
	}
	if (func() bool {
		if trailerInfo, ok := parsePDFTrailer(data); ok && trailerInfo.IsEncrypted {
			return true
		}
		return regexp.MustCompile(`/Encrypt\s*(?:\d+\s+\d+\s+R|<<)`).Match(data)
	})() {
		return errors.New("dokumen PDF terenkripsi/terproteksi password (/Encrypt) tidak dapat ditandatangani")
	}
	return nil
}

// SignPDF menyematkan tanda tangan digital RSA-SHA256 (PKCS#7/CMS detached + X.509) ke dalam file PDF
// menggunakan PDF Incremental Update (/Type /Sig, /Filter /Adobe.PPKLite, /SubFilter /adbe.pkcs7.detached, /ByteRange, /Contents).
func SignPDF(pdfBytes []byte, privateKeyPEM string, signerName string, reason string) ([]byte, string, error) {
	if err := ValidatePDFBytes("", pdfBytes); err != nil {
		return nil, "", err
	}

	privKey, err := parseRSAPrivateKeyPEM(privateKeyPEM)
	if err != nil {
		return nil, "", err
	}

	if strings.TrimSpace(signerName) == "" {
		signerName = "PMO Signer"
	}
	if strings.TrimSpace(reason) == "" {
		reason = "PMO Embedded Digital Signature"
	}

	signingTime := time.Now().UTC()
	certDER, err := buildSelfSignedSignerCert(privKey, signerName, signingTime)
	if err != nil {
		return nil, "", fmt.Errorf("gagal membuat sertifikat penandatangan X.509: %w", err)
	}

	// Bangun kerangka incremental update dengan placeholder /ByteRange dan /Contents
	buf, brStart, brLen, contentsOpenIdx, contentsCloseIdx, err := buildPDFIncrementalUpdate(pdfBytes, signerName, reason, signingTime)
	if err != nil {
		return nil, "", err
	}

	// Hitung offset eksak untuk /ByteRange [0 offset1 offset2 len2]
	// offset1 = indeks byte '<' pembuka /Contents <...>
	// offset2 = indeks byte tepat setelah '>' penutup /Contents <...>
	offset1 := contentsOpenIdx
	offset2 := contentsCloseIdx + 1
	len2 := len(buf) - offset2

	byteRangeStr := fmt.Sprintf("/ByteRange [0 %d %d %d]", offset1, offset2, len2)
	if len(byteRangeStr) > brLen {
		return nil, "", errors.New("panjang /ByteRange melebihi placeholder yang disediakan")
	}
	paddedBR := byteRangeStr + strings.Repeat(" ", brLen-len(byteRangeStr))
	copy(buf[brStart:brStart+brLen], []byte(paddedBR))

	// Potong byte dokumen sesuai /ByteRange (seluruh file kecuali isi /Contents <...>)
	signedRange := make([]byte, 0, offset1+len2)
	signedRange = append(signedRange, buf[:offset1]...)
	signedRange = append(signedRange, buf[offset2:]...)
	docDigest := sha256.Sum256(signedRange)

	// Bangun struktur PKCS#7/CMS detached signature atas digest SHA-256
	cmsDER, err := buildCMSDetachedSignature(docDigest[:], certDER, privKey, signingTime)
	if err != nil {
		return nil, "", fmt.Errorf("gagal membangun tanda tangan PKCS#7: %w", err)
	}

	cmsHex := hex.EncodeToString(cmsDER)
	if len(cmsHex) > pdfSignatureHexLen {
		return nil, "", fmt.Errorf("ukuran tanda tangan PKCS#7 (%d hex chars) melebihi kapasitas /Contents", len(cmsHex))
	}

	// Isi /Contents <hex...> dengan padding '0' hingga panjang tetap
	paddedHex := cmsHex + strings.Repeat("0", pdfSignatureHexLen-len(cmsHex))
	copy(buf[contentsOpenIdx+1:contentsCloseIdx], []byte(paddedHex))

	return buf, cmsHex, nil
}

// VerifyEmbeddedPDFSignature mengekstrak tanda tangan tertanam (/ByteRange dan /Contents) langsung
// dari byte file PDF dan memverifikasi integritas SHA-256 + RSA PKCS#7 menggunakan logika verifikasi buatan sendiri.
func VerifyEmbeddedPDFSignature(pdfBytes []byte) (*PDFSignatureInfo, error) {
	if err := ValidatePDFBytes("", pdfBytes); err != nil {
		return nil, err
	}

	sigMeta, err := extractPDFSignatureBlock(pdfBytes)
	if err != nil {
		return nil, err
	}

	a, b, c, d := sigMeta.ByteRange[0], sigMeta.ByteRange[1], sigMeta.ByteRange[2], sigMeta.ByteRange[3]
	if a != 0 || b <= 0 || c <= b || d <= 0 {
		return nil, errors.New("nilai /ByteRange pada PDF tidak valid")
	}
	// Deteksi shadow attack / tambahan byte tak bertanda tangan di akhir file
	if c+d != len(pdfBytes) {
		return nil, fmt.Errorf("integritas PDF gagal: /ByteRange (%d + %d = %d) tidak mencakup seluruh panjang file (%d)", c, d, c+d, len(pdfBytes))
	}
	if b >= len(pdfBytes) || c-1 >= len(pdfBytes) || pdfBytes[b] != '<' || pdfBytes[c-1] != '>' {
		return nil, errors.New("rentang /ByteRange tidak tepat menunjuk pada pembatas hex /Contents <...>")
	}

	// Pastikan /Contents yang diekstrak berada tepat di rentang [b+1 : c-1]
	hexSlice := bytes.TrimSpace(pdfBytes[b+1 : c-1])
	cmsDER := make([]byte, hex.DecodedLen(len(hexSlice)))
	n, err := hex.Decode(cmsDER, hexSlice)
	if err != nil {
		return nil, fmt.Errorf("format hex pada /Contents PDF tidak valid: %w", err)
	}
	cmsDER = cmsDER[:n]

	// Hitung ulang SHA-256 atas byte yang dilindungi /ByteRange
	signedRange := make([]byte, 0, b+d)
	signedRange = append(signedRange, pdfBytes[:b]...)
	signedRange = append(signedRange, pdfBytes[c:]...)
	docDigest := sha256.Sum256(signedRange)

	cert, signingTime, rawCMSLen, err := verifyCMSDetachedSignature(cmsDER, docDigest[:])
	if err != nil {
		return &PDFSignatureInfo{
			Valid:             false,
			Signer:            sigMeta.Name,
			SignedAt:          sigMeta.ModTime,
			ByteRange:         sigMeta.ByteRange,
			DocumentDigestHex: hex.EncodeToString(docDigest[:]),
			Reason:            sigMeta.Reason,
		}, err
	}

	certPEM := string(pem.EncodeToMemory(&pem.Block{
		Type:  "CERTIFICATE",
		Bytes: cert.Raw,
	}))
	pubDER, err := x509.MarshalPKIXPublicKey(cert.PublicKey)
	if err != nil {
		return nil, fmt.Errorf("gagal mengekspor public key dari sertifikat: %w", err)
	}
	pubPEM := string(pem.EncodeToMemory(&pem.Block{
		Type:  "PUBLIC KEY",
		Bytes: pubDER,
	}))

	signerName := cert.Subject.CommonName
	if signerName == "" {
		signerName = sigMeta.Name
	}
	effectiveTime := sigMeta.ModTime
	if signingTime != nil {
		effectiveTime = signingTime
	}

	return &PDFSignatureInfo{
		Valid:             true,
		Signer:            signerName,
		SignedAt:          effectiveTime,
		ByteRange:         sigMeta.ByteRange,
		SignatureHex:      hex.EncodeToString(cmsDER[:rawCMSLen]),
		CertificatePEM:    certPEM,
		PublicKeyPEM:      pubPEM,
		DocumentDigestHex: hex.EncodeToString(docDigest[:]),
		Reason:            sigMeta.Reason,
	}, nil
}

// VerifyPDFSignature memverifikasi tanda tangan digital tertanam pada PDF sekaligus memastikan
// public key penandatangan di dalam sertifikat X.509 cocok dengan publicKeyPEM pemilik yang diharapkan.
func VerifyPDFSignature(pdfBytes []byte, expectedPublicKeyPEM string) (*PDFSignatureInfo, error) {
	info, err := VerifyEmbeddedPDFSignature(pdfBytes)
	if err != nil {
		return info, err
	}

	if strings.TrimSpace(expectedPublicKeyPEM) != "" {
		expectedPub, err := parseRSAPublicKeyPEM(expectedPublicKeyPEM)
		if err != nil {
			info.Valid = false
			return info, fmt.Errorf("public key pembanding tidak valid: %w", err)
		}
		embeddedPub, err := parseRSAPublicKeyPEM(info.PublicKeyPEM)
		if err != nil {
			info.Valid = false
			return info, fmt.Errorf("public key pada sertifikat PDF tidak valid: %w", err)
		}
		if expectedPub.N.Cmp(embeddedPub.N) != 0 || expectedPub.E != embeddedPub.E {
			info.Valid = false
			return info, errors.New("public key pada tanda tangan PDF tidak cocok dengan kunci publik pemilik terdaftar")
		}
	}

	return info, nil
}

// --- Helper Kriptografi X.509 & PKCS#7/CMS ---

func parseRSAPrivateKeyPEM(privateKeyPEM string) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(privateKeyPEM))
	if block == nil {
		return nil, errors.New("gagal membaca format PEM private key")
	}
	if privKey, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return privKey, nil
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("gagal memparsing RSA private key: %w", err)
	}
	rsaKey, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("kunci privat bukan bertipe RSA")
	}
	return rsaKey, nil
}

func parseRSAPublicKeyPEM(publicKeyPEM string) (*rsa.PublicKey, error) {
	block, _ := pem.Decode([]byte(publicKeyPEM))
	if block == nil {
		return nil, errors.New("gagal membaca format PEM public key")
	}
	pubInterface, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	pubKey, ok := pubInterface.(*rsa.PublicKey)
	if !ok {
		return nil, errors.New("bukan tipe RSA public key")
	}
	return pubKey, nil
}

func buildSelfSignedSignerCert(privKey *rsa.PrivateKey, signerName string, now time.Time) ([]byte, error) {
	serialMax := new(big.Int).Lsh(big.NewInt(1), 128)
	serialNumber, err := rand.Int(rand.Reader, serialMax)
	if err != nil {
		return nil, err
	}

	template := x509.Certificate{
		SerialNumber: serialNumber,
		Subject: pkix.Name{
			CommonName:   signerName,
			Organization: []string{"PMO Digital Vault"},
		},
		NotBefore:             now.Add(-1 * time.Minute),
		NotAfter:              now.Add(365 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
		SignatureAlgorithm:    x509.SHA256WithRSA,
	}

	return x509.CreateCertificate(rand.Reader, &template, &template, &privKey.PublicKey, privKey)
}

func buildCMSDetachedSignature(docDigest []byte, certDER []byte, privKey *rsa.PrivateKey, signingTime time.Time) ([]byte, error) {
	cert, err := x509.ParseCertificate(certDER)
	if err != nil {
		return nil, err
	}

	// Susun SignedAttributes (contentType, messageDigest, signingTime) terurut sesuai DER SET OF
	ctVal, err := asn1.Marshal(oidData)
	if err != nil {
		return nil, err
	}
	mdVal, err := asn1.Marshal(docDigest)
	if err != nil {
		return nil, err
	}
	stVal, err := asn1.Marshal(signingTime.UTC())
	if err != nil {
		return nil, err
	}

	rawAttrs := []cmsAttribute{
		{
			Type:   oidContentType,
			Values: asn1.RawValue{Class: asn1.ClassUniversal, Tag: asn1.TagSet, IsCompound: true, Bytes: ctVal},
		},
		{
			Type:   oidMessageDigest,
			Values: asn1.RawValue{Class: asn1.ClassUniversal, Tag: asn1.TagSet, IsCompound: true, Bytes: mdVal},
		},
		{
			Type:   oidSigningTime,
			Values: asn1.RawValue{Class: asn1.ClassUniversal, Tag: asn1.TagSet, IsCompound: true, Bytes: stVal},
		},
	}

	encodedAttrs := make([][]byte, 0, len(rawAttrs))
	for _, attr := range rawAttrs {
		b, err := asn1.Marshal(attr)
		if err != nil {
			return nil, err
		}
		encodedAttrs = append(encodedAttrs, b)
	}
	sort.Slice(encodedAttrs, func(i, j int) bool {
		return bytes.Compare(encodedAttrs[i], encodedAttrs[j]) < 0
	})

	var innerAttrs []byte
	for _, b := range encodedAttrs {
		innerAttrs = append(innerAttrs, b...)
	}

	// RFC 5652 Section 5.4: digest dihitung terhadap bentuk SET (0x31) dari SignedAttrs
	signedAttrsSetDER, err := asn1.Marshal(asn1.RawValue{
		Class:      asn1.ClassUniversal,
		Tag:        asn1.TagSet,
		IsCompound: true,
		Bytes:      innerAttrs,
	})
	if err != nil {
		return nil, err
	}
	attrsDigest := sha256.Sum256(signedAttrsSetDER)

	signatureBytes, err := rsa.SignPKCS1v15(rand.Reader, privKey, crypto.SHA256, attrsDigest[:])
	if err != nil {
		return nil, err
	}

	sha256Alg := pkix.AlgorithmIdentifier{
		Algorithm:  oidSHA256,
		Parameters: asn1.NullRawValue,
	}
	rsaAlg := pkix.AlgorithmIdentifier{
		Algorithm:  oidRSAEncryption,
		Parameters: asn1.NullRawValue,
	}

	signerInfo := cmsSignerInfo{
		Version: 1,
		SID: cmsIssuerAndSerialNumber{
			Issuer:       asn1.RawValue{FullBytes: cert.RawIssuer},
			SerialNumber: cert.SerialNumber,
		},
		DigestAlgorithm: sha256Alg,
		SignedAttrs: asn1.RawValue{
			Class:      asn1.ClassContextSpecific,
			Tag:        0,
			IsCompound: true,
			Bytes:      innerAttrs,
		},
		SignatureAlgorithm: rsaAlg,
		Signature:          signatureBytes,
	}

	signedData := cmsSignedData{
		Version:          1,
		DigestAlgorithms: []pkix.AlgorithmIdentifier{sha256Alg},
		EncapContentInfo: cmsEncapContentInfo{ContentType: oidData},
		Certificates: asn1.RawValue{
			Class:      asn1.ClassContextSpecific,
			Tag:        0,
			IsCompound: true,
			Bytes:      certDER,
		},
		SignerInfos: []cmsSignerInfo{signerInfo},
	}

	signedDataDER, err := asn1.Marshal(signedData)
	if err != nil {
		return nil, err
	}

	contentInfo := cmsContentInfo{
		ContentType: oidSignedData,
		Content: asn1.RawValue{
			Class:      asn1.ClassContextSpecific,
			Tag:        0,
			IsCompound: true,
			Bytes:      signedDataDER,
		},
	}

	return asn1.Marshal(contentInfo)
}

func verifyCMSDetachedSignature(rawContents []byte, expectedDigest []byte) (*x509.Certificate, *time.Time, int, error) {
	var contentInfo cmsContentInfo
	rest, err := asn1.Unmarshal(rawContents, &contentInfo)
	if err != nil {
		return nil, nil, 0, fmt.Errorf("struktur ASN.1 PKCS#7/CMS tidak valid: %w", err)
	}
	// Pastikan sisa buffer di /Contents hanya berupa byte padding 0x00
	for _, b := range rest {
		if b != 0x00 {
			return nil, nil, 0, errors.New("terdapat data tambahan tidak sah setelah struktur PKCS#7 di /Contents")
		}
	}
	rawCMSLen := len(rawContents) - len(rest)

	if !contentInfo.ContentType.Equal(oidSignedData) {
		return nil, nil, 0, errors.New("ContentType PKCS#7 bukan SignedData")
	}

	var signedData cmsSignedData
	if _, err := asn1.Unmarshal(contentInfo.Content.Bytes, &signedData); err != nil {
		return nil, nil, 0, fmt.Errorf("gagal membaca SignedData CMS: %w", err)
	}

	if len(signedData.Certificates.Bytes) == 0 {
		return nil, nil, 0, errors.New("sertifikat penandatangan X.509 tidak ditemukan di dalam PKCS#7")
	}

	certs, err := parseCMSCertificates(signedData.Certificates.Bytes)
	if err != nil || len(certs) == 0 {
		return nil, nil, 0, fmt.Errorf("gagal memparsing sertifikat X.509 dari PKCS#7: %w", err)
	}

	if len(signedData.SignerInfos) == 0 {
		return nil, nil, 0, errors.New("SignerInfo tidak ditemukan di dalam PKCS#7")
	}
	si := signedData.SignerInfos[0]

	if !si.DigestAlgorithm.Algorithm.Equal(oidSHA256) {
		return nil, nil, 0, fmt.Errorf("algoritma digest tidak didukung (%v): hanya SHA-256 yang didukung", si.DigestAlgorithm.Algorithm)
	}
	if !si.SignatureAlgorithm.Algorithm.Equal(oidRSAEncryption) && !si.SignatureAlgorithm.Algorithm.Equal(oidSHA256WithRSA) {
		return nil, nil, 0, fmt.Errorf("algoritma tanda tangan tidak didukung (%v)", si.SignatureAlgorithm.Algorithm)
	}

	// Cocokkan sertifikat berdasarkan Issuer & SerialNumber
	signerCert := findMatchingSignerCert(certs, si.SID)
	if signerCert == nil {
		signerCert = certs[0]
	}
	pubKey, ok := signerCert.PublicKey.(*rsa.PublicKey)
	if !ok {
		return nil, nil, 0, errors.New("sertifikat penandatangan tidak menggunakan kunci publik RSA")
	}

	var signedTime *time.Time
	var hashToVerify []byte

	if si.SignedAttrs.Class == asn1.ClassContextSpecific && si.SignedAttrs.Tag == 0 && len(si.SignedAttrs.Bytes) > 0 {
		msgDigest, attrTime, err := extractSignedAttributes(si.SignedAttrs.Bytes)
		if err != nil {
			return nil, nil, 0, err
		}
		if !bytes.Equal(msgDigest, expectedDigest) {
			return nil, nil, 0, errors.New("digest SHA-256 dokumen tidak cocok dengan messageDigest di dalam tanda tangan (dokumen telah dimanipulasi)")
		}
		signedTime = attrTime

		setDER, err := asn1.Marshal(asn1.RawValue{
			Class:      asn1.ClassUniversal,
			Tag:        asn1.TagSet,
			IsCompound: true,
			Bytes:      si.SignedAttrs.Bytes,
		})
		if err != nil {
			return nil, nil, 0, err
		}
		h := sha256.Sum256(setDER)
		hashToVerify = h[:]
	} else {
		hashToVerify = expectedDigest
	}

	if err := rsa.VerifyPKCS1v15(pubKey, crypto.SHA256, hashToVerify, si.Signature); err != nil {
		return nil, nil, 0, errors.New("verifikasi tanda tangan kriptografis RSA gagal: dokumen atau tanda tangan telah dimodifikasi")
	}

	return signerCert, signedTime, rawCMSLen, nil
}

func parseCMSCertificates(raw []byte) ([]*x509.Certificate, error) {
	var certs []*x509.Certificate
	cur := raw
	for len(cur) > 0 {
		var item asn1.RawValue
		rest, err := asn1.Unmarshal(cur, &item)
		if err != nil {
			return nil, err
		}
		cert, err := x509.ParseCertificate(item.FullBytes)
		if err != nil {
			return nil, err
		}
		certs = append(certs, cert)
		cur = rest
	}
	return certs, nil
}

func findMatchingSignerCert(certs []*x509.Certificate, sid cmsIssuerAndSerialNumber) *x509.Certificate {
	for _, c := range certs {
		if sid.SerialNumber != nil && c.SerialNumber.Cmp(sid.SerialNumber) == 0 && bytes.Equal(c.RawIssuer, sid.Issuer.FullBytes) {
			return c
		}
	}
	return nil
}

func extractSignedAttributes(innerBytes []byte) ([]byte, *time.Time, error) {
	var msgDigest []byte
	var signingTime *time.Time

	cur := innerBytes
	for len(cur) > 0 {
		var attr cmsAttribute
		rest, err := asn1.Unmarshal(cur, &attr)
		if err != nil {
			return nil, nil, fmt.Errorf("gagal membaca SignedAttribute CMS: %w", err)
		}
		cur = rest

		if attr.Type.Equal(oidMessageDigest) {
			if _, err := asn1.Unmarshal(attr.Values.Bytes, &msgDigest); err != nil {
				return nil, nil, fmt.Errorf("gagal membaca atribut messageDigest: %w", err)
			}
		} else if attr.Type.Equal(oidSigningTime) {
			var t time.Time
			if _, err := asn1.Unmarshal(attr.Values.Bytes, &t); err == nil {
				utc := t.UTC()
				signingTime = &utc
			}
		}
	}

	if len(msgDigest) == 0 {
		return nil, nil, errors.New("atribut messageDigest tidak ditemukan di SignedAttrs CMS")
	}
	return msgDigest, signingTime, nil
}

// --- Helper PDF Incremental Update & Parser ---

type pdfTrailerInfo struct {
	PrevStartXRef int
	Size          int
	RootRef       string
	InfoRef       string
	IDRaw         string
	IsXRefStream  bool
	IsEncrypted   bool
}

type pdfExtractedSignature struct {
	ByteRange [4]int
	Name      string
	Reason    string
	ModTime   *time.Time
}

func buildPDFIncrementalUpdate(pdfBytes []byte, signerName, reason string, signingTime time.Time) (buf []byte, brStart, brLen, contentsOpenIdx, contentsCloseIdx int, err error) {
	trailerInfo, hasXRef := parsePDFTrailer(pdfBytes)

	out := make([]byte, len(pdfBytes), len(pdfBytes)+pdfSignatureHexLen+4096)
	copy(out, pdfBytes)
	if !bytes.HasSuffix(out, []byte("\n")) {
		out = append(out, '\n')
	}

	brPlaceholder := "/ByteRange [0 0000000000 0000000000 0000000000]"
	contentsPlaceholder := "<" + strings.Repeat("0", pdfSignatureHexLen) + ">"
	pdfTimeStr := formatPDFTime(signingTime)

	if !hasXRef {
		// Fallback untuk dokumen PDF minimal (%PDF-...) tanpa tabel xref/trailer
		sigObjOffset := len(out)
		sigBody := fmt.Sprintf(
			"1000 0 obj\n<< /Type /Sig /Filter /Adobe.PPKLite /SubFilter /adbe.pkcs7.detached %s /Contents %s /Name (%s) /M (%s) /Reason (%s) >>\nendobj\n%%%%EOF\n",
			brPlaceholder,
			contentsPlaceholder,
			escapePDFString(signerName),
			pdfTimeStr,
			escapePDFString(reason),
		)
		out = append(out, []byte(sigBody)...)
		brRel := bytes.Index([]byte(sigBody), []byte(brPlaceholder))
		cRel := bytes.Index([]byte(sigBody), []byte(contentsPlaceholder))
		brStart = sigObjOffset + brRel
		brLen = len(brPlaceholder)
		contentsOpenIdx = sigObjOffset + cRel
		contentsCloseIdx = contentsOpenIdx + len(contentsPlaceholder) - 1
		return out, brStart, brLen, contentsOpenIdx, contentsCloseIdx, nil
	}

	sigFieldObjNum := trailerInfo.Size
	sigObjNum := trailerInfo.Size + 1
	nextObjNum := trailerInfo.Size + 2

	type xrefEntry struct {
		objNum int
		offset int
	}
	var entries []xrefEntry

	var rootDict string
	var hasPage1 bool
	var page1Num, page1Gen int
	var page1Dict string

	// 1. Perbarui Catalog (/Root) atau AcroForm agar menunjuk ke field tanda tangan baru
	if rootNum, rootGen, ok := parsePDFRef(trailerInfo.RootRef); ok {
		if rd, found := findPDFObjectDict(pdfBytes, rootNum, rootGen); found {
			rootDict = rd
			updatedCatalog, extraObjNum, extraObjBody := injectAcroFormField(pdfBytes, rootDict, sigFieldObjNum)
			if extraObjNum > 0 && extraObjBody != "" {
				off := len(out)
				entries = append(entries, xrefEntry{objNum: extraObjNum, offset: off})
				out = append(out, []byte(fmt.Sprintf("%d 0 obj\n%s\nendobj\n", extraObjNum, extraObjBody))...)
			} else {
				off := len(out)
				entries = append(entries, xrefEntry{objNum: rootNum, offset: off})
				out = append(out, []byte(fmt.Sprintf("%d %d obj\n%s\nendobj\n", rootNum, rootGen, updatedCatalog))...)
			}
			page1Num, page1Gen, page1Dict, hasPage1 = findFirstPageRef(pdfBytes, rootDict)
		}
	}

	// 2. Bangun Visual Appearance Stream (/AP /N) & perbarui Page 1 /Annots jika halaman pertama ditemukan
	var apObjNum int
	if hasPage1 {
		apObjNum = nextObjNum
		nextObjNum++

		stampStream := buildSignatureAppearanceStream(signerName, reason, signingTime)
		apOffset := len(out)
		entries = append(entries, xrefEntry{objNum: apObjNum, offset: apOffset})
		apObjBody := fmt.Sprintf(
			"%d 0 obj\n<< /Type /XObject /Subtype /Form /BBox [0 0 220 54] /Resources << /Font << /F1 << /Type /Font /Subtype /Type1 /BaseFont /Helvetica >> >> >> /Length %d >>\nstream\n%s\nendstream\nendobj\n",
			apObjNum,
			len(stampStream),
			stampStream,
		)
		out = append(out, []byte(apObjBody)...)

		updatedPage1 := injectPageAnnot(page1Dict, sigFieldObjNum)
		p1Offset := len(out)
		entries = append(entries, xrefEntry{objNum: page1Num, offset: p1Offset})
		out = append(out, []byte(fmt.Sprintf("%d %d obj\n%s\nendobj\n", page1Num, page1Gen, updatedPage1))...)
	}

	newSize := nextObjNum

	// 3. Tulis objek Signature Widget / AcroForm Field
	fieldName := fmt.Sprintf("PMOSig_%d", sigObjNum)
	sigFieldOffset := len(out)
	entries = append(entries, xrefEntry{objNum: sigFieldObjNum, offset: sigFieldOffset})
	var sigFieldBody string
	if hasPage1 {
		sigFieldBody = fmt.Sprintf(
			"%d 0 obj\n<< /Type /Annot /Subtype /Widget /FT /Sig /F 132 /Rect [355 24 575 78] /P %d %d R /AP << /N %d 0 R >> /T (%s) /V %d 0 R >>\nendobj\n",
			sigFieldObjNum,
			page1Num,
			page1Gen,
			apObjNum,
			escapePDFString(fieldName),
			sigObjNum,
		)
	} else {
		sigFieldBody = fmt.Sprintf(
			"%d 0 obj\n<< /Type /Annot /Subtype /Widget /FT /Sig /F 132 /Rect [0 0 0 0] /T (%s) /V %d 0 R >>\nendobj\n",
			sigFieldObjNum,
			escapePDFString(fieldName),
			sigObjNum,
		)
	}
	out = append(out, []byte(sigFieldBody)...)

	// 3. Tulis objek Signature Dictionary (/Type /Sig)
	sigObjOffset := len(out)
	entries = append(entries, xrefEntry{objNum: sigObjNum, offset: sigObjOffset})
	sigDictBody := fmt.Sprintf(
		"%d 0 obj\n<< /Type /Sig /Filter /Adobe.PPKLite /SubFilter /adbe.pkcs7.detached %s /Contents %s /Name (%s) /M (%s) /Reason (%s) >>\nendobj\n",
		sigObjNum,
		brPlaceholder,
		contentsPlaceholder,
		escapePDFString(signerName),
		pdfTimeStr,
		escapePDFString(reason),
	)
	brRel := strings.Index(sigDictBody, brPlaceholder)
	cRel := strings.Index(sigDictBody, contentsPlaceholder)
	brStart = sigObjOffset + brRel
	brLen = len(brPlaceholder)
	contentsOpenIdx = sigObjOffset + cRel
	contentsCloseIdx = contentsOpenIdx + len(contentsPlaceholder) - 1
	out = append(out, []byte(sigDictBody)...)

	// 4. Tulis tabel xref / XRef Stream baru + trailer + startxref + %%EOF
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].objNum < entries[j].objNum
	})

	if trailerInfo.IsXRefStream {
		xrefStreamObjNum := newSize
		finalSize := newSize + 1
		xrefOffset := len(out)
		entries = append(entries, xrefEntry{objNum: xrefStreamObjNum, offset: xrefOffset})

		var indexParts []string
		var streamBuf bytes.Buffer
		for _, e := range entries {
			indexParts = append(indexParts, fmt.Sprintf("%d 1", e.objNum))
			streamBuf.WriteByte(1) // in-use entry
			var offBytes [4]byte
			binary.BigEndian.PutUint32(offBytes[:], uint32(e.offset))
			streamBuf.Write(offBytes[:])
			streamBuf.Write([]byte{0, 0}) // generation 0
		}

		extraTrailer := ""
		if trailerInfo.InfoRef != "" {
			extraTrailer += " /Info " + trailerInfo.InfoRef
		}
		if trailerInfo.IDRaw != "" {
			extraTrailer += " /ID " + trailerInfo.IDRaw
		}

		xrefObj := fmt.Sprintf(
			"%d 0 obj\n<< /Type /XRef /Size %d /Root %s /Prev %d%s /W [1 4 2] /Index [%s] /Length %d >>\nstream\n",
			xrefStreamObjNum,
			finalSize,
			trailerInfo.RootRef,
			trailerInfo.PrevStartXRef,
			extraTrailer,
			strings.Join(indexParts, " "),
			streamBuf.Len(),
		)
		out = append(out, []byte(xrefObj)...)
		out = append(out, streamBuf.Bytes()...)
		out = append(out, []byte(fmt.Sprintf("\nendstream\nendobj\nstartxref\n%d\n%%%%EOF\n", xrefOffset))...)
	} else {
		xrefOffset := len(out)
		var xrefBuf bytes.Buffer
		xrefBuf.WriteString("xref\n")
		for _, e := range entries {
			xrefBuf.WriteString(fmt.Sprintf("%d 1\n%010d 00000 n \n", e.objNum, e.offset))
		}
		extraTrailer := ""
		if trailerInfo.InfoRef != "" {
			extraTrailer += " /Info " + trailerInfo.InfoRef
		}
		if trailerInfo.IDRaw != "" {
			extraTrailer += " /ID " + trailerInfo.IDRaw
		}
		xrefBuf.WriteString(fmt.Sprintf(
			"trailer\n<< /Size %d /Root %s /Prev %d%s >>\nstartxref\n%d\n%%%%EOF\n",
			newSize,
			trailerInfo.RootRef,
			trailerInfo.PrevStartXRef,
			extraTrailer,
			xrefOffset,
		))
		out = append(out, xrefBuf.Bytes()...)
	}

	return out, brStart, brLen, contentsOpenIdx, contentsCloseIdx, nil
}

func parsePDFTrailer(pdfBytes []byte) (pdfTrailerInfo, bool) {
	var info pdfTrailerInfo

	idx := bytes.LastIndex(pdfBytes, []byte("startxref"))
	if idx < 0 {
		return info, false
	}
	after := bytes.TrimSpace(pdfBytes[idx+len("startxref"):])
	numEnd := 0
	for numEnd < len(after) && after[numEnd] >= '0' && after[numEnd] <= '9' {
		numEnd++
	}
	if numEnd == 0 {
		return info, false
	}
	prevOffset, err := strconv.Atoi(string(after[:numEnd]))
	if err != nil || prevOffset < 0 || prevOffset >= len(pdfBytes) {
		return info, false
	}
	info.PrevStartXRef = prevOffset

	section := bytes.TrimSpace(pdfBytes[prevOffset:])
	var dictStr string

	if bytes.HasPrefix(section, []byte("xref")) {
		trIdx := bytes.LastIndex(pdfBytes, []byte("trailer"))
		if trIdx < 0 {
			return info, false
		}
		dict, ok := extractFirstDict(pdfBytes[trIdx:])
		if !ok {
			return info, false
		}
		dictStr = dict
		info.IsXRefStream = false
	} else {
		dict, ok := extractFirstDict(section)
		if !ok {
			return info, false
		}
		dictStr = dict
		info.IsXRefStream = strings.Contains(dictStr, "/XRef")
	}

	sizeRe := regexp.MustCompile(`/Size\s+(\d+)`)
	if m := sizeRe.FindStringSubmatch(dictStr); len(m) == 2 {
		info.Size, _ = strconv.Atoi(m[1])
	}
	rootRe := regexp.MustCompile(`/Root\s+(\d+\s+\d+\s+R)`)
	if m := rootRe.FindStringSubmatch(dictStr); len(m) == 2 {
		info.RootRef = m[1]
	}
	infoRe := regexp.MustCompile(`/Info\s+(\d+\s+\d+\s+R)`)
	if m := infoRe.FindStringSubmatch(dictStr); len(m) == 2 {
		info.InfoRef = m[1]
	}
	idRe := regexp.MustCompile(`/ID\s*(\[[^\]]+\])`)
	if m := idRe.FindStringSubmatch(dictStr); len(m) == 2 {
		info.IDRaw = m[1]
	}
	info.IsEncrypted = strings.Contains(dictStr, "/Encrypt")

	if info.Size <= 0 || info.RootRef == "" {
		return info, false
	}
	return info, true
}

func parsePDFRef(ref string) (int, int, bool) {
	fields := strings.Fields(ref)
	if len(fields) != 3 || fields[2] != "R" {
		return 0, 0, false
	}
	num, err1 := strconv.Atoi(fields[0])
	gen, err2 := strconv.Atoi(fields[1])
	if err1 != nil || err2 != nil {
		return 0, 0, false
	}
	return num, gen, true
}

func findPDFObjectDict(pdfBytes []byte, objNum, gen int) (string, bool) {
	pat := regexp.MustCompile(fmt.Sprintf(`(?:^|[\r\n])\s*%d\s+%d\s+obj\b`, objNum, gen))
	locs := pat.FindAllIndex(pdfBytes, -1)
	if len(locs) > 0 {
		// Gunakan kemunculan objek terakhir (mendukung incremental update sebelumnya)
		start := locs[len(locs)-1][1]
		if dict, ok := extractFirstDict(pdfBytes[start:]); ok {
			return dict, true
		}
	}
	if gen == 0 {
		return findObjectInObjStm(pdfBytes, objNum)
	}
	return "", false
}

// findObjectInObjStm mengekstrak objek dari Compressed Object Stream (/Type /ObjStm) PDF 1.5+.
func findObjectInObjStm(pdfBytes []byte, targetObjNum int) (string, bool) {
	objRe := regexp.MustCompile(`(?:^|[\r\n])\s*\d+\s+0\s+obj\b`)
	locs := objRe.FindAllIndex(pdfBytes, -1)
	nRe := regexp.MustCompile(`/N\s+(\d+)`)
	firstRe := regexp.MustCompile(`/First\s+(\d+)`)
	lenRe := regexp.MustCompile(`/Length\s+(\d+)`)

	for _, loc := range locs {
		afterObj := pdfBytes[loc[1]:]
		dictStr, ok := extractFirstDict(afterObj)
		if !ok || !regexp.MustCompile(`/Type\s*/ObjStm\b`).MatchString(dictStr) {
			continue
		}
		nMatch := nRe.FindStringSubmatch(dictStr)
		firstMatch := firstRe.FindStringSubmatch(dictStr)
		if len(nMatch) != 2 || len(firstMatch) != 2 {
			continue
		}
		nCount, _ := strconv.Atoi(nMatch[1])
		firstOff, _ := strconv.Atoi(firstMatch[1])
		if nCount <= 0 || firstOff <= 0 {
			continue
		}

		dictEnd := bytes.Index(afterObj, []byte(dictStr))
		if dictEnd < 0 {
			continue
		}
		rest := afterObj[dictEnd+len(dictStr):]
		stmIdx := bytes.Index(rest, []byte("stream"))
		if stmIdx < 0 {
			continue
		}
		stmStart := stmIdx + len("stream")
		if stmStart < len(rest) && rest[stmStart] == '\r' {
			stmStart++
		}
		if stmStart < len(rest) && rest[stmStart] == '\n' {
			stmStart++
		}

		var rawStream []byte
		if lenMatch := lenRe.FindStringSubmatch(dictStr); len(lenMatch) == 2 {
			sLen, _ := strconv.Atoi(lenMatch[1])
			if sLen > 0 && stmStart+sLen <= len(rest) {
				rawStream = rest[stmStart : stmStart+sLen]
			}
		}
		if rawStream == nil {
			endIdx := bytes.Index(rest[stmStart:], []byte("endstream"))
			if endIdx < 0 {
				continue
			}
			rawStream = bytes.TrimRight(rest[stmStart:stmStart+endIdx], "\r\n")
		}

		decoded := rawStream
		if strings.Contains(dictStr, "/FlateDecode") {
			zr, err := zlib.NewReader(bytes.NewReader(rawStream))
			if err != nil {
				continue
			}
			decompressed, err := io.ReadAll(zr)
			_ = zr.Close()
			if err != nil {
				continue
			}
			decoded = decompressed
		}

		if firstOff >= len(decoded) {
			continue
		}
		headerFields := strings.Fields(string(decoded[:firstOff]))
		for i := 0; i+1 < len(headerFields) && i/2 < nCount; i += 2 {
			oNum, err1 := strconv.Atoi(headerFields[i])
			oOff, err2 := strconv.Atoi(headerFields[i+1])
			if err1 != nil || err2 != nil {
				continue
			}
			if oNum == targetObjNum {
				absOff := firstOff + oOff
				if absOff < len(decoded) {
					return extractFirstDict(decoded[absOff:])
				}
			}
		}
	}
	return "", false
}

func findFirstPageRef(pdfBytes []byte, rootDict string) (int, int, string, bool) {
	pagesRe := regexp.MustCompile(`/Pages\s+(\d+)\s+(\d+)\s+R\b`)
	m := pagesRe.FindStringSubmatch(rootDict)
	if len(m) != 3 {
		return 0, 0, "", false
	}
	curNum, _ := strconv.Atoi(m[1])
	curGen, _ := strconv.Atoi(m[2])
	kidsRe := regexp.MustCompile(`/Kids\s*\[([^\]]+)\]`)
	refRe := regexp.MustCompile(`(\d+)\s+(\d+)\s+R`)

	for depth := 0; depth < 8; depth++ {
		dict, ok := findPDFObjectDict(pdfBytes, curNum, curGen)
		if !ok {
			return 0, 0, "", false
		}
		if regexp.MustCompile(`/Type\s*/Page\b`).MatchString(dict) && !regexp.MustCompile(`/Type\s*/Pages\b`).MatchString(dict) {
			return curNum, curGen, dict, true
		}
		km := kidsRe.FindStringSubmatch(dict)
		if len(km) != 2 {
			return 0, 0, "", false
		}
		rm := refRe.FindStringSubmatch(km[1])
		if len(rm) != 3 {
			return 0, 0, "", false
		}
		curNum, _ = strconv.Atoi(rm[1])
		curGen, _ = strconv.Atoi(rm[2])
	}
	return 0, 0, "", false
}

func injectPageAnnot(pageDict string, sigFieldObjNum int) string {
	newRef := fmt.Sprintf("%d 0 R", sigFieldObjNum)
	annotsRe := regexp.MustCompile(`/Annots\s*\[([^\]]*)\]`)
	if annotsRe.MatchString(pageDict) {
		return annotsRe.ReplaceAllStringFunc(pageDict, func(match string) string {
			inner := strings.TrimSuffix(strings.TrimSpace(match), "]")
			return fmt.Sprintf("%s %s]", inner, newRef)
		})
	}
	lastClose := strings.LastIndex(pageDict, ">>")
	if lastClose < 0 {
		return pageDict
	}
	return fmt.Sprintf("%s /Annots [%s] >>", strings.TrimSpace(pageDict[:lastClose]), newRef)
}

func buildSignatureAppearanceStream(signerName, reason string, signingTime time.Time) string {
	line1 := "Digitally Signed by " + escapePDFString(signerName)
	if len(line1) > 36 {
		line1 = line1[:36] + "..."
	}
	line2 := "Date: " + signingTime.UTC().Format("2006-01-02 15:04 UTC")
	line3 := "PMO Vault (RSA-SHA256)"
	if strings.TrimSpace(reason) != "" {
		line3 = escapePDFString(reason)
		if len(line3) > 36 {
			line3 = line3[:36] + "..."
		}
	}
	return fmt.Sprintf(
		"q\n0.95 0.98 0.96 rg\n0 0 220 54 re f\n0.06 0.46 0.30 RG\n1.2 w\n1 1 218 52 re S\nBT\n/F1 7.5 Tf\n0.04 0.35 0.22 rg\n8 39 Td\n(%s) Tj\n0 -12 Td\n(%s) Tj\n0 -12 Td\n(%s) Tj\nET\nQ",
		line1,
		line2,
		line3,
	)
}

func extractFirstDict(data []byte) (string, bool) {
	start := bytes.Index(data, []byte("<<"))
	if start < 0 {
		return "", false
	}
	depth := 0
	inParen := false
	escaped := false
	for i := start; i < len(data)-1; i++ {
		ch := data[i]
		if inParen {
			if escaped {
				escaped = false
				continue
			}
			if ch == '\\' {
				escaped = true
				continue
			}
			if ch == ')' {
				inParen = false
			}
			continue
		}
		if ch == '(' {
			inParen = true
			continue
		}
		if ch == '<' && data[i+1] == '<' {
			depth++
			i++
			continue
		}
		if ch == '>' && data[i+1] == '>' {
			depth--
			i++
			if depth == 0 {
				return string(data[start : i+1]), true
			}
		}
	}
	return "", false
}

func injectAcroFormField(pdfBytes []byte, rootDict string, sigFieldObjNum int) (updatedCatalog string, extraObjNum int, extraObjBody string) {
	newFieldRef := fmt.Sprintf("%d 0 R", sigFieldObjNum)

	// Cek apakah /AcroForm menunjuk ke indirect object (mis. /AcroForm 5 0 R)
	refRe := regexp.MustCompile(`/AcroForm\s+(\d+)\s+(\d+)\s+R\b`)
	if m := refRe.FindStringSubmatch(rootDict); len(m) == 3 {
		afNum, _ := strconv.Atoi(m[1])
		afGen, _ := strconv.Atoi(m[2])
		if afDict, ok := findPDFObjectDict(pdfBytes, afNum, afGen); ok {
			return rootDict, afNum, addFieldToAcroFormDict(afDict, newFieldRef)
		}
	}

	// Cek apakah /AcroForm adalah inline dictionary << ... >>
	afIdx := strings.Index(rootDict, "/AcroForm")
	if afIdx >= 0 {
		if inlineDict, ok := extractFirstDict([]byte(rootDict[afIdx:])); ok {
			updatedAF := addFieldToAcroFormDict(inlineDict, newFieldRef)
			updatedCatalog = strings.Replace(rootDict, inlineDict, updatedAF, 1)
			return updatedCatalog, 0, ""
		}
	}

	// Belum ada /AcroForm: tambahkan sebelum '>>' penutup Catalog
	lastClose := strings.LastIndex(rootDict, ">>")
	if lastClose < 0 {
		return rootDict, 0, ""
	}
	updatedCatalog = fmt.Sprintf(
		"%s /AcroForm << /Fields [%s] /SigFlags 3 >> >>",
		strings.TrimSpace(rootDict[:lastClose]),
		newFieldRef,
	)
	return updatedCatalog, 0, ""
}

func addFieldToAcroFormDict(afDict string, newFieldRef string) string {
	updated := afDict
	fieldsRe := regexp.MustCompile(`/Fields\s*\[([^\]]*)\]`)
	if fieldsRe.MatchString(updated) {
		updated = fieldsRe.ReplaceAllStringFunc(updated, func(match string) string {
			inner := strings.TrimSuffix(strings.TrimSpace(match), "]")
			return fmt.Sprintf("%s %s]", inner, newFieldRef)
		})
	} else {
		lastClose := strings.LastIndex(updated, ">>")
		if lastClose >= 0 {
			updated = fmt.Sprintf("%s /Fields [%s] >>", strings.TrimSpace(updated[:lastClose]), newFieldRef)
		}
	}

	sigFlagsRe := regexp.MustCompile(`/SigFlags\s+\d+`)
	if sigFlagsRe.MatchString(updated) {
		updated = sigFlagsRe.ReplaceAllString(updated, "/SigFlags 3")
	} else {
		lastClose := strings.LastIndex(updated, ">>")
		if lastClose >= 0 {
			updated = fmt.Sprintf("%s /SigFlags 3 >>", strings.TrimSpace(updated[:lastClose]))
		}
	}
	return updated
}

func extractPDFSignatureBlock(pdfBytes []byte) (*pdfExtractedSignature, error) {
	// Cari semua kemunculan /ByteRange [...] dan pilih signature dictionary terakhir yang valid
	brRe := regexp.MustCompile(`/ByteRange\s*\[\s*(\d+)\s+(\d+)\s+(\d+)\s+(\d+)\s*\]`)
	matches := brRe.FindAllSubmatchIndex(pdfBytes, -1)
	if len(matches) == 0 {
		return nil, errors.New("dokumen PDF ini tidak memiliki tanda tangan digital tertanam (/ByteRange tidak ditemukan)")
	}

	// Ambil /ByteRange terakhir (paling mutakhir pada incremental update)
	m := matches[len(matches)-1]
	a, _ := strconv.Atoi(string(pdfBytes[m[2]:m[3]]))
	b, _ := strconv.Atoi(string(pdfBytes[m[4]:m[5]]))
	c, _ := strconv.Atoi(string(pdfBytes[m[6]:m[7]]))
	d, _ := strconv.Atoi(string(pdfBytes[m[8]:m[9]]))

	// Ambil metadata opsional di sekitar dictionary /ByteRange
	ctxStart := m[0] - 512
	if ctxStart < 0 {
		ctxStart = 0
	}
	ctxEnd := m[1] + 512 + pdfSignatureHexLen
	if ctxEnd > len(pdfBytes) {
		ctxEnd = len(pdfBytes)
	}
	sigContext := string(pdfBytes[ctxStart:ctxEnd])

	meta := &pdfExtractedSignature{
		ByteRange: [4]int{a, b, c, d},
	}

	if nm := extractPDFLiteralField(sigContext, "/Name"); nm != "" {
		meta.Name = nm
	}
	if rsn := extractPDFLiteralField(sigContext, "/Reason"); rsn != "" {
		meta.Reason = rsn
	}
	if mStr := extractPDFLiteralField(sigContext, "/M"); mStr != "" {
		if t, ok := parsePDFTime(mStr); ok {
			meta.ModTime = &t
		}
	}

	return meta, nil
}

func extractPDFLiteralField(src, key string) string {
	idx := strings.Index(src, key)
	if idx < 0 {
		return ""
	}
	rest := strings.TrimLeft(src[idx+len(key):], " \t\r\n")
	if len(rest) == 0 || rest[0] != '(' {
		return ""
	}
	var out strings.Builder
	escaped := false
	for i := 1; i < len(rest); i++ {
		ch := rest[i]
		if escaped {
			out.WriteByte(ch)
			escaped = false
			continue
		}
		if ch == '\\' {
			escaped = true
			continue
		}
		if ch == ')' {
			return out.String()
		}
		out.WriteByte(ch)
	}
	return ""
}

func escapePDFString(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `(`, `\(`)
	s = strings.ReplaceAll(s, `)`, `\)`)
	s = strings.ReplaceAll(s, "\r", "")
	s = strings.ReplaceAll(s, "\n", " ")
	return s
}

func formatPDFTime(t time.Time) string {
	utc := t.UTC()
	return fmt.Sprintf("D:%04d%02d%02d%02d%02d%02dZ",
		utc.Year(), utc.Month(), utc.Day(),
		utc.Hour(), utc.Minute(), utc.Second(),
	)
}

func parsePDFTime(s string) (time.Time, bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "D:")
	if len(s) >= 14 {
		if t, err := time.Parse("20060102150405", s[:14]); err == nil {
			utc := t.UTC()
			return utc, true
		}
	}
	return time.Time{}, false
}
