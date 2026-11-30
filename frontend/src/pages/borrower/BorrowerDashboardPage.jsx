import { useState, useEffect } from 'react';
import { useNavigate } from 'react-router-dom';
import { apiRequest } from '../../services/api';
import DynamicMembershipForm from './JoinroomPage';

export default function BorrowerDashboardPage() {
  const navigate = useNavigate();
  const [dashboard, setDashboard] = useState({
    active_memberships: [],
    pending_applications: [],
    pending_leaves: [],
  });
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  // Cari Ruang State
  const [searchCode, setSearchCode] = useState('');
  const [searching, setSearching] = useState(false);
  const [searchedRoom, setSearchedRoom] = useState(null);
  const [searchError, setSearchError] = useState('');
  const [applying, setApplying] = useState(false);
  const [applySuccess, setApplySuccess] = useState('');

  // Keluar Ruang State
  const [leavingRoomId, setLeavingRoomId] = useState(null);
  const [leaveReason, setLeaveReason] = useState('');

  useEffect(() => {
    loadDashboard();
  }, []);

  const loadDashboard = async () => {
    setLoading(true);
    setError('');
    try {
      const data = await apiRequest('/borrower/dashboard');
      setDashboard({
        active_memberships: data.active_memberships || [],
        pending_applications: data.pending_applications || [],
        pending_leaves: data.pending_leaves || [],
      });
    } catch (err) {
      setError(err.message || 'Gagal memuat dashboard peminjam');
    } finally {
      setLoading(false);
    }
  };

  const totalRoomsUsed = dashboard.active_memberships.length + dashboard.pending_applications.length;
  const isMaxRoomsReached = totalRoomsUsed >= 3;

  const handleSearchRoom = async (e) => {
    e.preventDefault();
    if (!searchCode.trim()) return;
    setSearching(true);
    setSearchError('');
    setSearchedRoom(null);
    setApplySuccess('');
    try {
      const room = await apiRequest(`/borrower/rooms/lookup?code=${encodeURIComponent(searchCode.trim())}`);
      setSearchedRoom(room);
    } catch (err) {
      setSearchError(err.message || 'Ruang tidak ditemukan');
    } finally {
      setSearching(false);
    }
  };

  const handleApply = async (formData) => {
    if (isMaxRoomsReached) {
      alert('Anda telah mencapai batas maksimal 3 ruang (termasuk pengajuan pending).');
      return;
    }
    if (!searchedRoom) return;
    setApplying(true);
    setSearchError('');
    try {
      formData.append('form_version_id', searchedRoom.active_form_version_id || 1);
      const res = await apiRequest(`/borrower/rooms/${searchedRoom.id}/apply`, {
        method: 'POST',
        body: formData,
      });
      setApplySuccess(res.message || 'Pengajuan keanggotaan berhasil dikirim!');
      setSearchedRoom(null);
      setSearchCode('');
      loadDashboard();
    } catch (err) {
      setSearchError(err.message);
    } finally {
      setApplying(false);
    }
  };

  const handleConfirmLeave = async (roomId) => {
    try {
      const res = await apiRequest(`/borrower/rooms/${roomId}/leave`, {
        method: 'POST',
        body: JSON.stringify({ reason: leaveReason }),
      });
      alert(res.message);
      setLeavingRoomId(null);
      setLeaveReason('');
      loadDashboard();
    } catch (err) {
      alert(err.message);
    }
  };

  if (loading) {
    return <p style={{ textAlign: 'center', marginTop: '2rem' }}>Memuat dashboard peminjam...</p>;
  }

  return (
    <div style={{ maxWidth: 900, margin: '0 auto', fontFamily: 'sans-serif', padding: '0 1rem' }}>
      {/* Kuota Card */}
      <div
        style={{
          display: 'flex',
          justifyContent: 'space-between',
          alignItems: 'center',
          padding: '1rem 1.5rem',
          backgroundColor: isMaxRoomsReached ? '#fef2f2' : '#f0fdf4',
          border: `1px solid ${isMaxRoomsReached ? '#fca5a5' : '#86efac'}`,
          borderRadius: 8,
          marginBottom: '1.5rem',
        }}
      >
        <div>
          <h2 style={{ margin: '0 0 0.25rem 0', fontSize: '1.25rem' }}>Status Kuota Ruang Anda</h2>
          <p style={{ margin: 0, color: '#475569', fontSize: '0.9rem' }}>
            Setiap peminjam dibatasi maksimal <strong>3 ruang</strong> (gabungan keanggotaan aktif dan pengajuan pending).
          </p>
        </div>
        <div style={{ textAlign: 'center' }}>
          <span style={{ fontSize: '1.75rem', fontWeight: 'bold', color: isMaxRoomsReached ? '#dc2626' : '#16a34a' }}>
            {totalRoomsUsed} / 3
          </span>
          <div style={{ fontSize: '0.8rem', color: '#64748b' }}>Ruang Terpakai</div>
        </div>
      </div>

      {error && <p style={{ color: 'red' }}>{error}</p>}
      {applySuccess && <p style={{ color: '#16a34a', fontWeight: 'bold' }}>{applySuccess}</p>}

      {/* Bagian 1: Cari & Gabung Ruang Baru */}
      <div style={{ backgroundColor: '#fff', border: '1px solid #cbd5e1', borderRadius: 8, padding: '1.25rem', marginBottom: '1.5rem' }}>
        <h3 style={{ marginTop: 0 }}>+ Gabung ke Ruang Penyedia</h3>
        {isMaxRoomsReached ? (
          <p style={{ color: '#dc2626', margin: 0 }}>
            ⚠️ Kuota 3 ruang Anda telah penuh. Anda harus keluar dari salah satu ruang atau menunggu pengajuan yang ada sebelum bergabung ke ruang lain.
          </p>
        ) : (
          <div>
            <form onSubmit={handleSearchRoom} style={{ display: 'flex', gap: '0.5rem', marginBottom: '1rem' }}>
              <input
                type="text"
                placeholder="Masukkan 8 digit kode ruang (contoh: ABCDEF12)"
                value={searchCode}
                onChange={(e) => setSearchCode(e.target.value.toUpperCase())}
                style={{ flex: 1, padding: '0.5rem', letterSpacing: '1px', textTransform: 'uppercase' }}
              />
              <button
                type="submit"
                disabled={searching}
                style={{ padding: '0.5rem 1.25rem', backgroundColor: '#2563eb', color: '#fff', border: 'none', borderRadius: 4, cursor: 'pointer' }}
              >
                {searching ? 'Mencari...' : 'Cari Ruang'}
              </button>
            </form>

            {searchError && <p style={{ color: 'red' }}>{searchError}</p>}

            {/* Informasi Ruang & Form Dinamis */}
            {searchedRoom && (
              <div style={{ backgroundColor: '#f8fafc', border: '1px solid #e2e8f0', borderRadius: 8, padding: '1rem', marginTop: '1rem' }}>
                <div style={{ display: 'flex', gap: '1rem', alignItems: 'center', marginBottom: '1rem' }}>
                  <img
                    src={`/api/v1/rooms/${searchedRoom.id}/photo`}
                    alt="Foto Ruang"
                    style={{ width: 70, height: 70, objectFit: 'cover', borderRadius: 6 }}
                    onError={(e) => { e.target.style.display = 'none'; }}
                  />
                  <div>
                    <h4 style={{ margin: '0 0 0.25rem 0' }}>{searchedRoom.name}</h4>
                    <p style={{ margin: 0, color: '#64748b', fontSize: '0.9rem' }}>{searchedRoom.description}</p>
                    <small style={{ color: '#475569' }}>
                      Batas Pinjaman: {searchedRoom.max_active_loans_per_member} barang | Mode Keluar:{' '}
                      {searchedRoom.leave_mode === 'approval' ? 'Persetujuan Penyedia' : 'Bebas Langsung'}
                    </small>
                  </div>
                </div>

                <div style={{ borderTop: '1px solid #cbd5e1', paddingTop: '1rem' }}>
                  <h5 style={{ margin: '0 0 0.75rem 0' }}>Lengkapi Formulir Keanggotaan:</h5>
                  <DynamicMembershipForm
                    schema={searchedRoom.form_schema || []}
                    onSubmit={handleApply}
                    loading={applying}
                    error={searchError}
                  />
                </div>
              </div>
            )}
          </div>
        )}
      </div>

      {/* Bagian 2: Ruang yang Sudah Diikuti (Aktif) */}
      <div style={{ marginBottom: '1.5rem' }}>
        <h3>Ruang yang Anda Ikuti ({dashboard.active_memberships.length})</h3>
        {dashboard.active_memberships.length === 0 ? (
          <p style={{ color: '#64748b' }}>Anda belum menjadi anggota aktif di ruang manapun.</p>
        ) : (
          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fill, minmax(280px, 1fr))', gap: '1rem' }}>
            {dashboard.active_memberships.map((m) => (
              <div
                key={m.id}
                style={{
                  border: '1px solid #cbd5e1',
                  borderRadius: 8,
                  padding: '1rem',
                  backgroundColor: '#fff',
                  boxShadow: '0 1px 3px rgba(0,0,0,0.05)',
                }}
              >
                <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'flex-start' }}>
                  <div>
                    <h4 style={{ margin: '0 0 0.25rem 0' }}>{m.room_name}</h4>
                    <span style={{ fontSize: '0.8rem', color: '#64748b' }}>Kode: {m.room_code}</span>
                  </div>
                  <span style={{ padding: '0.2rem 0.5rem', backgroundColor: '#dcfce7', color: '#166534', borderRadius: 4, fontSize: '0.75rem', fontWeight: 'bold' }}>
                    AKTIF
                  </span>
                </div>

                <p style={{ fontSize: '0.85rem', color: '#64748b', margin: '0.5rem 0' }}>
                  Bergabung: {m.joined_at}
                </p>

                <div style={{ display: 'flex', gap: '0.5rem', marginTop: '1rem' }}>
                  <button
                    type="button"
                    onClick={() => navigate(`/borrower/rooms/${m.room_id}`)}
                    style={{ flex: 1, padding: '0.5rem', backgroundColor: '#2563eb', color: '#fff', border: 'none', borderRadius: 4, cursor: 'pointer', fontSize: '0.85rem' }}
                  >
                    Buka Ruang & Pinjam
                  </button>
                  <button
                    type="button"
                    onClick={() => setLeavingRoomId(m.room_id)}
                    style={{ padding: '0.5rem 0.75rem', backgroundColor: '#f1f5f9', color: '#dc2626', border: '1px solid #cbd5e1', borderRadius: 4, cursor: 'pointer', fontSize: '0.85rem' }}
                  >
                    Keluar
                  </button>
                </div>

                {/* Dialog Keluar Ruang */}
                {leavingRoomId === m.room_id && (
                  <div style={{ marginTop: '0.75rem', padding: '0.75rem', backgroundColor: '#fef2f2', border: '1px solid #fecaca', borderRadius: 4 }}>
                    <p style={{ margin: '0 0 0.5rem 0', fontSize: '0.85rem', fontWeight: 'bold', color: '#991b1b' }}>
                      Konfirmasi Keluar dari {m.room_name}
                    </p>
                    <small style={{ display: 'block', color: '#7f1d1d', marginBottom: '0.5rem' }}>
                      Catatan: Anda tidak dapat keluar jika masih memiliki peminjaman aktif.
                    </small>
                    {m.leave_mode === 'approval' && (
                      <input
                        type="text"
                        placeholder="Alasan keluar (opsional)"
                        value={leaveReason}
                        onChange={(e) => setLeaveReason(e.target.value)}
                        style={{ width: '100%', padding: '0.35rem', marginBottom: '0.5rem', boxSizing: 'border-box' }}
                      />
                    )}
                    <div style={{ display: 'flex', gap: '0.5rem' }}>
                      <button
                        type="button"
                        onClick={() => handleConfirmLeave(m.room_id)}
                        style={{ padding: '0.3rem 0.8rem', backgroundColor: '#dc2626', color: '#fff', border: 'none', borderRadius: 4, cursor: 'pointer', fontSize: '0.8rem' }}
                      >
                        Ya, Keluar
                      </button>
                      <button
                        type="button"
                        onClick={() => { setLeavingRoomId(null); setLeaveReason(''); }}
                        style={{ padding: '0.3rem 0.8rem', backgroundColor: '#9ca3af', color: '#fff', border: 'none', borderRadius: 4, cursor: 'pointer', fontSize: '0.8rem' }}
                      >
                        Batal
                      </button>
                    </div>
                  </div>
                )}
              </div>
            ))}
          </div>
        )}
      </div>

      {/* Bagian 3: Pengajuan Bergabung Menunggu Keputusan (Pending) */}
      <div style={{ marginBottom: '1.5rem' }}>
        <h3>Pengajuan Bergabung yang Menunggu Keputusan ({dashboard.pending_applications.length})</h3>
        {dashboard.pending_applications.length === 0 ? (
          <p style={{ color: '#64748b' }}>Tidak ada pengajuan yang berstatus pending.</p>
        ) : (
          <div style={{ display: 'flex', flexDirection: 'column', gap: '0.75rem' }}>
            {dashboard.pending_applications.map((app) => (
              <div key={app.id} style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', padding: '0.75rem 1rem', border: '1px solid #cbd5e1', borderRadius: 6, backgroundColor: '#fff' }}>
                <div>
                  <strong>{app.room_name}</strong> (Kode: {app.room_code})
                  <div style={{ fontSize: '0.8rem', color: '#64748b' }}>Diajukan: {app.created_at}</div>
                </div>
                <span style={{ padding: '0.2rem 0.6rem', backgroundColor: '#fef3c7', color: '#92400e', borderRadius: 4, fontSize: '0.8rem', fontWeight: 'bold' }}>
                  MENUNGGU PERSETUJUAN
                </span>
              </div>
            ))}
          </div>
        )}
      </div>

      {/* Bagian 4: Permintaan Keluar yang Menunggu Keputusan */}
      {dashboard.pending_leaves.length > 0 && (
        <div style={{ marginBottom: '1.5rem' }}>
          <h3>Permintaan Keluar yang Menunggu Keputusan</h3>
          <div style={{ display: 'flex', flexDirection: 'column', gap: '0.75rem' }}>
            {dashboard.pending_leaves.map((lr) => (
              <div key={lr.id} style={{ padding: '0.75rem 1rem', border: '1px solid #fecaca', borderRadius: 6, backgroundColor: '#fef2f2' }}>
                <strong>{lr.room_name}</strong> - Permintaan keluar Anda menunggu persetujuan penyedia.
                {lr.reason && <div style={{ fontSize: '0.85rem', color: '#7f1d1d' }}>Alasan: {lr.reason}</div>}
              </div>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}
