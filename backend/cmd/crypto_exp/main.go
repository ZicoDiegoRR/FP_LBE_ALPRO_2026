package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/des"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rc4"
	"crypto/sha256"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"strconv"
	"time"
)

type cipherRunner struct {
	name    string
	encrypt func(pt []byte) ([]byte, error)
	decrypt func(ct []byte) ([]byte, error)
}

func main() {
	sizes := []int{16 * 1024, 256 * 1024, 1024 * 1024, 10 * 1024 * 1024}
	const iterations = 20

	runners := []cipherRunner{
		{name: "AES-256-GCM", encrypt: encryptAESGCM, decrypt: decryptAESGCM},
		{name: "DES-CBC-HMAC", encrypt: encryptDESCBCHMAC, decrypt: decryptDESCBCHMAC},
		{name: "RC4-HMAC", encrypt: encryptRC4HMAC, decrypt: decryptRC4HMAC},
	}

	outFile, err := os.Create("results_raw.csv")
	if err != nil {
		panic(err)
	}
	defer outFile.Close()

	w := csv.NewWriter(outFile)
	defer w.Flush()

	_ = w.Write([]string{
		"go_version", "os", "arch", "cpus",
		"algorithm", "plaintext_bytes", "ciphertext_bytes", "iterations",
		"avg_enc_ms", "avg_dec_ms", "enc_mb_per_s", "dec_mb_per_s",
		"avg_alloc_enc_bytes", "avg_alloc_dec_bytes", "integrity_all_ok",
	})

	for _, sz := range sizes {
		dummy := make([]byte, sz)
		if _, err := io.ReadFull(rand.Reader, dummy); err != nil {
			panic(err)
		}
		origHash := sha256.Sum256(dummy)

		for _, r := range runners {
			ctWarm, err := r.encrypt(dummy)
			if err != nil {
				panic(err)
			}
			if _, err := r.decrypt(ctWarm); err != nil {
				panic(err)
			}

			var totalEncNs, totalDecNs int64
			var totalAllocEnc, totalAllocDec uint64
			var lastCtLen int
			allOK := true

			for i := 0; i < iterations; i++ {
				runtime.GC()
				var m1, m2 runtime.MemStats
				runtime.ReadMemStats(&m1)
				t0 := time.Now()
				ct, err := r.encrypt(dummy)
				encDur := time.Since(t0)
				runtime.ReadMemStats(&m2)
				if err != nil {
					panic(err)
				}
				totalEncNs += encDur.Nanoseconds()
				totalAllocEnc += m2.TotalAlloc - m1.TotalAlloc
				lastCtLen = len(ct)

				runtime.GC()
				runtime.ReadMemStats(&m1)
				t1 := time.Now()
				pt, err := r.decrypt(ct)
				decDur := time.Since(t1)
				runtime.ReadMemStats(&m2)
				if err != nil || !bytes.Equal(pt, dummy) || sha256.Sum256(pt) != origHash {
					allOK = false
				}
				totalDecNs += decDur.Nanoseconds()
				totalAllocDec += m2.TotalAlloc - m1.TotalAlloc
			}

			avgEncMs := float64(totalEncNs) / float64(iterations) / 1e6
			avgDecMs := float64(totalDecNs) / float64(iterations) / 1e6
			mb := float64(sz) / (1024.0 * 1024.0)
			encMBs := mb / (avgEncMs / 1000.0)
			decMBs := mb / (avgDecMs / 1000.0)

			_ = w.Write([]string{
				runtime.Version(), runtime.GOOS, runtime.GOARCH, strconv.Itoa(runtime.NumCPU()),
				r.name, strconv.Itoa(sz), strconv.Itoa(lastCtLen), strconv.Itoa(iterations),
				fmt.Sprintf("%.4f", avgEncMs), fmt.Sprintf("%.4f", avgDecMs),
				fmt.Sprintf("%.2f", encMBs), fmt.Sprintf("%.2f", decMBs),
				strconv.FormatUint(totalAllocEnc/iterations, 10),
				strconv.FormatUint(totalAllocDec/iterations, 10),
				strconv.FormatBool(allOK),
			})
		}
	}
	fmt.Println("Eksperimen selesai. Hasil mentah tersimpan di results_raw.csv")
}

var (
	dummyAESKey = bytes.Repeat([]byte{0x11}, 32)
	dummyDESKey = bytes.Repeat([]byte{0x22}, 8)
	dummyRC4Key = bytes.Repeat([]byte{0x33}, 16)
	dummyMACKey = bytes.Repeat([]byte{0x44}, 32)
)

func encryptAESGCM(pt []byte) ([]byte, error) {
	block, err := aes.NewCipher(dummyAESKey)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	return gcm.Seal(nonce, nonce, pt, nil), nil
}

func decryptAESGCM(blob []byte) ([]byte, error) {
	block, err := aes.NewCipher(dummyAESKey)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(blob) < gcm.NonceSize()+gcm.Overhead() {
		return nil, errors.New("ciphertext terlalu pendek")
	}
	nonce := blob[:gcm.NonceSize()]
	return gcm.Open(nil, nonce, blob[gcm.NonceSize():], nil)
}

func encryptDESCBCHMAC(pt []byte) ([]byte, error) {
	block, err := des.NewCipher(dummyDESKey)
	if err != nil {
		return nil, err
	}
	padded := pkcs7Pad(pt, des.BlockSize)
	iv := make([]byte, des.BlockSize)
	if _, err := io.ReadFull(rand.Reader, iv); err != nil {
		return nil, err
	}
	ct := make([]byte, len(padded))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(ct, padded)

	payload := append(iv, ct...)
	mac := computeHMAC(dummyMACKey, payload)
	return append(payload, mac...), nil
}

func decryptDESCBCHMAC(blob []byte) ([]byte, error) {
	if len(blob) < des.BlockSize+des.BlockSize+sha256.Size {
		return nil, errors.New("ciphertext DES terlalu pendek")
	}
	payloadEnd := len(blob) - sha256.Size
	payload := blob[:payloadEnd]
	tag := blob[payloadEnd:]

	if !hmac.Equal(computeHMAC(dummyMACKey, payload), tag) {
		return nil, errors.New("verifikasi HMAC DES gagal")
	}

	iv := payload[:des.BlockSize]
	ct := payload[des.BlockSize:]
	if len(ct)%des.BlockSize != 0 {
		return nil, errors.New("panjang blok DES tidak valid")
	}
	block, err := des.NewCipher(dummyDESKey)
	if err != nil {
		return nil, err
	}
	ptPadded := make([]byte, len(ct))
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(ptPadded, ct)
	return pkcs7Unpad(ptPadded, des.BlockSize)
}

func encryptRC4HMAC(pt []byte) ([]byte, error) {
	nonce := make([]byte, 16)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	sessionKey := deriveRC4Key(dummyRC4Key, nonce)
	c, err := rc4.NewCipher(sessionKey)
	if err != nil {
		return nil, err
	}
	ct := make([]byte, len(pt))
	c.XORKeyStream(ct, pt)

	payload := append(nonce, ct...)
	mac := computeHMAC(dummyMACKey, payload)
	return append(payload, mac...), nil
}

func decryptRC4HMAC(blob []byte) ([]byte, error) {
	if len(blob) < 16+sha256.Size {
		return nil, errors.New("ciphertext RC4 terlalu pendek")
	}
	payloadEnd := len(blob) - sha256.Size
	payload := blob[:payloadEnd]
	tag := blob[payloadEnd:]

	if !hmac.Equal(computeHMAC(dummyMACKey, payload), tag) {
		return nil, errors.New("verifikasi HMAC RC4 gagal")
	}

	nonce := payload[:16]
	ct := payload[16:]
	sessionKey := deriveRC4Key(dummyRC4Key, nonce)
	c, err := rc4.NewCipher(sessionKey)
	if err != nil {
		return nil, err
	}
	pt := make([]byte, len(ct))
	c.XORKeyStream(pt, ct)
	return pt, nil
}

func deriveRC4Key(master, nonce []byte) []byte {
	h := sha256.New()
	h.Write(master)
	h.Write(nonce)
	return h.Sum(nil)[:16]
}

func computeHMAC(key, data []byte) []byte {
	m := hmac.New(sha256.New, key)
	m.Write(data)
	return m.Sum(nil)
}

func pkcs7Pad(data []byte, blockSize int) []byte {
	pad := blockSize - (len(data) % blockSize)
	return append(append([]byte(nil), data...), bytes.Repeat([]byte{byte(pad)}, pad)...)
}

func pkcs7Unpad(data []byte, blockSize int) ([]byte, error) {
	if len(data) == 0 || len(data)%blockSize != 0 {
		return nil, errors.New("padding tidak valid")
	}
	pad := int(data[len(data)-1])
	if pad == 0 || pad > blockSize {
		return nil, errors.New("nilai padding tidak valid")
	}
	for i := len(data) - pad; i < len(data); i++ {
		if data[i] != byte(pad) {
			return nil, errors.New("byte padding rusak")
		}
	}
	return data[:len(data)-pad], nil
}
