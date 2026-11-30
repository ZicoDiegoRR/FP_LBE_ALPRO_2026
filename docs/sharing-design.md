# Desain Mekanisme Berbagi Dokumen Privat (Tugas 2: X25519)

Dokumen ini mendokumentasikan arsitektur pembagian berkas privat antar pengguna (Provider dan Borrower) tanpa membagikan kunci privat atau membocorkan kunci simetris di saluran publik.

---

## 1. Alur Bisnis Berbagi Dokumen

1. **Permohonan (Request):** Pengguna B mengajukan permintaan akses ke Dokumen milik Pengguna A dengan menyertakan alasan.
2. **Peninjauan (Review):** Pengguna A melihat permohonan masuk di antarmuka Brankas Berbagi miliknya.
3. **Persetujuan & Enkripsi Kunci Asimetris:**
   - Pengguna A menyetujui permohonan dengan memasukkan passphrase kunci miliknya.
   - Server membuka DEK dokumen, lalu membungkus DEK tersebut menggunakan kunci publik X25519 Pengguna B melalui derivasi kunci bersama HKDF-SHA256 (Diffie-Hellman Curve25519).
4. **Pembangkitan Paket Kunci (Share Package):**
   - Server membangkitkan teks paket kunci berformat Base64 JSON berisi `wrapped_dek`, `share_nonce`, dan `owner_pub_key`.
5. **Distribusi Kunci Manual di Luar Aplikasi:**
   - Pengguna A menyalin teks paket kunci dan mengirimkannya kepada Pengguna B melalui saluran komunikasi eksternal (seperti **WhatsApp** atau **Email**).
   - Pengiriman manual ini aman karena paket kunci telah dienkripsi secara asimetris; hanya kunci privat Pengguna B yang dapat membukanya.
6. **Akses & Dekripsi oleh Penerima:**
   - Pengguna B mengunduh dokumen bersama dengan memasukkan passphrase kunci privat miliknya.
   - Server melakukan pertukaran ECDH untuk memulihkan DEK dan mendekripsi berkas untuk diunduh.
7. **Pencabutan Izin (Revocation):**
   - Pengguna A dapat mencabut izin kapan saja. Setelah dicabut, server langsung memutus akses unduh berkas di sistem.
   - *Catatan Batasan:* Pencabutan mencegah unduhan berikutnya melalui aplikasi, namun tidak dapat menghapus fisik berkas yang telah sempat diunduh lokal oleh penerima sebelumnya.

---

## 2. Rincian Teknis Kriptografi Berbagi

```
[ Pengguna A (Pemilik) ]                             [ Pengguna B (Penerima) ]
PrivKey_A (Terenkripsi Argon2id)                    PrivKey_B (Terenkripsi Argon2id)
PubKey_A (Tersimpan di DB)                           PubKey_B (Tersimpan di DB)
          │                                                   │
          └───────────── ECDH: X25519(Priv_A, Pub_B) ─────────┘
                                   │
                                   ▼
                   Shared Secret (Curve25519 Point)
                                   │
                                   ▼ (HKDF-SHA256 + Context Info)
                          Wrap Key (32 Bytes)
                                   │
                                   ▼
             Wrapped DEK = AES-256-GCM(WrapKey, ShareNonce, DEK)
```

- **Perlindungan Kunci Privat di Server:**
  Kunci privat X25519 pengguna dienkripsi dengan kunci yang diturunkan dari passphrase pengguna menggunakan **Argon2id** (memory: 64MB, iterations: 3, parallelism: 2). Server tidak pernah menyimpan passphrase maupun kunci privat dalam bentuk plaintext.
- **Pembedaan Kode Akses vs Kunci Dekripsi:**
  - *Kode Akses / Access Code Hash:* Hash SHA-256 dari paket data otorisasi yang dicatat di basis data untuk memverifikasi validitas permohonan.
  - *Kunci Dekripsi:* Kunci simetris DEK yang dibungkus di dalam paket data terenkripsi asimetris.
