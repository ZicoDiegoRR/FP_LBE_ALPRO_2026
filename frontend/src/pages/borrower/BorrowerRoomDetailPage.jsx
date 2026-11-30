import { useState, useEffect } from 'react';
import { useParams, useNavigate } from 'react-router-dom';
import { apiRequest } from '../../services/api';

export default function BorrowerRoomDetailPage() {
  const { roomId } = useParams();
  const navigate = useNavigate();

  const [items, setItems] = useState([]);
  const [loans, setLoans] = useState([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  // Loan Request State
  const [selectedItemId, setSelectedItemId] = useState('');
  const [purpose, setPurpose] = useState('');
  const [startDate, setStartDate] = useState('');
  const [dueDate, setDueDate] = useState('');
  const [submittingLoan, setSubmittingLoan] = useState(false);
  const [loanSuccess, setLoanSuccess] = useState('');

  useEffect(() => {
    loadRoomData();
  }, [roomId]);

  const loadRoomData = async () => {
    setLoading(true);
    setError('');
    try {
      const its = await apiRequest(`/borrower/rooms/${roomId}/items`);
      setItems(its || []);
      const lns = await apiRequest('/borrower/loans');
      const filteredLoans = (lns || []).filter((l) => String(l.room_id) === String(roomId));
      setLoans(filteredLoans);
    } catch (err) {
      setError(err.message || 'Gagal memuat detail ruang');
    } finally {
      setLoading(false);
    }
  };

  const handleApplyLoan = async (e) => {
    e.preventDefault();
    if (!selectedItemId) {
      alert('Pilih barang yang ingin dipinjam');
      return;
    }
    setSubmittingLoan(true);
    setLoanSuccess('');
    setError('');
    try {
      const res = await apiRequest(`/borrower/rooms/${roomId}/loans`, {
        method: 'POST',
        body: JSON.stringify({
          item_id: parseInt(selectedItemId),
          purpose,
          requested_start_at: startDate,
          requested_due_at: dueDate,
        }),
      });
      setLoanSuccess(res.message || 'Pengajuan peminjaman berhasil dikirim!');
      setPurpose('');
      setStartDate('');
      setDueDate('');
      setSelectedItemId('');
      loadRoomData();
    } catch (err) {
      setError(err.message);
    } finally {
      setSubmittingLoan(false);
    }
  };

  if (loading) {
    return <p style={{ textAlign: 'center', marginTop: '2rem' }}>Memuat inventaris ruang...</p>;
  }

  return (
    <div style={{ maxWidth: 850, margin: '0 auto', fontFamily: 'sans-serif', padding: '0 1rem' }}>
      <button
        type="button"
        onClick={() => navigate('/borrower/dashboard')}
        style={{ marginBottom: '1rem', padding: '0.4rem 0.8rem', backgroundColor: '#f1f5f9', border: '1px solid #cbd5e1', borderRadius: 4, cursor: 'pointer' }}
      >
        ← Kembali ke Dashboard
      </button>

      <h2>Ruang Peminjaman Barang</h2>

      {error && <p style={{ color: 'red' }}>{error}</p>}
      {loanSuccess && <p style={{ color: '#16a34a', fontWeight: 'bold' }}>{loanSuccess}</p>}

      {/* Form Ajukan Peminjaman */}
      <div style={{ backgroundColor: '#f8fafc', border: '1px solid #cbd5e1', borderRadius: 8, padding: '1.25rem', marginBottom: '2rem' }}>
        <h3 style={{ marginTop: 0 }}>Ajukan Peminjaman Barang</h3>
        <form onSubmit={handleApplyLoan}>
          <div style={{ marginBottom: '1rem' }}>
            <label style={{ display: 'block', fontWeight: 'bold', fontSize: '0.9rem' }}>Pilih Barang Tersedia *</label>
            <select
              value={selectedItemId}
              onChange={(e) => setSelectedItemId(e.target.value)}
              required
              style={{ width: '100%', padding: '0.5rem' }}
            >
              <option value="">-- Pilih Barang --</option>
              {items.map((it) => (
                <option key={it.id} value={it.id} disabled={it.available_units <= 0}>
                  {it.name} [{it.code}] - Tersedia: {it.available_units} / {it.total_units} unit
                </option>
              ))}
            </select>
          </div>

          <div style={{ marginBottom: '1rem' }}>
            <label style={{ display: 'block', fontWeight: 'bold', fontSize: '0.9rem' }}>Tujuan Peminjaman *</label>
            <textarea
              required
              rows={2}
              placeholder="Contoh: Praktikum Pemrograman Jaringan / Kegiatan Seminar"
              value={purpose}
              onChange={(e) => setPurpose(e.target.value)}
              style={{ width: '100%', padding: '0.5rem', boxSizing: 'border-box' }}
            />
          </div>

          <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '1rem', marginBottom: '1rem' }}>
            <div>
              <label style={{ display: 'block', fontWeight: 'bold', fontSize: '0.9rem' }}>Tanggal Mulai *</label>
              <input
                type="date"
                required
                value={startDate}
                onChange={(e) => setStartDate(e.target.value)}
                style={{ width: '100%', padding: '0.4rem', boxSizing: 'border-box' }}
              />
            </div>
            <div>
              <label style={{ display: 'block', fontWeight: 'bold', fontSize: '0.9rem' }}>Tanggal Pengembalian *</label>
              <input
                type="date"
                required
                value={dueDate}
                onChange={(e) => setDueDate(e.target.value)}
                style={{ width: '100%', padding: '0.4rem', boxSizing: 'border-box' }}
              />
            </div>
          </div>

          <button
            type="submit"
            disabled={submittingLoan}
            style={{ padding: '0.6rem 1.5rem', backgroundColor: '#2563eb', color: '#fff', border: 'none', borderRadius: 4, cursor: 'pointer', fontWeight: 'bold' }}
          >
            {submittingLoan ? 'Mengirim Pengajuan...' : 'Kirim Pengajuan Peminjaman'}
          </button>
        </form>
      </div>

      {/* Katalog Barang Ruang */}
      <div style={{ marginBottom: '2rem' }}>
        <h3>Katalog Barang di Ruang Ini</h3>
        {items.length === 0 ? (
          <p style={{ color: '#64748b' }}>Belum ada barang di ruang ini.</p>
        ) : (
          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fill, minmax(240px, 1fr))', gap: '1rem' }}>
            {items.map((it) => (
              <div key={it.id} style={{ border: '1px solid #e2e8f0', borderRadius: 6, padding: '0.75rem', backgroundColor: '#fff' }}>
                <h4 style={{ margin: '0 0 0.25rem 0' }}>{it.name}</h4>
                <div style={{ fontSize: '0.8rem', color: '#64748b', marginBottom: '0.5rem' }}>Kode: {it.code}</div>
                <p style={{ fontSize: '0.85rem', color: '#475569', margin: '0 0 0.5rem 0' }}>{it.description || '-'}</p>
                <div style={{ fontSize: '0.85rem' }}>
                  Unit Tersedia:{' '}
                  <strong style={{ color: it.available_units > 0 ? '#16a34a' : '#dc2626' }}>
                    {it.available_units}
                  </strong>{' '}
                  / {it.total_units}
                </div>
              </div>
            ))}
          </div>
        )}
      </div>

      {/* Riwayat Peminjaman Anda di Ruang Ini */}
      <div>
        <h3>Riwayat Peminjaman Anda</h3>
        {loans.length === 0 ? (
          <p style={{ color: '#64748b' }}>Anda belum memiliki pinjaman di ruang ini.</p>
        ) : (
          <table style={{ width: '100%', borderCollapse: 'collapse', textAlign: 'left', fontSize: '0.9rem' }}>
            <thead>
              <tr style={{ borderBottom: '2px solid #cbd5e1', backgroundColor: '#f1f5f9' }}>
                <th style={{ padding: '0.5rem' }}>ID</th>
                <th style={{ padding: '0.5rem' }}>Barang</th>
                <th style={{ padding: '0.5rem' }}>Tujuan</th>
                <th style={{ padding: '0.5rem' }}>Jadwal</th>
                <th style={{ padding: '0.5rem' }}>Status</th>
              </tr>
            </thead>
            <tbody>
              {loans.map((ln) => (
                <tr key={ln.id} style={{ borderBottom: '1px solid #e2e8f0' }}>
                  <td style={{ padding: '0.5rem' }}>#{ln.id}</td>
                  <td style={{ padding: '0.5rem' }}>
                    <strong>{ln.item_name}</strong> {ln.unit_code && `(${ln.unit_code})`}
                  </td>
                  <td style={{ padding: '0.5rem' }}>{ln.purpose}</td>
                  <td style={{ padding: '0.5rem', fontSize: '0.8rem' }}>
                    {ln.requested_start_at} s/d {ln.requested_due_at}
                  </td>
                  <td style={{ padding: '0.5rem' }}>
                    <span
                      style={{
                        padding: '0.2rem 0.5rem',
                        borderRadius: 4,
                        fontSize: '0.8rem',
                        fontWeight: 'bold',
                        backgroundColor:
                          ln.status === 'handed_over'
                            ? '#dbeafe'
                            : ln.status === 'approved'
                            ? '#fef3c7'
                            : ln.status === 'returned'
                            ? '#dcfce7'
                            : '#fee2e2',
                      }}
                    >
                      {ln.status}
                    </span>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>
    </div>
  );
}
