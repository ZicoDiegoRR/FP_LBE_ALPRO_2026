# Desain Tanda Tangan Digital Dokumen PDF (Tugas 3: ECDSA-P256-SHA256)

Dokumen ini mendokumentasikan implementasi fitur tanda tangan digital PDF mandiri pada platform PMO, format penyematan data, serta mekanisme verifikasi integritas dan deteksi pemalsuan dokumen.

---

## 1. Algoritma dan Standar Kriptografi

- **Algoritma Asimetris:** ECDSA (Elliptic Curve Digital Signature Algorithm) menggunakan kurva standar NIST P-256 (secp256r1), sesuai FIPS 186-4.
- **Fungsi Hash Kriptografis:** Secure Hash Algorithm 256-bit (SHA-256).
- **Format Tanda Tangan:** ASN.1 DER sequence yang memuat pasangan integer `(r, s)`.
- **Proteksi Kunci Privat:** Kunci privat penandatangan dienkripsi menggunakan Argon2id dan AES-256-GCM berbasis passphrase rahasia milik masing-masing pengguna.

---

## 2. Format Penyematan Tanda Tangan di Berkas PDF

Sesuai spesifikasi PDF ISO 32000, konten setelah blok trailer akhir diperlakukan sebagai metadata/anotasi non-struktural yang tidak merusak rendering visual pada pembaca PDF pihak ketiga (Adobe Acrobat, Google Chrome, Edge, Sumatra PDF).

PMO menyematkan blok tanda tangan kriptografis mandiri pada bagian akhir dokumen:

```text
%PDF-1.4
... (Objek Konten PDF Asli: Halaman, Teks, Gambar, Font) ...
trailer
<< /Size 12 /Root 1 0 R >>
startxref
12345
%%EOF

%%PMO-SIGNATURE-START%%
% Signer: provider@example.com
% Algorithm: ECDSA-P256-SHA256
% DocHash: 4a2b9c7d8e... (SHA-256 dokumen asli sebelum marker)
% Signature: 3045022100... (DER-encoded ASN.1 r,s dalam heksadesimal)
% Timestamp: 2026-11-30T12:00:00Z
%%PMO-SIGNATURE-END%%
```

---

## 3. Logika Penandatanganan (Signing Flow)

```
[ Berkas PDF Asli ]
        │
        ├─► Bersihkan tanda tangan PMO lama (jika ada)
        │
        ├─► Hitung SHA-256 (Original Content) ──► docHash
        │                                           │
[ Passphrase ] ──► Buka Private Key ECDSA          │
                          │                         │
                          ▼                         ▼
                  ecdsa.Sign(PrivKey, docHash) ──► (r, s)
                                                    │
                                                    ▼ (ASN.1 DER -> Hex)
                                               signatureHex
                                                    │
                                                    ▼
                 [ Gabungkan Original Content + Blok Signature ]
                                                    │
                                                    ▼
                                            [ Signed PDF File ]
```

---

## 4. Logika Verifikasi & Deteksi Modifikasi (Verification & Tamper Detection Flow)

Proses verifikasi dilakukan tanpa bergantung pada library pihak ketiga untuk memastikan kepatuhan logika:

```
[ Berkas PDF yang Diuji ]
        │
        ▼
Cari Marker "%%PMO-SIGNATURE-START%%" dan "%%PMO-SIGNATURE-END%%"
        │
        ├─► Tidak Ditemukan: Dokumen TIDAK memiliki tanda tangan digital PMO
        │
        ▼ Ditemukan
1. Ekstrak Metadata: SignerEmail, Algorithm, DocHash, SignatureHex, Timestamp
2. Pisahkan Isi Dokumen: Ambil seluruh byte sebelum marker tanda tangan
3. Hitung Ulang Hash: currentHash = SHA256(byte sebelum marker)
        │
        ├─► currentHash != DocHash:
        │     🚨 STATUS: DOKUMEN TELAH DIMODIFIKASI (TAMPERED)!
        │     (Isi PDF telah diubah setelah penandatanganan)
        │
        ▼ currentHash == DocHash (Dokumen Utuh)
4. Ambil Kunci Publik Penandatangan: Berdasarkan SignerEmail dari database PMO
5. Verifikasi Kriptografis: ecdsa.Verify(PublicKey, currentHash, r, s)
        │
        ├─► False: Tanda tangan palsu / kunci publik tidak cocok
        │
        ▼ True
    ✅ STATUS: TANDA TANGAN SAH & VALID (DOKUMEN OTENTIK)
```

---

## 5. Batasan dan Kompatibilitas Pembaca PDF Pihak Ketiga

- **Visual Rendering:** Berkas PDF yang ditandatangani oleh PMO dapat dibuka, dibaca, dan dicetak dengan sempurna di seluruh PDF viewer modern (Adobe Acrobat, peramban Chrome, Edge, Firefox) tanpa muncul peringatan berkas korup.
- **Validasi di Pembaca Pihak Ketiga (Adobe Acrobat Signatures Panel):**
  Untuk memunculkan centang hijau resmi pada panel *Adobe Acrobat Digital Signatures Panel*, dokumen harus mematuhi format PKCS#7 / CMS (Cryptographic Message Syntax) PAdES yang menggunakan sertifikat X.509 terdaftar dalam *Adobe Approved Trust List* (AATL) dengan biaya lisensi otoritas sertifikat publik.
  PMO mengimplementasikan logika penandatanganan mandiri (ECDSA-P256-SHA256) pada tingkat protokol aplikasi, sehingga pembuktian matematis integritas dan otentikasi dapat diaudit secara independen tanpa ketergantungan pada ekosistem berbayar Adobe.
