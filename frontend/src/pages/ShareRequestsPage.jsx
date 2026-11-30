import { useEffect, useState } from 'react';
import { apiRequest } from '../services/api';

const API_BASE = import.meta.env.VITE_API_BASE_URL || '/api/v1';

export default function ShareRequestsPage() {
  const [hasKeypair, setHasKeypair] = useState(false);
  const [passphrase, setPassphrase] = useState('');
  const [reqDocId, setReqDocId] = useState('');
  const [reqNote, setReqNote] = useState('');
  const [incoming, setIncoming] = useState([]);
  const [outgoing, setOutgoing] = useState([]);
  const [error, setError] = useState('');
  const [success, setSuccess] = useState('');
  const [lastApprovedPackage, setLastApprovedPackage] = useState('');
  const [viewPackageText, setViewPackageText] = useState('');

  const loadAll = async () => {
    try {
      const [keyRes, inData, outData] = await Promise.all([
        apiRequest('/vault/keys/status'),
        apiRequest('/vault/share-requests/incoming'),
        apiRequest('/vault/share-requests/outgoing'),
      ]);
      setHasKeypair(Boolean(keyRes?.has_keypair));
      setIncoming(inData || []);
      setOutgoing(outData || []);
    } catch (err) {
      setError(err.message);
    }
  };

  useEffect(() => {
    loadAll();
  }, []);

  const handleInitKeypair = async (e) => {
    e.preventDefault();
    if (!passphrase || passphrase.length < 8) {
      setError('Passphrase minimal 8 karakter');
      return;
    }
    setError('');
    setSuccess('');
    try {
      await apiRequest('/vault/keys/init', {
        method: 'POST',
        body: JSON.stringify({ passphrase }),
      });
      setHasKeypair(true);
      setSuccess('Pasangan kunci X25519 berhasil dibuat & disimpan secara aman (private key terenkripsi Argon2id).');
    } catch (err) {
      setError(err.message);
    }
  };

  const handleRequestShare = async (e) => {
    e.preventDefault();
    setError('');
    setSuccess('');
    try {
      await apiRequest(`/vault/documents/${reqDocId}/share-requests`, {
        method: 'POST',
        body: JSON.stringify({ note: reqNote }),
      });
      setReqDocId('');
      setReqNote('');
      setSuccess('Permintaan berbagi dokumen berhasil dikirim dan menunggu persetujuan pemilik.');
      await loadAll();
    } catch (err) {
      setError(err.message);
    }
  };

  const handleApprove = async (reqId) => {
    if (!passphrase) {
      alert('Masukkan passphrase kunci X25519 Anda di bagian (1) terlebih dahulu untuk membuka DEK dan membungkusnya bagi pemohon.');
      return;
    }
    setError('');
    setSuccess('');
    setLastApprovedPackage('');
    try {
      const res = await apiRequest(`/vault/share-requests/${reqId}/approve`, {
        method: 'POST',
        body: JSON.stringify({ passphrase }),
      });
      setSuccess('Permintaan berbagi berhasil disetujui! Kunci simetris khusus telah dienkripsi menggunakan kunci publik pemohon.');
      if (res.share_package_text) {
        setLastApprovedPackage(res.share_package_text);
      }
      await loadAll();
    } catch (err) {
      setError(err.message);
    }
  };

  const handleReject = async (reqId) => {
    setError('');
    try {
      await apiRequest(`/vault/share-requests/${reqId}/reject`, { method: 'POST' });
      await loadAll();
    } catch (err) {
      setError(err.message);
    }
  };

  const handleRevoke = async (reqId) => {
    if (!window.confirm('Yakin ingin mencabut izin akses dokumen ini? Pemohon tidak akan dapat mengunduhnya lagi melalui aplikasi.')) return;
    setError('');
    try {
      await apiRequest(`/vault/share-requests/${reqId}/revoke`, { method: 'POST' });
      setSuccess('Izin akses berhasil dicabut.');
      await loadAll();
    } catch (err) {
      setError(err.message);
    }
  };

  const handleDownloadShared = async (reqId, filename) => {
    if (!passphrase) {
      alert('Masukkan passphrase kunci X25519 Anda di bagian (1) untuk mendekripsi kunci simetris yang dibagikan.');
      return;
    }
    setError('');
    try {
      const res = await fetch(`${API_BASE}/vault/share-requests/${reqId}/download`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        credentials: 'include',
        body: JSON.stringify({ passphrase }),
      });
      if (!res.ok) {
        const errPayload = await res.json().catch(() => null);
        throw new Error(errPayload?.error?.message || 'Gagal mendekripsi atau mengunduh dokumen berbagi');
      }
      const blob = await res.blob();
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = filename || 'dokumen-berbagi';
      a.click();
      URL.revokeObjectURL(url);
    } catch (err) {
      setError(err.message);
    }
  };

  return (
    <div style={{ maxWidth: 900, margin: '0 auto 3rem', fontFamily: 'sans-serif', padding: '0 1rem' }}>
      <h2>Berbagi Dokumen Privat (Tugas 2: X25519 + Envelope Encryption)</h2>
      <p style={{ color: '#555', fontSize: '0.9rem' }}>
        Mekanisme pembagian dokumen privat antar pengguna: Kunci data (DEK) dibungkus menggunakan enkripsi asimetris
        (kunci publik X25519 penerima) dan dikirimkan melalui paket kunci terenkripsi yang dapat disalin secara manual (WhatsApp / Email).
      </p>

      {/* Bagian 1: Kunci Asimetris */}
      <div style={{ padding: '1.25rem', border: '1px solid #cbd5e1', borderRadius: 8, marginBottom: '1.5rem', backgroundColor: '#f8fafc' }}>
        <h3 style={{ margin: '0 0 0.5rem 0' }}>
          1. Kunci Asimetris X25519 ({hasKeypair ? '🟢 Aktif' : '🔴 Belum Diinisialisasi'})
        </h3>
        <p style={{ margin: '0 0 0.75rem 0', color: '#64748b', fontSize: '0.85rem' }}>
          Passphrase digunakan untuk mendekripsi kunci privat Anda (yang tersimpan aman dengan Argon2id + AES-256-GCM di server)
          saat menyetujui pembagian atau saat mendekripsi dokumen yang dibagikan ke Anda.
        </p>
        <form onSubmit={handleInitKeypair} style={{ display: 'flex', gap: '0.5rem', alignItems: 'center' }}>
          <input
            type="password"
            placeholder="Masukkan passphrase kunci Anda (min. 8 karakter)"
            value={passphrase}
            onChange={(e) => setPassphrase(e.target.value)}
            required
            style={{ flex: 1, padding: '0.5rem' }}
          />
          <button
            type="submit"
            style={{ padding: '0.5rem 1rem', backgroundColor: '#2563eb', color: '#fff', border: 'none', borderRadius: 4, cursor: 'pointer' }}
          >
            {hasKeypair ? 'Ganti / Re-inisialisasi Kunci' : 'Inisialisasi Pasangan Kunci'}
          </button>
        </form>
      </div>

      {/* Modal / Card Paket Kunci Baru yang Disetujui */}
      {lastApprovedPackage && (
        <div style={{ padding: '1.25rem', backgroundColor: '#f0fdf4', border: '2px solid #86efac', borderRadius: 8, marginBottom: '1.5rem' }}>
          <h4 style={{ margin: '0 0 0.5rem 0', color: '#166534' }}>
            📦 Paket Kunci Berbagi (Share Package) Terenkripsi Asimetris
          </h4>
          <p style={{ margin: '0 0 0.75rem 0', fontSize: '0.85rem', color: '#14532d' }}>
            Sesuai persyaratan Tugas 2, kirimkan teks paket kunci terenkripsi ini kepada pemohon melalui saluran di luar aplikasi (misalnya <strong>WhatsApp</strong> atau <strong>Email</strong>).
            Kunci simetris telah dilindungi secara asimetris dengan kunci publik pemohon sehingga aman saat dikirim melalui media komunikasi apapun.
          </p>
          <textarea
            readOnly
            rows={4}
            value={lastApprovedPackage}
            style={{ width: '100%', padding: '0.5rem', fontFamily: 'monospace', fontSize: '0.8rem', boxSizing: 'border-box' }}
          />
          <div style={{ display: 'flex', gap: '0.5rem', marginTop: '0.5rem' }}>
            <button
              type="button"
              onClick={() => {
                navigator.clipboard.writeText(lastApprovedPackage);
                alert('Teks paket kunci berhasil disalin ke clipboard!');
              }}
              style={{ padding: '0.4rem 1rem', backgroundColor: '#16a34a', color: '#fff', border: 'none', borderRadius: 4, cursor: 'pointer' }}
            >
              📋 Salin Paket Kunci
            </button>
            <button
              type="button"
              onClick={() => setLastApprovedPackage('')}
              style={{ padding: '0.4rem 1rem', backgroundColor: '#9ca3af', color: '#fff', border: 'none', borderRadius: 4, cursor: 'pointer' }}
            >
              Tutup
            </button>
          </div>
        </div>
      )}

      {/* Bagian 2: Ajukan Permintaan */}
      <div style={{ padding: '1.25rem', border: '1px solid #cbd5e1', borderRadius: 8, marginBottom: '1.5rem', backgroundColor: '#fff' }}>
        <h3 style={{ margin: '0 0 0.5rem 0' }}>2. Ajukan Permintaan Akses Dokumen Pengguna Lain</h3>
        <form onSubmit={handleRequestShare} style={{ display: 'flex', gap: '0.5rem' }}>
          <input
            type="number"
            min={1}
            placeholder="ID Dokumen (mis. 1)"
            value={reqDocId}
            onChange={(e) => setReqDocId(e.target.value)}
            required
            style={{ width: 160, padding: '0.5rem' }}
          />
          <input
            type="text"
            placeholder="Alasan permohonan akses (mis. Verifikasi data peminjaman)"
            value={reqNote}
            onChange={(e) => setReqNote(e.target.value)}
            style={{ flex: 1, padding: '0.5rem' }}
          />
          <button
            type="submit"
            disabled={!hasKeypair}
            style={{ padding: '0.5rem 1.25rem', backgroundColor: '#2563eb', color: '#fff', border: 'none', borderRadius: 4, cursor: 'pointer' }}
          >
            Kirim Permintaan
          </button>
        </form>
      </div>

      {error && <p style={{ color: 'red' }}>{error}</p>}
      {success && <p style={{ color: 'green', fontWeight: 'bold' }}>{success}</p>}

      {/* Bagian 3: Permintaan Masuk (Milik Saya) */}
      <div style={{ marginBottom: '2rem' }}>
        <h3>3. Permintaan Masuk untuk Dokumen Saya ({incoming.length})</h3>
        {incoming.length === 0 ? (
          <p style={{ color: '#64748b' }}>Belum ada permintaan akses masuk.</p>
        ) : (
          <div style={{ display: 'flex', flexDirection: 'column', gap: '0.75rem' }}>
            {incoming.map((r) => (
              <div key={r.id} style={{ border: '1px solid #cbd5e1', borderRadius: 6, padding: '0.75rem 1rem', backgroundColor: '#fff' }}>
                <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                  <div>
                    <strong>{r.document_title}</strong> (Doc #{r.document_id}) diminta oleh <strong>{r.requester_email}</strong>
                    <div style={{ fontSize: '0.8rem', color: '#64748b' }}>Catatan: {r.note || '-'} | Diajukan: {r.created_at}</div>
                  </div>
                  <span
                    style={{
                      padding: '0.2rem 0.5rem',
                      borderRadius: 4,
                      fontSize: '0.75rem',
                      fontWeight: 'bold',
                      backgroundColor: r.status === 'approved' ? '#dcfce7' : r.status === 'pending' ? '#fef3c7' : '#fee2e2',
                      color: r.status === 'approved' ? '#166534' : r.status === 'pending' ? '#92400e' : '#991b1b',
                    }}
                  >
                    {r.status.toUpperCase()}
                  </span>
                </div>

                <div style={{ display: 'flex', gap: '0.5rem', marginTop: '0.5rem' }}>
                  {r.status === 'pending' && (
                    <>
                      <button
                        type="button"
                        onClick={() => handleApprove(r.id)}
                        style={{ padding: '0.3rem 0.8rem', backgroundColor: '#16a34a', color: '#fff', border: 'none', borderRadius: 4, cursor: 'pointer', fontSize: '0.85rem' }}
                      >
                        Setujui & Bungkus Kunci
                      </button>
                      <button
                        type="button"
                        onClick={() => handleReject(r.id)}
                        style={{ padding: '0.3rem 0.8rem', backgroundColor: '#dc2626', color: '#fff', border: 'none', borderRadius: 4, cursor: 'pointer', fontSize: '0.85rem' }}
                      >
                        Tolak
                      </button>
                    </>
                  )}
                  {r.status === 'approved' && (
                    <>
                      {r.share_package_text && (
                        <button
                          type="button"
                          onClick={() => setViewPackageText(r.share_package_text)}
                          style={{ padding: '0.3rem 0.8rem', backgroundColor: '#2563eb', color: '#fff', border: 'none', borderRadius: 4, cursor: 'pointer', fontSize: '0.85rem' }}
                        >
                          Lihat Paket Kunci
                        </button>
                      )}
                      <button
                        type="button"
                        onClick={() => handleRevoke(r.id)}
                        style={{ padding: '0.3rem 0.8rem', backgroundColor: '#fee2e2', color: '#dc2626', border: '1px solid #fca5a5', borderRadius: 4, cursor: 'pointer', fontSize: '0.85rem' }}
                      >
                        Cabut Izin Akses
                      </button>
                    </>
                  )}
                </div>
              </div>
            ))}
          </div>
        )}
      </div>

      {/* Bagian 4: Dokumen Dibagikan ke Saya */}
      <div>
        <h3>4. Permintaan Keluar / Dokumen yang Dibagikan ke Saya ({outgoing.length})</h3>
        {outgoing.length === 0 ? (
          <p style={{ color: '#64748b' }}>Belum ada permintaan dokumen keluar.</p>
        ) : (
          <div style={{ display: 'flex', flexDirection: 'column', gap: '0.75rem' }}>
            {outgoing.map((r) => (
              <div key={r.id} style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', border: '1px solid #cbd5e1', borderRadius: 6, padding: '0.75rem 1rem', backgroundColor: '#fff' }}>
                <div>
                  <strong>{r.document_title}</strong> (Doc #{r.document_id}) milik <strong>{r.owner_email}</strong>
                  <div style={{ fontSize: '0.8rem', color: '#64748b' }}>Status: {r.status} | Diajukan: {r.created_at}</div>
                </div>

                <div>
                  {r.status === 'approved' && (
                    <button
                      type="button"
                      onClick={() => handleDownloadShared(r.id, r.document_title)}
                      style={{ padding: '0.4rem 1rem', backgroundColor: '#16a34a', color: '#fff', border: 'none', borderRadius: 4, cursor: 'pointer', fontWeight: 'bold' }}
                    >
                      Buka & Dekripsi Dokumen
                    </button>
                  )}
                  {r.status === 'pending' && <span style={{ color: '#92400e', fontSize: '0.85rem' }}>Menunggu Persetujuan Pemilik</span>}
                  {r.status === 'revoked' && <span style={{ color: '#dc2626', fontSize: '0.85rem' }}>Izin Akses Dicabut</span>}
                  {r.status === 'rejected' && <span style={{ color: '#64748b', fontSize: '0.85rem' }}>Ditolak</span>}
                </div>
              </div>
            ))}
          </div>
        )}
      </div>

      {/* Modal View Package */}
      {viewPackageText && (
        <div style={{ position: 'fixed', inset: 0, backgroundColor: 'rgba(0,0,0,0.5)', display: 'flex', justifyContent: 'center', alignItems: 'center', zIndex: 100 }}>
          <div style={{ backgroundColor: '#fff', padding: '1.5rem', borderRadius: 8, maxWidth: 600, width: '90%' }}>
            <h4 style={{ marginTop: 0 }}>Paket Kunci Berbagi</h4>
            <p style={{ fontSize: '0.85rem', color: '#666' }}>
              Salin teks ini dan kirimkan secara manual kepada pemohon melalui WhatsApp atau Email:
            </p>
            <textarea
              readOnly
              rows={5}
              value={viewPackageText}
              style={{ width: '100%', padding: '0.5rem', fontFamily: 'monospace', fontSize: '0.8rem', boxSizing: 'border-box' }}
            />
            <div style={{ display: 'flex', gap: '0.5rem', marginTop: '1rem' }}>
              <button
                type="button"
                onClick={() => {
                  navigator.clipboard.writeText(viewPackageText);
                  alert('Paket kunci disalin ke clipboard!');
                }}
                style={{ padding: '0.4rem 1rem', backgroundColor: '#16a34a', color: '#fff', border: 'none', borderRadius: 4, cursor: 'pointer' }}
              >
                Salin ke Clipboard
              </button>
              <button
                type="button"
                onClick={() => setViewPackageText('')}
                style={{ padding: '0.4rem 1rem', backgroundColor: '#9ca3af', color: '#fff', border: 'none', borderRadius: 4, cursor: 'pointer' }}
              >
                Tutup
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
