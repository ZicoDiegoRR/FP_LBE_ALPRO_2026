import { useState, useEffect } from 'react';
import { apiRequest } from '../services/api';

const API_BASE = import.meta.env.VITE_API_BASE_URL || '/api/v1';

export default function SigningPage() {
  const [keyStatus, setKeyStatus] = useState(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [success, setSuccess] = useState('');

  // Inisialisasi Kunci
  const [initPassphrase, setInitPassphrase] = useState('');
  const [initSubmitting, setInitSubmitting] = useState(false);

  // Penandatanganan
  const [signFile, setSignFile] = useState(null);
  const [signPassphrase, setSignPassphrase] = useState('');
  const [signing, setSigning] = useState(false);
  const [signResult, setSignResult] = useState(null);

  // Verifikasi
  const [verifyFile, setVerifyFile] = useState(null);
  const [verifying, setVerifying] = useState(false);
  const [verifyResult, setVerifyResult] = useState(null);

  useEffect(() => {
    loadStatus();
  }, []);

  const loadStatus = async () => {
    setLoading(true);
    try {
      const data = await apiRequest('/signing/status');
      setKeyStatus(data);
    } catch (err) {
      setError(err.message || 'Gagal memuat status kunci');
    } finally {
      setLoading(false);
    }
  };

  const handleInitKey = async (e) => {
    e.preventDefault();
    if (initPassphrase.length < 8) {
      alert('Passphrase minimal 8 karakter');
      return;
    }
    setInitSubmitting(true);
    setError('');
    setSuccess('');
    try {
      const res = await apiRequest('/signing/keys/init', {
        method: 'POST',
        body: JSON.stringify({ passphrase: initPassphrase }),
      });
      setSuccess(res.message || 'Pasangan kunci tanda tangan ECDSA berhasil dibuat!');
      setInitPassphrase('');
      await loadStatus();
    } catch (err) {
      setError(err.message);
    } finally {
      setInitSubmitting(false);
    }
  };

  const handleSignPDF = async (e) => {
    e.preventDefault();
    if (!signFile) {
      alert('Pilih berkas PDF terlebih dahulu');
      return;
    }
    setSigning(true);
    setError('');
    setSuccess('');
    setSignResult(null);

    try {
      const fd = new FormData();
      fd.append('pdf_file', signFile);
      fd.append('passphrase', signPassphrase);

      const res = await fetch(`${API_BASE}/signing/sign`, {
        method: 'POST',
        credentials: 'include',
        body: fd,
      });

      if (!res.ok) {
        const payload = await res.json().catch(() => null);
        throw new Error(payload?.error?.message || 'Gagal menandatangani PDF');
      }

      const docSha256 = res.headers.get('X-Doc-SHA256');
      const sigHex = res.headers.get('X-Signature-Hex');
      const blob = await res.blob();
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = `signed_${signFile.name}`;
      a.click();
      URL.revokeObjectURL(url);

      setSignResult({
        filename: `signed_${signFile.name}`,
        docSha256,
        sigHex,
      });
      setSuccess('PDF berhasil ditandatangani secara kriptografis dan berkas telah diunduh otomatis!');
      setSignPassphrase('');
      setSignFile(null);
      await loadStatus();
    } catch (err) {
      setError(err.message);
    } finally {
      setSigning(false);
    }
  };

  const handleVerifyPDF = async (e) => {
    e.preventDefault();
    if (!verifyFile) {
      alert('Pilih berkas PDF yang ingin diverifikasi');
      return;
    }
    setVerifying(true);
    setError('');
    setVerifyResult(null);

    try {
      const fd = new FormData();
      fd.append('pdf_file', verifyFile);

      const data = await apiRequest('/signing/verify', {
        method: 'POST',
        body: fd,
      });
      setVerifyResult(data);
    } catch (err) {
      setError(err.message);
    } finally {
      setVerifying(false);
    }
  };

  if (loading) {
    return <p style={{ textAlign: 'center', marginTop: '2rem' }}>Memuat status penandatanganan...</p>;
  }

  return (
    <div style={{ maxWidth: 900, margin: '0 auto 3rem', fontFamily: 'sans-serif', padding: '0 1rem' }}>
      <h2>Tanda Tangan Digital Dokumen PDF (Tugas 3: ECDSA-P256-SHA256)</h2>
      <p style={{ color: '#555', fontSize: '0.9rem' }}>
        Fitur penandatanganan digital independen yang menerapkan hashing SHA-256 dan penandatanganan asimetris ECDSA NIST P-256.
        Tanda tangan disematkan langsung di dalam PDF dan dapat mendeteksi jika isi dokumen mengalami perubahan setelah ditandatangani.
      </p>

      {error && <p style={{ color: 'red' }}>{error}</p>}
      {success && <p style={{ color: 'green', fontWeight: 'bold' }}>{success}</p>}

      {/* Bagian 1: Pasangan Kunci Penandatanganan */}
      <div style={{ padding: '1.25rem', border: '1px solid #cbd5e1', borderRadius: 8, marginBottom: '1.5rem', backgroundColor: '#f8fafc' }}>
        <h3 style={{ margin: '0 0 0.5rem 0' }}>
          1. Kunci Penandatanganan ECDSA ({keyStatus?.has_key ? '🟢 Aktif' : '🔴 Belum Dibuat'})
        </h3>
        <p style={{ margin: '0 0 0.75rem 0', color: '#64748b', fontSize: '0.85rem' }}>
          Kunci privat Anda dilindungi dengan enkripsi AES-256-GCM berbasis Argon2id di server. Hanya pengguna yang mengetahui passphrase yang dapat menggunakannya untuk menandatangani dokumen.
        </p>

        <form onSubmit={handleInitKey} style={{ display: 'flex', gap: '0.5rem', alignItems: 'center' }}>
          <input
            type="password"
            placeholder="Masukkan passphrase kunci tanda tangan (min. 8 karakter)"
            value={initPassphrase}
            onChange={(e) => setInitPassphrase(e.target.value)}
            required
            style={{ flex: 1, padding: '0.5rem' }}
          />
          <button
            type="submit"
            disabled={initSubmitting}
            style={{ padding: '0.5rem 1.25rem', backgroundColor: '#2563eb', color: '#fff', border: 'none', borderRadius: 4, cursor: 'pointer' }}
          >
            {initSubmitting ? 'Memproses...' : keyStatus?.has_key ? 'Buat Ulang Kunci' : 'Bangkitkan Kunci ECDSA'}
          </button>
        </form>

        {keyStatus?.has_key && (
          <div style={{ marginTop: '0.75rem' }}>
            <details>
              <summary style={{ cursor: 'pointer', fontSize: '0.85rem', color: '#2563eb' }}>
                Lihat Kunci Publik (Public Key PEM)
              </summary>
              <textarea
                readOnly
                rows={4}
                value={keyStatus.public_key_pem}
                style={{ width: '100%', marginTop: '0.5rem', fontFamily: 'monospace', fontSize: '0.75rem', padding: '0.5rem', boxSizing: 'border-box' }}
              />
            </details>
          </div>
        )}
      </div>

      <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '1.5rem', marginBottom: '2rem' }}>
        {/* Bagian 2: Tandatangani PDF */}
        <div style={{ padding: '1.25rem', border: '1px solid #cbd5e1', borderRadius: 8, backgroundColor: '#fff' }}>
          <h3 style={{ margin: '0 0 0.75rem 0' }}>2. Tandatangani PDF</h3>
          <form onSubmit={handleSignPDF}>
            <div style={{ marginBottom: '1rem' }}>
              <label style={{ display: 'block', fontSize: '0.85rem', fontWeight: 'bold' }}>Pilih Berkas PDF *</label>
              <input
                type="file"
                accept=".pdf"
                required
                onChange={(e) => setSignFile(e.target.files?.[0] || null)}
              />
            </div>
            <div style={{ marginBottom: '1rem' }}>
              <label style={{ display: 'block', fontSize: '0.85rem', fontWeight: 'bold' }}>Passphrase Kunci Anda *</label>
              <input
                type="password"
                required
                placeholder="Passphrase kunci penandatanganan"
                value={signPassphrase}
                onChange={(e) => setSignPassphrase(e.target.value)}
                style={{ width: '100%', padding: '0.4rem', boxSizing: 'border-box' }}
              />
            </div>
            <button
              type="submit"
              disabled={signing || !keyStatus?.has_key}
              style={{ width: '100%', padding: '0.6rem', backgroundColor: '#16a34a', color: '#fff', border: 'none', borderRadius: 4, cursor: 'pointer', fontWeight: 'bold' }}
            >
              {signing ? 'Menghitung Hash & Menandatangani...' : '✍️ Tandatangani & Unduh PDF'}
            </button>
          </form>

          {signResult && (
            <div style={{ marginTop: '1rem', padding: '0.75rem', backgroundColor: '#f0fdf4', border: '1px solid #bbf7d0', borderRadius: 6, fontSize: '0.8rem' }}>
              <strong style={{ color: '#166534' }}>Tanda Tangan Berhasil Disematkan:</strong>
              <div>Doc Hash: <code style={{ wordBreak: 'break-all' }}>{signResult.docSha256}</code></div>
              <div>Sig Hex: <code style={{ wordBreak: 'break-all' }}>{signResult.sigHex?.slice(0, 32)}...</code></div>
            </div>
          )}
        </div>

        {/* Bagian 3: Verifikasi PDF */}
        <div style={{ padding: '1.25rem', border: '1px solid #cbd5e1', borderRadius: 8, backgroundColor: '#fff' }}>
          <h3 style={{ margin: '0 0 0.75rem 0' }}>3. Verifikasi Tanda Tangan PDF</h3>
          <p style={{ margin: '0 0 0.75rem 0', fontSize: '0.8rem', color: '#64748b' }}>
            Unggah berkas PDF untuk menguji keabsahan tanda tangan digital dan mendeteksi apakah berkas telah dimodifikasi (tampered).
          </p>
          <form onSubmit={handleVerifyPDF}>
            <div style={{ marginBottom: '1rem' }}>
              <label style={{ display: 'block', fontSize: '0.85rem', fontWeight: 'bold' }}>Pilih Berkas PDF yang Diuji *</label>
              <input
                type="file"
                accept=".pdf"
                required
                onChange={(e) => setVerifyFile(e.target.files?.[0] || null)}
              />
            </div>
            <button
              type="submit"
              disabled={verifying}
              style={{ width: '100%', padding: '0.6rem', backgroundColor: '#2563eb', color: '#fff', border: 'none', borderRadius: 4, cursor: 'pointer', fontWeight: 'bold' }}
            >
              {verifying ? 'Memverifikasi...' : '🔍 Periksa & Verifikasi PDF'}
            </button>
          </form>

          {verifyResult && (
            <div
              style={{
                marginTop: '1rem',
                padding: '1rem',
                borderRadius: 6,
                border: `1px solid ${
                  verifyResult.is_valid
                    ? '#86efac'
                    : verifyResult.is_modified
                    ? '#fca5a5'
                    : '#cbd5e1'
                }`,
                backgroundColor:
                  verifyResult.is_valid
                    ? '#f0fdf4'
                    : verifyResult.is_modified
                    ? '#fef2f2'
                    : '#f8fafc',
              }}
            >
              <div style={{ display: 'flex', alignItems: 'center', gap: '0.5rem', marginBottom: '0.5rem' }}>
                <span style={{ fontSize: '1.25rem' }}>
                  {verifyResult.is_valid ? '✅' : verifyResult.is_modified ? '🚨' : 'ℹ️'}
                </span>
                <strong
                  style={{
                    color: verifyResult.is_valid
                      ? '#166534'
                      : verifyResult.is_modified
                      ? '#991b1b'
                      : '#334155',
                  }}
                >
                  {verifyResult.is_valid
                    ? 'TANDA TANGAN SAH & VALID'
                    : verifyResult.is_modified
                    ? 'DOKUMEN TELAH DIMODIFIKASI (TAMPERED)'
                    : 'TIDAK TERVERIFIKASI'}
                </strong>
              </div>

              <p style={{ margin: '0 0 0.5rem 0', fontSize: '0.85rem' }}>
                {verifyResult.status_message}
              </p>

              {verifyResult.has_signature && (
                <div style={{ fontSize: '0.8rem', color: '#475569', borderTop: '1px solid #e2e8f0', paddingTop: '0.5rem' }}>
                  <div>Penandatangan: <strong>{verifyResult.signer_email}</strong></div>
                  <div>Algoritma: <strong>{verifyResult.algorithm}</strong></div>
                  <div>Waktu Tanda Tangan: {verifyResult.signed_at}</div>
                  <div style={{ wordBreak: 'break-all' }}>Hash Dokumen: <code>{verifyResult.doc_sha256}</code></div>
                </div>
              )}
            </div>
          )}
        </div>
      </div>

      {/* Bagian 4: Riwayat Penandatanganan Saya */}
      {keyStatus?.history?.length > 0 && (
        <div>
          <h3>Riwayat Berkas yang Pernah Anda Tandatangani</h3>
          <table style={{ width: '100%', borderCollapse: 'collapse', textAlign: 'left', fontSize: '0.85rem' }}>
            <thead>
              <tr style={{ borderBottom: '2px solid #cbd5e1', backgroundColor: '#f1f5f9' }}>
                <th style={{ padding: '0.5rem' }}>ID</th>
                <th style={{ padding: '0.5rem' }}>Nama Berkas</th>
                <th style={{ padding: '0.5rem' }}>Hash SHA-256</th>
                <th style={{ padding: '0.5rem' }}>Tanggal</th>
              </tr>
            </thead>
            <tbody>
              {keyStatus.history.map((h) => (
                <tr key={h.id} style={{ borderBottom: '1px solid #e2e8f0' }}>
                  <td style={{ padding: '0.5rem' }}>#{h.id}</td>
                  <td style={{ padding: '0.5rem', fontWeight: 'bold' }}>{h.original_name}</td>
                  <td style={{ padding: '0.5rem' }}><code>{h.doc_sha256.slice(0, 16)}...</code></td>
                  <td style={{ padding: '0.5rem' }}>{h.signed_at}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}
