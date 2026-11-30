# Klasifikasi Data dan Kepatuhan Regulasi Perlindungan Data (UU PDP & GDPR)

Dokumen ini mendokumentasikan klasifikasi seluruh data yang dikelola dalam platform **PMO (Peminjaman Menjadi Online)**, membedakan secara tegas antara **persyaratan hukum (legal requirements)** dan **keputusan desain teknik (engineering decisions)**.

---

## 1. Klasifikasi Data Berdasarkan Regulasi

Sesuai Undang-Undang Republik Indonesia Nomor 27 Tahun 2022 tentang Pelindungan Data Pribadi (UU PDP) dan General Data Protection Regulation (GDPR), data yang diproses oleh PMO diklasifikasikan sebagai berikut:

### A. Data Pribadi yang Bersifat Spesifik / Sensitif

| Elemen Data | Kategori UU PDP | Kategori GDPR | Alasan Perlindungan & Dampak Risiko |
| :--- | :--- | :--- | :--- |
| **Pindaian Dokumen Identitas (KTP/KTM/Paspor)** | Pasal 4 Ayat (2) Huruf a & e | Article 9 (Special Category / Official ID) | Memuat NIK dan data kependudukan sensitif. Kebocoran data ini dapat memicu pencurian identitas (*identity theft*), penipuan finansial, atau pendaftaran pinjaman online ilegal oleh pihak tidak bertanggung jawab. |
| **Foto Profil / Foto Wajah Pengguna** | Pasal 4 Ayat (2) Huruf f (Data Biometrik) | Article 9 (Biometric Data) | Merupakan data pengenal fisik unik yang dapat diidentifikasi secara visual maupun biometrik. Wajib dilindungi dari pengunduhan massal tanpa otorisasi. |
| **Catatan Transaksi & Status Peminjaman** | Pasal 4 Ayat (2) Huruf d (Data Keuangan Pribadi) | Article 6 & Recital 51 | Informasi riwayat pinjaman dan status tanggungan anggota merupakan data privat finansial yang berpotensi merusak reputasi jika diekspos ke publik. |

### B. Data Pribadi yang Bersifat Umum

| Elemen Data | Kategori UU PDP | Kategori GDPR | Alasan Perlindungan |
| :--- | :--- | :--- | :--- |
| **Nama Lengkap** | Pasal 4 Ayat (3) Huruf a | Article 6 (Personal Data) | Identitas subjek data untuk keperluan kontrak keanggotaan dan peminjaman. |
| **Alamat Email** | Pasal 4 Ayat (3) Huruf b | Article 6 (Personal Data) | Pengenal komunikasi dan kredensial login akun. |
| **Nomor Kontak / WhatsApp** | Pasal 4 Ayat (3) Huruf b | Article 6 (Personal Data) | Komunikasi darurat penyerahan/pengembalian barang. |

---

## 2. Pemisahan Persyaratan Hukum dari Keputusan Desain Aplikasi

Penting untuk membedakan antara mandat hukum yang harus dipenuhi dan keputusan arsitektur yang diambil oleh tim pengembang:

### A. Persyaratan Hukum (Legal Mandates)
1. **Prinsip Minimisasi Data (*Data Minimization* - UU PDP Pasal 16 ayat 2b, GDPR Art. 5(1)(c)):**
   - Platform hanya mengumpulkan data yang benar-benar relevan untuk verifikasi keanggotaan dan pengelolaan peminjaman barang.
2. **Kerahasiaan dan Keamanan Pemrosesan (*Confidentiality & Integrity* - UU PDP Pasal 35, GDPR Art. 32):**
   - Pengendali Data Pribadi wajib melindungi data dari perusakan, kehilangan, atau akses tidak sah melalui penerapan enkripsi dan kontrol akses teknis.
3. **Hak Pencabutan Persetujuan (*Consent Revocation* - UU PDP Pasal 40, GDPR Art. 7(3)):**
   - Pemilik data berhak mencabut izin akses dokumen privat yang sebelumnya telah ia bagikan kepada pengguna lain.
4. **Pencatatan Audit (*Accountability & Audit Trail* - UU PDP Pasal 29):**
   - Seluruh aktivitas akses data sensitif (unggah, unduh, persetujuan, penolakan, pencabutan) wajib tercatat dalam log audit.

### B. Keputusan Desain Aplikasi (Engineering Design Decisions)
1. **Envelope Encryption (AES-256-GCM):**
   - Regulasi mengharuskan data terlindungi secara kuat, namun pemilihan mekanisme *Envelope Encryption* (DEK acak 256-bit unik per berkas yang dibungkus KEK Master) adalah keputusan desain untuk membatasi *blast radius* jika satu kunci bocor.
2. **Pemisahan Storage Fisik dari Basis Data:**
   - Menyimpan ciphertext dokumen di filesystem lokal terisolasi (`/storage/vault`) dan metadata di SQLite (`pmo.db`), sehingga peretasan pada satu lapisan tidak secara otomatis membocorkan isi berkas fisik.
3. **Validasi Profil Lengkap Sebelum Akses:**
   - Keputusan bisnis PMO untuk mewajibkan kelengkapan nama dan foto profil terverifikasi (*magic bytes*) sebelum pengguna dapat mengakses dasbor operasional Provider maupun Borrower.
4. **Pemberian Label Peringatan pada DES dan RC4:**
   - Keputusan desain akademik untuk memisahkan implementasi tugas perbandingan performa (DES-CBC-HMAC dan RC4-HMAC) dengan memberikan label peringatan tegas di UI/backend bahwa algoritma tersebut tidak aman untuk produksi.
