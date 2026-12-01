package crypto

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"strings"
	"testing"
)

// buildSampleValidPDF membuat dokumen PDF 1.4 valid lengkap dengan Catalog, Pages, Page, Content Stream, xref, dan trailer.
func buildSampleValidPDF(contentText string) []byte {
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.4\n")

	offsets := make([]int, 5)

	offsets[1] = buf.Len()
	buf.WriteString("1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n")

	offsets[2] = buf.Len()
	buf.WriteString("2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n")

	offsets[3] = buf.Len()
	buf.WriteString("3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /Font << /F1 << /Type /Font /Subtype /Type1 /BaseFont /Helvetica >> >> >> >>\nendobj\n")

	streamBody := fmt.Sprintf("BT /F1 12 Tf 72 720 Td (%s) Tj ET\n", contentText)
	offsets[4] = buf.Len()
	buf.WriteString(fmt.Sprintf("4 0 obj\n<< /Length %d >>\nstream\n%sendstream\nendobj\n", len(streamBody), streamBody))

	xrefOffset := buf.Len()
	buf.WriteString("xref\n")
	buf.WriteString("0 5\n")
	buf.WriteString("0000000000 65535 f \n")
	for i := 1; i <= 4; i++ {
		buf.WriteString(fmt.Sprintf("%010d 00000 n \n", offsets[i]))
	}
	buf.WriteString(fmt.Sprintf("trailer\n<< /Size 5 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", xrefOffset))

	return buf.Bytes()
}

// buildSampleXRefStreamPDF membuat dokumen PDF 1.5 dengan Cross-Reference Stream (/Type /XRef).
func buildSampleXRefStreamPDF(contentText string) []byte {
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.5\n")

	offsets := make([]int, 5)
	offsets[1] = buf.Len()
	buf.WriteString("1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n")

	offsets[2] = buf.Len()
	buf.WriteString("2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n")

	offsets[3] = buf.Len()
	buf.WriteString("3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R >>\nendobj\n")

	streamBody := fmt.Sprintf("BT (%s) Tj ET\n", contentText)
	offsets[4] = buf.Len()
	buf.WriteString(fmt.Sprintf("4 0 obj\n<< /Length %d >>\nstream\n%sendstream\nendobj\n", len(streamBody), streamBody))

	xrefOffset := buf.Len()
	var xrefStream bytes.Buffer
	// Entry 0 (free)
	xrefStream.Write([]byte{0, 0, 0, 0, 0, 0xFF, 0xFF})
	for i := 1; i <= 4; i++ {
		xrefStream.WriteByte(1)
		var off [4]byte
		binary.BigEndian.PutUint32(off[:], uint32(offsets[i]))
		xrefStream.Write(off[:])
		xrefStream.Write([]byte{0, 0})
	}
	// Entry 5 (xref stream itself)
	xrefStream.WriteByte(1)
	var selfOff [4]byte
	binary.BigEndian.PutUint32(selfOff[:], uint32(xrefOffset))
	xrefStream.Write(selfOff[:])
	xrefStream.Write([]byte{0, 0})

	buf.WriteString(fmt.Sprintf(
		"5 0 obj\n<< /Type /XRef /Size 6 /Root 1 0 R /W [1 4 2] /Length %d >>\nstream\n",
		xrefStream.Len(),
	))
	buf.Write(xrefStream.Bytes())
	buf.WriteString(fmt.Sprintf("\nendstream\nendobj\nstartxref\n%d\n%%%%EOF\n", xrefOffset))

	return buf.Bytes()
}

func TestValidatePDFBytes(t *testing.T) {
	validPDF := buildSampleValidPDF("Valid PDF")

	if err := ValidatePDFBytes("kontrak.pdf", validPDF); err != nil {
		t.Fatalf("PDF valid seharusnya diterima, error: %v", err)
	}
	if err := ValidatePDFBytes("KONTRAK.PDF", validPDF); err != nil {
		t.Fatalf("PDF ekstensi huruf besar seharusnya diterima, error: %v", err)
	}
	if err := ValidatePDFBytes("kontrak.txt", validPDF); err == nil {
		t.Fatal("File non-.pdf seharusnya ditolak")
	}
	if err := ValidatePDFBytes("palsu.pdf", []byte("Not a PDF file")); err == nil {
		t.Fatal("File tanpa header %PDF- seharusnya ditolak")
	}
	if err := ValidatePDFBytes("kosong.pdf", []byte("%PDF")); err == nil {
		t.Fatal("File PDF terpotong seharusnya ditolak")
	}
}

func TestSignAndVerifyEmbeddedPDF_ValidAndTampering(t *testing.T) {
	pubPEM, privPEM, err := GenerateRSAKeyPair()
	if err != nil {
		t.Fatalf("Gagal membuat kunci RSA: %v", err)
	}

	originalPDF := buildSampleValidPDF("Surat Peminjaman Alat Lab Alpro 2026")
	signedPDF, sigHex, err := SignPDF(originalPDF, privPEM, "alice", "Persetujuan Dokumen PMO")
	if err != nil {
		t.Fatalf("SignPDF gagal: %v", err)
	}
	if sigHex == "" {
		t.Fatal("SignatureHex tidak boleh kosong")
	}

	// Pastikan struktur incremental update tertanam rapi di dalam PDF
	if !bytes.HasPrefix(signedPDF, originalPDF) {
		t.Fatal("Signed PDF harus mempertahankan byte PDF asli sebagai prefix (incremental update)")
	}
	for _, marker := range []string{"/Type /Sig", "/Filter /Adobe.PPKLite", "/SubFilter /adbe.pkcs7.detached", "/ByteRange", "/Contents <", "/AcroForm", "/SigFlags 3"} {
		if !bytes.Contains(signedPDF, []byte(marker)) {
			t.Fatalf("Marker PDF signature %q tidak ditemukan dalam hasil signed PDF", marker)
		}
	}

	// Verifikasi dengan VerifyEmbeddedPDFSignature (tanpa kunci eksternal)
	info, err := VerifyEmbeddedPDFSignature(signedPDF)
	if err != nil {
		t.Fatalf("VerifyEmbeddedPDFSignature gagal untuk PDF sah: %v", err)
	}
	if !info.Valid || info.Signer != "alice" || info.ByteRange[0] != 0 || info.ByteRange[2]+info.ByteRange[3] != len(signedPDF) {
		t.Fatalf("Metadata verifikasi tidak sesuai: %+v", info)
	}

	// Verifikasi dengan VerifyPDFSignature (mencocokkan PublicKeyPEM pemilik)
	infoWithKey, err := VerifyPDFSignature(signedPDF, pubPEM)
	if err != nil || !infoWithKey.Valid {
		t.Fatalf("VerifyPDFSignature gagal untuk pemilik sah: %v", err)
	}

	// Uji Tampering 1: Modifikasi 1 byte pada konten PDF asli
	tamperedContent := make([]byte, len(signedPDF))
	copy(tamperedContent, signedPDF)
	targetIdx := bytes.Index(tamperedContent, []byte("2026"))
	if targetIdx < 0 {
		t.Fatal("Substring uji tidak ditemukan")
	}
	tamperedContent[targetIdx+3] = '7' // 2026 -> 2027

	if _, err := VerifyEmbeddedPDFSignature(tamperedContent); err == nil {
		t.Fatal("KEAMANAN JEBOL: Modifikasi 1 byte pada konten PDF harus ditolak!")
	}

	// Uji Tampering 2: Modifikasi 1 karakter hex pada /Contents signature
	tamperedSig := make([]byte, len(signedPDF))
	copy(tamperedSig, signedPDF)
	contentsIdx := bytes.Index(tamperedSig, []byte("/Contents <"))
	if contentsIdx < 0 {
		t.Fatal("/Contents tidak ditemukan")
	}
	hexPos := contentsIdx + len("/Contents <") + 10
	if tamperedSig[hexPos] == 'a' {
		tamperedSig[hexPos] = 'b'
	} else {
		tamperedSig[hexPos] = 'a'
	}
	if _, err := VerifyEmbeddedPDFSignature(tamperedSig); err == nil {
		t.Fatal("KEAMANAN JEBOL: Modifikasi byte signature /Contents harus ditolak!")
	}

	// Uji Tampering 3: Shadow / Incremental Save Attack (menambahkan byte setelah %%EOF)
	shadowPDF := append(append([]byte{}, signedPDF...), []byte("\n% shadow appended payload\n")...)
	if _, err := VerifyEmbeddedPDFSignature(shadowPDF); err == nil {
		t.Fatal("KEAMANAN JEBOL: Tambahan byte setelah /ByteRange (shadow attack) harus ditolak!")
	}
}

func TestVerifyPDFSignature_RejectsWrongPublicKeyAndUnsigned(t *testing.T) {
	alicePub, alicePriv, err := GenerateRSAKeyPair()
	if err != nil {
		t.Fatalf("Keygen Alice gagal: %v", err)
	}
	bobPub, _, err := GenerateRSAKeyPair()
	if err != nil {
		t.Fatalf("Keygen Bob gagal: %v", err)
	}

	unsignedPDF := buildSampleValidPDF("Dokumen Belum Ditandatangani")
	if _, err := VerifyEmbeddedPDFSignature(unsignedPDF); err == nil {
		t.Fatal("PDF tanpa tanda tangan seharusnya ditolak")
	}

	signedPDF, _, err := SignPDF(unsignedPDF, alicePriv, "alice", "Test Impersonation")
	if err != nil {
		t.Fatalf("SignPDF gagal: %v", err)
	}

	// Cocok dengan kunci Alice
	if _, err := VerifyPDFSignature(signedPDF, alicePub); err != nil {
		t.Fatalf("Seharusnya valid dengan kunci publik Alice: %v", err)
	}

	// Ditolak dengan kunci Bob
	info, err := VerifyPDFSignature(signedPDF, bobPub)
	if err == nil || (info != nil && info.Valid) {
		t.Fatal("KEAMANAN JEBOL: Verifikasi harus gagal jika dibandingkan dengan kunci publik user lain!")
	}
}

func TestSignAndVerifyXRefStreamPDF(t *testing.T) {
	pubPEM, privPEM, err := GenerateRSAKeyPair()
	if err != nil {
		t.Fatalf("Keygen gagal: %v", err)
	}

	xrefPDF := buildSampleXRefStreamPDF("Dokumen PDF 1.5 XRef Stream")
	signedPDF, _, err := SignPDF(xrefPDF, privPEM, "charlie", "XRef Stream Test")
	if err != nil {
		t.Fatalf("SignPDF pada PDF XRef stream gagal: %v", err)
	}

	if !strings.Contains(string(signedPDF[len(xrefPDF):]), "/Type /XRef") {
		t.Fatal("Incremental update untuk PDF XRef stream harus menulis /Type /XRef")
	}

	info, err := VerifyPDFSignature(signedPDF, pubPEM)
	if err != nil || !info.Valid || info.Signer != "charlie" {
		t.Fatalf("Verifikasi PDF XRef stream gagal: %v (%+v)", err, info)
	}

	// 1-byte tampering
	tampered := append([]byte{}, signedPDF...)
	idx := bytes.Index(tampered, []byte("Stream"))
	tampered[idx] = 's'
	if _, err := VerifyPDFSignature(tampered, pubPEM); err == nil {
		t.Fatal("Tampering pada PDF XRef stream harus terdeteksi")
	}
}

func TestSignAndVerifyMinimalPDFHeaderFallback(t *testing.T) {
	pubPEM, privPEM, err := GenerateRSAKeyPair()
	if err != nil {
		t.Fatalf("Keygen gagal: %v", err)
	}

	minimalPDF := []byte("%PDF-1.4 Dokumen Kontrak Peminjaman Alat Lab Alpro 2026")
	signed, _, err := SignPDF(minimalPDF, privPEM, "dana", "Minimal Fallback")
	if err != nil {
		t.Fatalf("SignPDF minimal gagal: %v", err)
	}

	info, err := VerifyPDFSignature(signed, pubPEM)
	if err != nil || !info.Valid {
		t.Fatalf("VerifyPDFSignature minimal gagal: %v", err)
	}

	tampered := append([]byte{}, signed...)
	tampered[15] ^= 0x01
	if _, err := VerifyPDFSignature(tampered, pubPEM); err == nil {
		t.Fatal("Tampering pada PDF minimal harus terdeteksi")
	}
}

func TestValidatePDFBytes_LeadingBytesAndEncrypted(t *testing.T) {
	// Leading whitespace / BOM sebelum %PDF- (sesuai ISO 32000 1024-byte header window)
	withLeading := append([]byte("\xEF\xBB\xBF\n  "), buildSampleValidPDF("Leading BOM")...)
	if err := ValidatePDFBytes("bom.pdf", withLeading); err != nil {
		t.Fatalf("PDF dengan leading bytes dalam 1024 byte pertama harus valid: %v", err)
	}

	// PDF dengan /Encrypt di trailer harus ditolak dengan pesan informatif
	encryptedPDF := []byte("%PDF-1.4\n1 0 obj\n<< /Type /Catalog >>\nendobj\ntrailer\n<< /Size 2 /Root 1 0 R /Encrypt 2 0 R >>\nstartxref\n9\n%%EOF\n")
	if err := ValidatePDFBytes("locked.pdf", encryptedPDF); err == nil || !strings.Contains(err.Error(), "/Encrypt") {
		t.Fatalf("expected error /Encrypt untuk PDF terproteksi password, got: %v", err)
	}
}

func TestSignAndVerifyCompressedObjStmPDF(t *testing.T) {
	pubPEM, privPEM, err := GenerateRSAKeyPair()
	if err != nil {
		t.Fatalf("Keygen gagal: %v", err)
	}

	// Simulasi PDF 1.5+ (Chrome/Word/Google Docs) di mana /Root (1), /Pages (2), dan /Page (3)
	// berada di dalam Compressed Object Stream (/Type /ObjStm, /FlateDecode) objek 4.
	obj1 := "<< /Type /Catalog /Pages 2 0 R >>"
	obj2 := "<< /Type /Pages /Kids [3 0 R] /Count 1 >>"
	obj3 := "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] >>"

	var bodyBuf bytes.Buffer
	off1 := bodyBuf.Len()
	bodyBuf.WriteString(obj1 + " ")
	off2 := bodyBuf.Len()
	bodyBuf.WriteString(obj2 + " ")
	off3 := bodyBuf.Len()
	bodyBuf.WriteString(obj3)

	headerStr := fmt.Sprintf("1 %d 2 %d 3 %d ", off1, off2, off3)
	var rawObjStm bytes.Buffer
	rawObjStm.WriteString(headerStr)
	rawObjStm.Write(bodyBuf.Bytes())

	var compressed bytes.Buffer
	zw := zlib.NewWriter(&compressed)
	_, _ = zw.Write(rawObjStm.Bytes())
	_ = zw.Close()

	var pdf bytes.Buffer
	pdf.WriteString("%PDF-1.5\n")

	objStmOff := pdf.Len()
	pdf.WriteString(fmt.Sprintf(
		"4 0 obj\n<< /Type /ObjStm /N 3 /First %d /Filter /FlateDecode /Length %d >>\nstream\n",
		len(headerStr),
		compressed.Len(),
	))
	pdf.Write(compressed.Bytes())
	pdf.WriteString("\nendstream\nendobj\n")

	xrefOff := pdf.Len()
	var xrefStream bytes.Buffer
	// obj 4 (type 1), obj 5 (type 1)
	xrefStream.WriteByte(1)
	_ = binary.Write(&xrefStream, binary.BigEndian, uint32(objStmOff))
	_ = binary.Write(&xrefStream, binary.BigEndian, uint16(0))
	xrefStream.WriteByte(1)
	_ = binary.Write(&xrefStream, binary.BigEndian, uint32(xrefOff))
	_ = binary.Write(&xrefStream, binary.BigEndian, uint16(0))

	pdf.WriteString(fmt.Sprintf(
		"5 0 obj\n<< /Type /XRef /Size 6 /Root 1 0 R /W [1 4 2] /Index [4 2] /Length %d >>\nstream\n",
		xrefStream.Len(),
	))
	pdf.Write(xrefStream.Bytes())
	pdf.WriteString(fmt.Sprintf("\nendstream\nendobj\nstartxref\n%d\n%%%%EOF\n", xrefOff))

	signedPDF, _, err := SignPDF(pdf.Bytes(), privPEM, "eve@its.ac.id", "ObjStm Test")
	if err != nil {
		t.Fatalf("SignPDF pada PDF /ObjStm gagal: %v", err)
	}

	incUpdate := string(signedPDF[pdf.Len():])
	if !strings.Contains(incUpdate, "/AcroForm") || !strings.Contains(incUpdate, "/SigFlags 3") {
		t.Fatal("Catalog dari /ObjStm harus diperbarui dengan /AcroForm dan /SigFlags 3")
	}
	if !strings.Contains(incUpdate, "/AP << /N") || !strings.Contains(incUpdate, "/Annots") {
		t.Fatal("Visual signature stamp (/AP /N) dan /Annots halaman 1 harus ditambahkan")
	}

	info, err := VerifyPDFSignature(signedPDF, pubPEM)
	if err != nil || !info.Valid || info.Signer != "eve@its.ac.id" {
		t.Fatalf("VerifyPDFSignature pada PDF /ObjStm gagal: %v (%+v)", err, info)
	}
}
