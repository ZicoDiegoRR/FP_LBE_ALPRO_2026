# Desain Kriptografi Perlindungan Data Tersimpan (Tugas 1: AES, DES, RC4)

Dokumen ini menjelaskan arsitektur kriptografi untuk perlindungan dokumen yang disimpan di brankas PMO, mode operasi, siklus hidup kunci, serta pemisahan tegas antara cipher produksi dan cipher akademik.

---

## 1. Arsitektur Envelope Encryption (AES-256-GCM) - Standar Produksi

PMO menggunakan pola **Envelope Encryption** untuk seluruh dokumen privat produksi:

```
[ Master Key / KEK ] (32 Bytes Base64 di .env)
        │
        ▼ (Wraps DEK via AES-256-GCM)
[ Wrapped DEK ] (Disimpan di tabel documents SQLite)
        │
        ▼ (Unwraps di memori saat authorized)
[ Plaintext DEK ] (32 Bytes acak per berkas)
        │
        ▼ (Encrypts / Decrypts Berkas via AES-256-GCM)
[ Berkas Fisik Terenkripsi PMOE ] (Disimpan di /storage/vault)
```

### Format Berkas Terenkripsi (`PMOE` Header)
Berkas terenkripsi disimpan dengan header biner bervolume rendah (23 byte):
```
0                   1                   2                   3
0 1 2 3 4 5 6 7 8 9 0 1 2 3 4 5 6 7 8 9 0 1 2 3 4 5 6 7 8 9 0 1
+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+
| Magic 'P' 'M' 'O' 'E' | Version (0x01) | Alg (0x01) | NonceLen |
+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+
|                      GCM Nonce (12 Bytes)                     |
+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+
|                  Ciphertext Berkas + Tag GCM (16B)            |
|                              ...                              |
+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+
```

- **Authenticated Additional Data (AAD):** `owner:<OwnerID>:<StorageKey>`.
  Mencegah serangan *ciphertext transplantation* (memindahkan ciphertext milik pengguna A ke entri basis data milik pengguna B).
- **Keunggulan:** Integritas dan kerahasiaan terjamin secara bersamaan (*AEAD*), mendeteksi modifikasi atau korupsi bit data sekecil apapun.

---

## 2. Implementasi Cipher Akademik (DES-CBC-HMAC & RC4-HMAC)

Untuk pemenuhan tugas komparasi akademik, sistem PMO mendukung pemilihan cipher alternatif dengan rancangan yang tetap menerapkan pengamanan terbaik yang memungkinkan (*defense-in-depth*):

### A. DES-CBC-HMAC
- **Algoritma:** Data Encryption Standard (DES), mode CBC (Cipher Block Chaining).
- **Ukuran Kunci:** 8 Byte (64-bit fisik, 56-bit efektif).
- **Integritas:** Menggunakan skema **Encrypt-then-MAC** dengan HMAC-SHA256 (32 byte tag).
- **Padding:** PKCS#7 padding pada blok 8 byte.
- **Risiko & Peringatan:**
  > ⚠️ **PERINGATAN AKADEMIK:** DES memiliki ruang kunci efektif yang sangat kecil (2^56) dan rentan terhadap serangan brute-force dalam hitungan jam menggunakan perangkat keras modern (mis. EFF Deep Crack). Algoritma ini dilarang keras untuk data produksi.

### B. RC4-HMAC
- **Algoritma:** Rivest Cipher 4 (RC4) - Stream Cipher.
- **Ukuran Kunci:** 16 Byte.
- **Penanganan Nonce:** Karena RC4 tidak memiliki mode blok, setiap enkripsi membangkitkan nonce 16-byte acak dan menurunkan session key baru via `SHA256(DEK || Nonce)` untuk mencegah kebocoran *keystream reuse*.
- **Integritas:** Menggunakan HMAC-SHA256 pada payload `[Nonce || Ciphertext]`.
- **Risiko & Peringatan:**
  > ⚠️ **PERINGATAN AKADEMIK:** RC4 memiliki kelemahan bias statistik pada byte-byte awal aliran kunci (*Fluhrer-Mantin-Shamir attack*, RFC 7465). Dilarang digunakan dalam protokol keamanan modern (telah dicabut dari TLS/SSL).

---

## 3. Siklus Hidup dan Pengelolaan Kunci (Key Management)

1. **Master Key (KEK):**
   - Dibangkitkan dengan entropi kriptografis tinggi (`crypto/rand`) 32 byte.
   - Disimpan di lingkungan server melalui environment variable `PMO_MASTER_KEY`.
   - Tidak pernah disimpan di basis data atau repositori git.
2. **Data Encryption Key (DEK):**
   - Kunci unik acak 256-bit dibangkitkan untuk setiap berkas yang diunggah.
   - Segera dibungkus (*wrapped*) oleh KEK dan disimpan dalam bentuk terenkripsi di basis data SQLite.
   - Plaintext DEK dibersihkan dari memori Go menggunakan fungsi `clear(dek)` segera setelah operasi enkripsi/dekripsi selesai.
3. **Pengambilan Berkas oleh Pengguna Terautentikasi:**
   - Server memverifikasi otorisasi kepemilikan dokumen (`doc.OwnerID == actor.ID`).
   - Plaintext DEK dibuka di memori, ciphertext didekripsi, dan integritas hash SHA-256 diverifikasi terhadap hash awal sebelum dikirimkan kembali ke klien.
