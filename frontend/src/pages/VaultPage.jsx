import { useEffect, useState } from 'react';
import { apiRequest } from '../services/api';

const API_BASE = import.meta.env.VITE_API_BASE_URL || '/api/v1';

const CATEGORY_LABELS = {
  identity: 'Dokumen Identitas (KTP/KTM)',
  personal: 'Dokumen Pribadi',
  statement_letter: 'Surat Pernyataan',
  administrative: 'Dokumen Administrasi',
  image: 'Gambar',
  video: 'Video',
};

export default function VaultPage() {
  const [docs, setDocs] = useState([]);
  const [title, setTitle] = useState('');
  const [category, setCategory] = useState('identity');
  const [cipherMode, setCipherMode] = useState('AES-256-GCM');
  const [description, setDescription] = useState('');
  const [file, setFile] = useState(null);
  const [auditDocId, setAuditDocId] = useState(null);
  const [auditLogs, setAuditLogs] = useState([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [success, setSuccess] = useState('');

  const loadDocs = async () => {
    try {
      const data = await apiRequest('/vault/documents');
      setDocs(data || []);
    } catch (err) {
      setError(err.message);
    }
  };

  useEffect(() => {
    loadDocs();
  }, []);

  const handleUpload = async (e) => {
    e.preventDefault();
    if (!file) return;
    setError('');
    setSuccess('');
    setLoading(true);
    try {
      const fd = new FormData();
      fd.append('title', title);
      fd.append('category', category);
      fd.append('cipher_mode', cipherMode);
      fd.append('description', description);
      fd.append('file', file);
      await apiRequest('/vault/documents', { method: 'POST', body: fd });
      setTitle('');
      setDescription('');
      setFile(null);
      setSuccess(`Dokumen berhasil dienkripsi dengan ${cipherMode} dan disimpan ke brankas privat.`);
      await loadDocs();
    } catch (err) {
      setError(err.message);
    } finally {
      setLoading(false);
    }
  };

  const handleDelete = async (id) => {
    if (!window.confirm('Hapus dokumen ini dari brankas?')) return;
    setError('');
    try {
      await apiRequest(`/vault/documents/${id}`, { method: 'DELETE' });
      if (auditDocId === id) {
        setAuditDocId(null);
        setAuditLogs([]);
      }
      await loadDocs();
    } catch (err) {
      setError(err.message);
    }
  };

  const handleViewAudit = async (id) => {
    setError('');
    try {
      const logs = await apiRequest(`/vault/documents/${id}/audit`);
      setAuditDocId(id);
      setAuditLogs(logs || []);
    } catch (err) {
      setError(err.message);
    }
  };

  return (
    <div style={{ maxWidth: 920, margin: '0 auto 3rem', fontFamily: 'sans-serif', padding: '0 1rem' }}>
      <h2>Brankas Dokumen Privat</h2>
      <p style={{ color: '#555' }}>
        Aplikasi mendukung perlindungan berkas tersimpan menggunakan algoritma standar modern (AES-256-GCM) serta cipher akademik pembanding (DES-CBC-HMAC, RC4-HMAC).
      </p>

      <form onSubmit={handleUpload} style={{ padding: '1.25rem', border: '1px solid #cbd5e1', borderRadius: 8, marginBottom: '1.5rem', backgroundColor: '#f8fafc' }}>
        <h3 style={{ margin: '0 0 1rem 0' }}>Unggah & Enkripsi Dokumen Baru</h3>
        <div style={{ display: 'grid', gap: '0.75rem' }}>
          <div>
            <label style={{ display: 'block', fontSize: '0.85rem', fontWeight: 'bold' }}>Judul Dokumen *</label>
            <input
              type="text"
              placeholder="Contoh: Pindaian KTP Pengurus"
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              required
              style={{ width: '100%', padding: '0.5rem', boxSizing: 'border-box' }}
            />
          </div>

          <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '1rem' }}>
            <div>
              <label style={{ display: 'block', fontSize: '0.85rem', fontWeight: 'bold' }}>Kategori Dokumen *</label>
              <select value={category} onChange={(e) => setCategory(e.target.value)} style={{ width: '100%', padding: '0.5rem' }}>
                {Object.entries(CATEGORY_LABELS).map(([val, label]) => (
                  <option key={val} value={val}>{label}</option>
                ))}
              </select>
            </div>
            <div>
              <label style={{ display: 'block', fontSize: '0.85rem', fontWeight: 'bold' }}>Algoritma Enkripsi Simetris *</label>
              <select value={cipherMode} onChange={(e) => setCipherMode(e.target.value)} style={{ width: '100%', padding: '0.5rem' }}>
                <option value="AES-256-GCM">AES-256-GCM (Direkomendasikan - Standar Industri)</option>
                <option value="DES-CBC-HMAC">DES-CBC-HMAC (Eksperimen Akademik Saja - Kunci 56-bit Usang)</option>
                <option value="RC4-HMAC">RC4-HMAC (Eksperimen Akademik Saja - Stream Cipher Usang)</option>
              </select>
            </div>
          </div>

          {/* Alert Peringatan Akademik jika memilih DES atau RC4 */}
          {cipherMode !== 'AES-256-GCM' && (
            <div style={{ padding: '0.75rem 1rem', backgroundColor: '#fef2f2', border: '1px solid #fecaca', borderRadius: 6, color: '#991b1b', fontSize: '0.85rem' }}>
              <strong>⚠️ PERINGATAN KEAMANAN AKADEMIK:</strong> Algoritma <code>{cipherMode}</code> adalah cipher yang telah usang dan terbukti rentan secara kriptoanalisis.
              Opsi ini disediakan <em>hanya untuk pemenuhan tugas akademik perbandingan performa/integritas</em> dan <strong>tidak boleh digunakan untuk keamanan data produksi sebenarnya</strong>.
            </div>
          )}

          <div>
            <label style={{ display: 'block', fontSize: '0.85rem' }}>Keterangan Singkat (Opsional)</label>
            <input
              type="text"
              placeholder="Catatan tambahan mengenai berkas ini"
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              style={{ width: '100%', padding: '0.5rem', boxSizing: 'border-box' }}
            />
          </div>

          <div>
            <label style={{ display: 'block', fontSize: '0.85rem', fontWeight: 'bold' }}>Pilih Berkas *</label>
            <input
              type="file"
              accept=".jpg,.jpeg,.png,.pdf,.mp4,.webm"
              onChange={(e) => setFile(e.target.files?.[0] || null)}
              required
            />
            <small style={{ display: 'block', color: '#666', marginTop: '0.25rem' }}>
              Format didukung: JPG, PNG, PDF, MP4, WebM (maksimal 50 MB).
            </small>
          </div>

          <div>
            <button
              type="submit"
              disabled={loading}
              style={{ padding: '0.6rem 1.5rem', backgroundColor: '#2563eb', color: '#fff', border: 'none', borderRadius: 4, cursor: 'pointer', fontWeight: 'bold' }}
            >
              {loading ? 'Mengenkripsi & Mengunggah...' : 'Enkripsi & Simpan ke Brankas'}
            </button>
          </div>
        </div>
      </form>

      {error && <p style={{ color: 'red' }}>{error}</p>}
      {success && <p style={{ color: 'green', fontWeight: 'bold' }}>{success}</p>}

      <h3>Daftar Dokumen di Brankas ({docs.length})</h3>
      {docs.length === 0 ? (
        <p style={{ color: '#666' }}>Belum ada dokumen di brankas.</p>
      ) : (
        <table style={{ width: '100%', borderCollapse: 'collapse', fontSize: '0.9rem' }}>
          <thead>
            <tr style={{ textAlign: 'left', borderBottom: '2px solid #cbd5e1', backgroundColor: '#f1f5f9' }}>
              <th style={{ padding: '0.5rem' }}>ID</th>
              <th style={{ padding: '0.5rem' }}>Judul & Berkas</th>
              <th style={{ padding: '0.5rem' }}>Kategori</th>
              <th style={{ padding: '0.5rem' }}>Algoritma</th>
              <th style={{ padding: '0.5rem' }}>Ukuran</th>
              <th style={{ padding: '0.5rem' }}>Aksi</th>
            </tr>
          </thead>
          <tbody>
            {docs.map((doc) => (
              <tr key={doc.id} style={{ borderBottom: '1px solid #e2e8f0' }}>
                <td style={{ padding: '0.5rem' }}>#{doc.id}</td>
                <td style={{ padding: '0.5rem' }}>
                  <strong>{doc.title}</strong>
                  <div style={{ fontSize: '0.8rem', color: '#666' }}>{doc.original_name}</div>
                </td>
                <td style={{ padding: '0.5rem' }}>{CATEGORY_LABELS[doc.category] || doc.category}</td>
                <td style={{ padding: '0.5rem' }}>
                  <span
                    style={{
                      padding: '0.2rem 0.5rem',
                      borderRadius: 4,
                      fontSize: '0.75rem',
                      fontWeight: 'bold',
                      backgroundColor:
                        doc.cipher_mode === 'AES-256-GCM'
                          ? '#dcfce7'
                          : doc.cipher_mode === 'DES-CBC-HMAC'
                          ? '#fef3c7'
                          : '#fee2e2',
                      color:
                        doc.cipher_mode === 'AES-256-GCM'
                          ? '#166534'
                          : doc.cipher_mode === 'DES-CBC-HMAC'
                          ? '#92400e'
                          : '#991b1b',
                    }}
                  >
                    {doc.cipher_mode || doc.encryption_alg}
                  </span>
                </td>
                <td style={{ padding: '0.5rem' }}>
                  {Math.ceil(doc.size_bytes / 1024)} KB
                </td>
                <td style={{ padding: '0.5rem' }}>
                  <div style={{ display: 'flex', gap: '0.5rem' }}>
                    <a
                      href={`${API_BASE}/vault/documents/${doc.id}/download`}
                      target="_blank"
                      rel="noreferrer"
                      style={{ padding: '0.25rem 0.6rem', backgroundColor: '#2563eb', color: '#fff', textDecoration: 'none', borderRadius: 4, fontSize: '0.8rem' }}
                    >
                      Dekripsi & Unduh
                    </a>
                    <button
                      type="button"
                      onClick={() => handleViewAudit(doc.id)}
                      style={{ padding: '0.25rem 0.5rem', backgroundColor: '#f1f5f9', border: '1px solid #cbd5e1', borderRadius: 4, cursor: 'pointer', fontSize: '0.8rem' }}
                    >
                      Audit
                    </button>
                    <button
                      type="button"
                      onClick={() => handleDelete(doc.id)}
                      style={{ padding: '0.25rem 0.5rem', backgroundColor: '#fee2e2', color: '#dc2626', border: '1px solid #fca5a5', borderRadius: 4, cursor: 'pointer', fontSize: '0.8rem' }}
                    >
                      Hapus
                    </button>
                  </div>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}

      {auditDocId && (
        <div style={{ marginTop: '1.5rem', padding: '1rem', border: '1px solid #cbd5e1', borderRadius: 6, backgroundColor: '#f8fafc' }}>
          <h4>Audit Trail Dokumen #{auditDocId}</h4>
          <ul style={{ margin: 0, paddingLeft: '1.25rem', fontSize: '0.85rem' }}>
            {auditLogs.map((l) => (
              <li key={l.id} style={{ marginBottom: '0.25rem' }}>
                [{l.created_at}] Aksi: <strong>{l.action}</strong> oleh {l.actor_email} (IP: {l.ip_address})
              </li>
            ))}
          </ul>
        </div>
      )}
    </div>
  );
}
