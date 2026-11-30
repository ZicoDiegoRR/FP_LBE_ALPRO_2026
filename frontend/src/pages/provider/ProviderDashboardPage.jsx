import { useState, useEffect } from 'react';
import { apiRequest } from '../../services/api';

export default function ProviderDashboardPage() {
  const [room, setRoom] = useState(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [activeTab, setActiveTab] = useState('applications');

  // State Buat Ruang
  const [showConfirmCreate, setShowConfirmCreate] = useState(false);
  const [isCreating, setIsCreating] = useState(false);
  const [createForm, setCreateForm] = useState({
    name: '',
    description: '',
    max_members: 50,
    max_active_loans_per_member: 2,
    leave_mode: 'approval',
  });
  const [createPhoto, setCreatePhoto] = useState(null);
  const [createSubmitting, setIsSubmitting] = useState(false);

  // Tab Data States
  const [applications, setApplications] = useState([]);
  const [members, setMembers] = useState([]);
  const [leaveRequests, setLeaveRequests] = useState([]);
  const [items, setItems] = useState([]);
  const [loans, setLoans] = useState([]);
  const [refreshTrigger, setRefreshTrigger] = useState(0);

  // Form State untuk Tambah Barang
  const [itemForm, setItemForm] = useState({ name: '', code: '', description: '', unit_count: 1 });
  const [itemSubmitting, setItemSubmitting] = useState(false);

  // State untuk catatan penolakan pengajuan
  const [rejectNote, setRejectNote] = useState('');
  const [rejectingAppId, setRejectingAppId] = useState(null);

  // Form Builder state
  const [formSchema, setFormSchema] = useState([]);
  const [newField, setNewField] = useState({ key: '', label: '', type: 'text', required: true });

  useEffect(() => {
    loadRoom();
  }, [refreshTrigger]);

  const loadRoom = async () => {
    setLoading(true);
    setError('');
    try {
      const data = await apiRequest('/provider/rooms/me');
      setRoom(data);
      if (data) {
        setFormSchema(data.form_schema || []);
        loadTabData(activeTab);
      }
    } catch (err) {
      setError(err.message || 'Gagal memuat ruang');
    } finally {
      setLoading(false);
    }
  };

  const loadTabData = async (tab) => {
    try {
      if (tab === 'applications') {
        const apps = await apiRequest('/provider/rooms/me/applications');
        setApplications(apps);
      } else if (tab === 'members') {
        const mems = await apiRequest('/provider/rooms/me/members');
        setMembers(mems);
      } else if (tab === 'leaves') {
        const lvs = await apiRequest('/provider/rooms/me/leave-requests');
        setLeaveRequests(lvs);
      } else if (tab === 'items') {
        const its = await apiRequest('/provider/items');
        setItems(its);
      } else if (tab === 'loans') {
        const lns = await apiRequest('/provider/loans');
        setLoans(lns);
      }
    } catch (err) {
      setError(err.message);
    }
  };

  const handleTabChange = (tab) => {
    setActiveTab(tab);
    loadTabData(tab);
  };

  // Buat Ruang Baru
  const handleCreateRoom = async (e) => {
    e.preventDefault();
    if (!createPhoto) {
      alert('Foto profil ruang wajib diunggah');
      return;
    }
    setIsSubmitting(true);
    setError('');
    try {
      const fd = new FormData();
      fd.append('name', createForm.name);
      fd.append('description', createForm.description);
      fd.append('max_members', createForm.max_members);
      fd.append('max_active_loans_per_member', createForm.max_active_loans_per_member);
      fd.append('leave_mode', createForm.leave_mode);
      fd.append('photo', createPhoto);

      const newRoom = await apiRequest('/provider/rooms', {
        method: 'POST',
        body: fd,
      });
      setRoom(newRoom);
      setIsCreating(false);
      setShowConfirmCreate(false);
      setRefreshTrigger((prev) => prev + 1);
    } catch (err) {
      setError(err.message);
    } finally {
      setIsSubmitting(false);
    }
  };

  // Persetujuan Pengajuan Anggota
  const handleApproveApp = async (appId) => {
    if (!window.confirm('Setujui pengajuan keanggotaan ini?')) return;
    try {
      await apiRequest(`/provider/applications/${appId}/approve`, { method: 'POST' });
      loadTabData('applications');
    } catch (err) {
      alert(err.message);
    }
  };

  const handleRejectApp = async (appId) => {
    try {
      await apiRequest(`/provider/applications/${appId}/reject`, {
        method: 'POST',
        body: JSON.stringify({ note: rejectNote }),
      });
      setRejectingAppId(null);
      setRejectNote('');
      loadTabData('applications');
    } catch (err) {
      alert(err.message);
    }
  };

  // Review Permintaan Keluar
  const handleReviewLeave = async (reqId, approve) => {
    const act = approve ? 'menyetujui' : 'menolak';
    if (!window.confirm(`Yakin ingin ${act} permintaan keluar anggota ini?`)) return;
    try {
      await apiRequest(`/provider/leave-requests/${reqId}/${approve ? 'approve' : 'reject'}`, {
        method: 'POST',
      });
      loadTabData('leaves');
    } catch (err) {
      alert(err.message);
    }
  };

  // Tambah Barang
  const handleAddItem = async (e) => {
    e.preventDefault();
    setItemSubmitting(true);
    try {
      await apiRequest('/provider/items', {
        method: 'POST',
        body: JSON.stringify(itemForm),
      });
      setItemForm({ name: '', code: '', description: '', unit_count: 1 });
      loadTabData('items');
    } catch (err) {
      alert(err.message);
    } finally {
      setItemSubmitting(false);
    }
  };

  // Transisi Peminjaman (reject, handover, return)
  const handleTransitionLoan = async (loanId, action) => {
    const label = action === 'handover' ? 'menyerahkan barang' : action === 'return' ? 'menerima kembali barang' : 'menolak peminjaman';
    if (!window.confirm(`Konfirmasi untuk ${label}?`)) return;
    try {
      await apiRequest(`/provider/loans/${loanId}/${action}`, {
        method: 'POST',
        body: JSON.stringify({ action }),
      });
      loadTabData('loans');
    } catch (err) {
      alert(err.message);
    }
  };

  // Form Builder
  const handleAddField = () => {
    if (!newField.key || !newField.label) {
      alert('Key dan Label wajib diisi');
      return;
    }
    const cleanKey = newField.key.trim().toLowerCase().replace(/[^a-z0-9_]/g, '_');
    const updated = [...formSchema, { ...newField, key: cleanKey }];
    setFormSchema(updated);
    setNewField({ key: '', label: '', type: 'text', required: true });
  };

  const handleRemoveField = (idx) => {
    setFormSchema(formSchema.filter((_, i) => i !== idx));
  };

  const handlePublishSchema = async () => {
    try {
      await apiRequest('/provider/rooms/me/form', {
        method: 'PUT',
        body: JSON.stringify({ schema: formSchema }),
      });
      alert('Formulir keanggotaan berhasil diterbitkan!');
    } catch (err) {
      alert(err.message);
    }
  };

  if (loading) {
    return <p style={{ textAlign: 'center', marginTop: '2rem' }}>Memuat data ruang...</p>;
  }

  // ==================== KONDISI 1: BELUM MEMILIKI RUANG ====================
  if (!room) {
    return (
      <div style={{ maxWidth: 640, margin: '2rem auto', fontFamily: 'sans-serif', padding: '0 1rem' }}>
        <div style={{ textAlign: 'center', padding: '3rem 1.5rem', border: '1px dashed #bbb', borderRadius: 8 }}>
          <h2 style={{ marginTop: 0 }}>Belum Memiliki Ruang Layanan</h2>
          <p style={{ color: '#666' }}>
            Setiap akun Penyedia (Provider) dapat membuat dan mengelola 1 ruang peminjaman untuk melayani Borrower.
          </p>

          {!isCreating && (
            <button
              type="button"
              onClick={() => setShowConfirmCreate(true)}
              style={{
                padding: '0.75rem 1.5rem',
                fontSize: '1rem',
                backgroundColor: '#2563eb',
                color: '#fff',
                border: 'none',
                borderRadius: 6,
                cursor: 'pointer',
              }}
            >
              + Buat Ruang Sekarang
            </button>
          )}

          {/* Konfirmasi Ya / Tidak Sebelum Menampilkan Form */}
          {showConfirmCreate && !isCreating && (
            <div
              style={{
                marginTop: '1.5rem',
                padding: '1.25rem',
                backgroundColor: '#eff6ff',
                border: '1px solid #bfdbfe',
                borderRadius: 6,
                textAlign: 'center',
              }}
            >
              <p style={{ fontWeight: 'bold', margin: '0 0 1rem 0' }}>
                Apakah Anda yakin ingin membuat ruang peminjaman baru?
              </p>
              <div style={{ display: 'flex', gap: '1rem', justifyContent: 'center' }}>
                <button
                  type="button"
                  onClick={() => setIsCreating(true)}
                  style={{ padding: '0.5rem 1.25rem', backgroundColor: '#16a34a', color: '#fff', border: 'none', borderRadius: 4, cursor: 'pointer' }}
                >
                  Ya, Lanjutkan
                </button>
                <button
                  type="button"
                  onClick={() => setShowConfirmCreate(false)}
                  style={{ padding: '0.5rem 1.25rem', backgroundColor: '#9ca3af', color: '#fff', border: 'none', borderRadius: 4, cursor: 'pointer' }}
                >
                  Tidak
                </button>
              </div>
            </div>
          )}

          {/* Form Buat Ruang */}
          {isCreating && (
            <form onSubmit={handleCreateRoom} style={{ marginTop: '2rem', textAlign: 'left' }}>
              <h3>Formulir Pembuatan Ruang</h3>
              {error && <p style={{ color: 'red' }}>{error}</p>}
              <div style={{ marginBottom: '1rem' }}>
                <label style={{ display: 'block', fontWeight: 'bold' }}>Nama Ruang *</label>
                <input
                  type="text"
                  required
                  placeholder="Contoh: Ruang Lab Multimedia & Peralatan"
                  value={createForm.name}
                  onChange={(e) => setCreateForm({ ...createForm, name: e.target.value })}
                  style={{ width: '100%', padding: '0.5rem', boxSizing: 'border-box' }}
                />
              </div>

              <div style={{ marginBottom: '1rem' }}>
                <label style={{ display: 'block', fontWeight: 'bold' }}>Deskripsi Ruang</label>
                <textarea
                  rows={3}
                  placeholder="Jelaskan jenis layanan, syarat umum, atau inventaris yang tersedia"
                  value={createForm.description}
                  onChange={(e) => setCreateForm({ ...createForm, description: e.target.value })}
                  style={{ width: '100%', padding: '0.5rem', boxSizing: 'border-box' }}
                />
              </div>

              <div style={{ marginBottom: '1rem' }}>
                <label style={{ display: 'block', fontWeight: 'bold' }}>Foto Profil Ruang (Wajib) *</label>
                <input
                  type="file"
                  accept="image/png,image/jpeg"
                  required
                  onChange={(e) => setCreatePhoto(e.target.files?.[0] || null)}
                />
                <small style={{ display: 'block', color: '#666' }}>Format JPG/PNG, maksimal 2MB.</small>
              </div>

              <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '1rem', marginBottom: '1rem' }}>
                <div>
                  <label style={{ display: 'block', fontWeight: 'bold' }}>Batas Maksimal Anggota *</label>
                  <input
                    type="number"
                    min={1}
                    required
                    value={createForm.max_members}
                    onChange={(e) => setCreateForm({ ...createForm, max_members: parseInt(e.target.value) || 1 })}
                    style={{ width: '100%', padding: '0.5rem', boxSizing: 'border-box' }}
                  />
                </div>
                <div>
                  <label style={{ display: 'block', fontWeight: 'bold' }}>Batas Pinjaman Aktif per Anggota *</label>
                  <input
                    type="number"
                    min={1}
                    required
                    value={createForm.max_active_loans_per_member}
                    onChange={(e) => setCreateForm({ ...createForm, max_active_loans_per_member: parseInt(e.target.value) || 1 })}
                    style={{ width: '100%', padding: '0.5rem', boxSizing: 'border-box' }}
                  />
                </div>
              </div>

              <div style={{ marginBottom: '1.5rem' }}>
                <label style={{ display: 'block', fontWeight: 'bold' }}>Mode Keluar Ruang (Leave Mode) *</label>
                <select
                  value={createForm.leave_mode}
                  onChange={(e) => setCreateForm({ ...createForm, leave_mode: e.target.value })}
                  style={{ width: '100%', padding: '0.5rem' }}
                >
                  <option value="approval">Memerlukan Persetujuan Penyedia (Approval Required)</option>
                  <option value="free">Bebas Langsung Keluar (Asal Tidak Ada Pinjaman Aktif)</option>
                </select>
              </div>

              <div style={{ display: 'flex', gap: '1rem' }}>
                <button
                  type="submit"
                  disabled={createSubmitting}
                  style={{ padding: '0.75rem 1.5rem', backgroundColor: '#2563eb', color: '#fff', border: 'none', borderRadius: 4, cursor: 'pointer' }}
                >
                  {createSubmitting ? 'Membuat Ruang...' : 'Simpan & Buka Ruang'}
                </button>
                <button
                  type="button"
                  onClick={() => setIsCreating(false)}
                  style={{ padding: '0.75rem 1.5rem', backgroundColor: '#9ca3af', color: '#fff', border: 'none', borderRadius: 4, cursor: 'pointer' }}
                >
                  Batal
                </button>
              </div>
            </form>
          )}
        </div>
      </div>
    );
  }

  // ==================== KONDISI 2: SUDAH MEMILIKI RUANG ====================
  return (
    <div style={{ maxWidth: 1000, margin: '0 auto', fontFamily: 'sans-serif', padding: '0 1rem' }}>
      {/* Header Ruang */}
      <div
        style={{
          display: 'flex',
          gap: '1.5rem',
          alignItems: 'center',
          padding: '1.5rem',
          backgroundColor: '#f8fafc',
          border: '1px solid #e2e8f0',
          borderRadius: 8,
          marginBottom: '1.5rem',
        }}
      >
        <img
          src={`/api/v1/provider/rooms/me/photo?t=${refreshTrigger}`}
          alt="Foto Ruang"
          style={{ width: 100, height: 100, objectFit: 'cover', borderRadius: 8, border: '2px solid #cbd5e1' }}
          onError={(e) => {
            e.target.style.display = 'none';
          }}
        />
        <div style={{ flex: 1 }}>
          <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'flex-start' }}>
            <div>
              <h1 style={{ margin: '0 0 0.5rem 0', fontSize: '1.5rem' }}>{room.name}</h1>
              <p style={{ margin: 0, color: '#64748b' }}>{room.description || 'Tidak ada deskripsi'}</p>
            </div>
            <div style={{ textAlign: 'right' }}>
              <span style={{ fontSize: '0.85rem', color: '#64748b' }}>KODE RUANG BORROWER</span>
              <div
                style={{
                  fontSize: '1.5rem',
                  fontWeight: 'bold',
                  letterSpacing: '2px',
                  backgroundColor: '#e0e7ff',
                  color: '#3730a3',
                  padding: '0.25rem 0.75rem',
                  borderRadius: 6,
                  display: 'inline-block',
                }}
              >
                {room.code}
              </div>
            </div>
          </div>

          <div style={{ display: 'flex', gap: '2rem', marginTop: '1rem', fontSize: '0.9rem' }}>
            <div>
              Anggota Aktif: <strong>{room.active_member_count || 0} / {room.max_members}</strong>
            </div>
            <div>
              Maks Pinjaman/Member: <strong>{room.max_active_loans_per_member}</strong>
            </div>
            <div>
              Izin Keluar: <strong>{room.leave_mode === 'approval' ? 'Wajib Disetujui' : 'Bebas Langsung'}</strong>
            </div>
          </div>
        </div>
      </div>

      {/* Tabs Menu */}
      <div style={{ display: 'flex', gap: '0.5rem', borderBottom: '2px solid #e2e8f0', marginBottom: '1.5rem' }}>
        {[
          { key: 'applications', label: 'Pengajuan Anggota' },
          { key: 'members', label: 'Anggota Aktif' },
          { key: 'leaves', label: 'Permintaan Keluar' },
          { key: 'items', label: 'Katalog Barang' },
          { key: 'loans', label: 'Daftar Pinjaman' },
          { key: 'settings', label: 'Pengaturan & Formulir' },
        ].map((t) => (
          <button
            key={t.key}
            type="button"
            onClick={() => handleTabChange(t.key)}
            style={{
              padding: '0.75rem 1.25rem',
              backgroundColor: activeTab === t.key ? '#2563eb' : 'transparent',
              color: activeTab === t.key ? '#fff' : '#334155',
              border: 'none',
              borderTopLeftRadius: 6,
              borderTopRightRadius: 6,
              fontWeight: activeTab === t.key ? 'bold' : 'normal',
              cursor: 'pointer',
            }}
          >
            {t.label}
          </button>
        ))}
      </div>

      {error && <p style={{ color: 'red' }}>{error}</p>}

      {/* ==================== TAB 1: PENGAJUAN ANGGOTA ==================== */}
      {activeTab === 'applications' && (
        <div>
          <h3>Pengajuan Bergabung Keanggotaan</h3>
          {applications.length === 0 ? (
            <p style={{ color: '#64748b' }}>Belum ada pengajuan bergabung yang menunggu keputusan.</p>
          ) : (
            <div style={{ display: 'flex', flexDirection: 'column', gap: '1rem' }}>
              {applications.map((app) => {
                let ans = {};
                try {
                  ans = JSON.parse(app.answers_json || '{}');
                } catch {
                  ans = {};
                }
                return (
                  <div key={app.id} style={{ border: '1px solid #cbd5e1', borderRadius: 8, padding: '1rem', backgroundColor: '#fff' }}>
                    <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '0.5rem' }}>
                      <div>
                        <strong>{app.borrower_name || app.borrower_email}</strong> ({app.borrower_email})
                        <span style={{ marginLeft: '1rem', color: '#64748b', fontSize: '0.85rem' }}>Diajukan: {app.created_at}</span>
                      </div>
                      <span
                        style={{
                          padding: '0.2rem 0.6rem',
                          borderRadius: 4,
                          fontSize: '0.8rem',
                          backgroundColor: app.status === 'pending' ? '#fef3c7' : app.status === 'approved' ? '#dcfce7' : '#fee2e2',
                          color: app.status === 'pending' ? '#92400e' : app.status === 'approved' ? '#166534' : '#991b1b',
                        }}
                      >
                        {app.status.toUpperCase()}
                      </span>
                    </div>

                    <div style={{ backgroundColor: '#f8fafc', padding: '0.75rem', borderRadius: 4, margin: '0.5rem 0', fontSize: '0.9rem' }}>
                      <strong>Jawaban Formulir:</strong>
                      <ul style={{ margin: '0.5rem 0 0 1.25rem', padding: 0 }}>
                        {Object.entries(ans).map(([k, v]) => (
                          <li key={k}>
                            <strong>{k}:</strong>{' '}
                            {typeof v === 'object' && v?.file_id ? (
                              <a href={`/api/v1/files/${v.file_id}`} target="_blank" rel="noreferrer" style={{ color: '#2563eb' }}>
                                📄 Unduh Berkas ({v.original_name})
                              </a>
                            ) : (
                              String(v)
                            )}
                          </li>
                        ))}
                      </ul>
                    </div>

                    {app.status === 'pending' && (
                      <div style={{ display: 'flex', gap: '0.75rem', marginTop: '0.75rem' }}>
                        <button
                          type="button"
                          onClick={() => handleApproveApp(app.id)}
                          style={{ padding: '0.4rem 1rem', backgroundColor: '#16a34a', color: '#fff', border: 'none', borderRadius: 4, cursor: 'pointer' }}
                        >
                          Setujui Anggota
                        </button>
                        <button
                          type="button"
                          onClick={() => setRejectingAppId(app.id)}
                          style={{ padding: '0.4rem 1rem', backgroundColor: '#dc2626', color: '#fff', border: 'none', borderRadius: 4, cursor: 'pointer' }}
                        >
                          Tolak
                        </button>
                      </div>
                    )}

                    {rejectingAppId === app.id && (
                      <div style={{ marginTop: '0.75rem', padding: '0.75rem', backgroundColor: '#fee2e2', borderRadius: 4 }}>
                        <label style={{ display: 'block', fontSize: '0.85rem', marginBottom: '0.25rem' }}>Alasan Penolakan:</label>
                        <input
                          type="text"
                          value={rejectNote}
                          placeholder="Contoh: Dokumen identitas buram / tidak valid"
                          onChange={(e) => setRejectNote(e.target.value)}
                          style={{ width: '100%', padding: '0.4rem', boxSizing: 'border-box', marginBottom: '0.5rem' }}
                        />
                        <div style={{ display: 'flex', gap: '0.5rem' }}>
                          <button
                            type="button"
                            onClick={() => handleRejectApp(app.id)}
                            style={{ padding: '0.3rem 0.8rem', backgroundColor: '#dc2626', color: '#fff', border: 'none', borderRadius: 4, cursor: 'pointer' }}
                          >
                            Konfirmasi Tolak
                          </button>
                          <button
                            type="button"
                            onClick={() => { setRejectingAppId(null); setRejectNote(''); }}
                            style={{ padding: '0.3rem 0.8rem', backgroundColor: '#9ca3af', color: '#fff', border: 'none', borderRadius: 4, cursor: 'pointer' }}
                          >
                            Batal
                          </button>
                        </div>
                      </div>
                    )}
                  </div>
                );
              })}
            </div>
          )}
        </div>
      )}

      {/* ==================== TAB 2: ANGGOTA AKTIF ==================== */}
      {activeTab === 'members' && (
        <div>
          <h3>Daftar Anggota Aktif ({members.length} Orang)</h3>
          {members.length === 0 ? (
            <p style={{ color: '#64748b' }}>Belum ada anggota aktif di ruang ini.</p>
          ) : (
            <table style={{ width: '100%', borderCollapse: 'collapse', textAlign: 'left', fontSize: '0.9rem' }}>
              <thead>
                <tr style={{ borderBottom: '2px solid #cbd5e1', backgroundColor: '#f1f5f9' }}>
                  <th style={{ padding: '0.5rem' }}>Nama</th>
                  <th style={{ padding: '0.5rem' }}>Email</th>
                  <th style={{ padding: '0.5rem' }}>Bergabung Sejak</th>
                  <th style={{ padding: '0.5rem' }}>Status</th>
                </tr>
              </thead>
              <tbody>
                {members.map((m) => (
                  <tr key={m.id} style={{ borderBottom: '1px solid #e2e8f0' }}>
                    <td style={{ padding: '0.5rem' }}>{m.borrower_name || '-'}</td>
                    <td style={{ padding: '0.5rem' }}>{m.borrower_email}</td>
                    <td style={{ padding: '0.5rem' }}>{m.joined_at}</td>
                    <td style={{ padding: '0.5rem' }}><span style={{ color: '#16a34a', fontWeight: 'bold' }}>AKTIF</span></td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </div>
      )}

      {/* ==================== TAB 3: PERMINTAAN KELUAR ==================== */}
      {activeTab === 'leaves' && (
        <div>
          <h3>Permintaan Keluar Anggota yang Menunggu Persetujuan</h3>
          {leaveRequests.length === 0 ? (
            <p style={{ color: '#64748b' }}>Tidak ada permintaan keluar yang tertunda.</p>
          ) : (
            <div style={{ display: 'flex', flexDirection: 'column', gap: '1rem' }}>
              {leaveRequests.map((lr) => (
                <div key={lr.id} style={{ border: '1px solid #cbd5e1', padding: '1rem', borderRadius: 8 }}>
                  <p style={{ margin: 0 }}><strong>{lr.borrower_email}</strong> meminta izin keluar dari ruang.</p>
                  <p style={{ margin: '0.5rem 0', color: '#475569', fontSize: '0.9rem' }}>Alasan: {lr.reason || 'Tidak ada alasan'}</p>
                  <div style={{ display: 'flex', gap: '0.5rem' }}>
                    <button
                      type="button"
                      onClick={() => handleReviewLeave(lr.id, true)}
                      style={{ padding: '0.4rem 1rem', backgroundColor: '#16a34a', color: '#fff', border: 'none', borderRadius: 4, cursor: 'pointer' }}
                    >
                      Izinkan Keluar
                    </button>
                    <button
                      type="button"
                      onClick={() => handleReviewLeave(lr.id, false)}
                      style={{ padding: '0.4rem 1rem', backgroundColor: '#dc2626', color: '#fff', border: 'none', borderRadius: 4, cursor: 'pointer' }}
                    >
                      Tolak Izin
                    </button>
                  </div>
                </div>
              ))}
            </div>
          )}
        </div>
      )}

      {/* ==================== TAB 4: KATALOG BARANG ==================== */}
      {activeTab === 'items' && (
        <div>
          <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
            <h3>Katalog Barang & Inventaris Ruang</h3>
          </div>

          {/* Form Tambah Barang */}
          <form onSubmit={handleAddItem} style={{ backgroundColor: '#f8fafc', padding: '1rem', borderRadius: 8, marginBottom: '1.5rem', border: '1px solid #e2e8f0' }}>
            <h4 style={{ margin: '0 0 0.75rem 0' }}>+ Tambah Barang Baru</h4>
            <div style={{ display: 'grid', gridTemplateColumns: '2fr 1fr 1fr', gap: '0.75rem', marginBottom: '0.75rem' }}>
              <div>
                <label style={{ display: 'block', fontSize: '0.85rem' }}>Nama Barang *</label>
                <input
                  type="text"
                  required
                  placeholder="Contoh: Proyektor Epson EB-X400"
                  value={itemForm.name}
                  onChange={(e) => setItemForm({ ...itemForm, name: e.target.value })}
                  style={{ width: '100%', padding: '0.4rem', boxSizing: 'border-box' }}
                />
              </div>
              <div>
                <label style={{ display: 'block', fontSize: '0.85rem' }}>Kode Barang *</label>
                <input
                  type="text"
                  required
                  placeholder="Contoh: PRJ-01"
                  value={itemForm.code}
                  onChange={(e) => setItemForm({ ...itemForm, code: e.target.value })}
                  style={{ width: '100%', padding: '0.4rem', boxSizing: 'border-box' }}
                />
              </div>
              <div>
                <label style={{ display: 'block', fontSize: '0.85rem' }}>Jumlah Unit *</label>
                <input
                  type="number"
                  min={1}
                  required
                  value={itemForm.unit_count}
                  onChange={(e) => setItemForm({ ...itemForm, unit_count: parseInt(e.target.value) || 1 })}
                  style={{ width: '100%', padding: '0.4rem', boxSizing: 'border-box' }}
                />
              </div>
            </div>
            <div style={{ marginBottom: '0.75rem' }}>
              <label style={{ display: 'block', fontSize: '0.85rem' }}>Deskripsi Barang</label>
              <input
                type="text"
                placeholder="Spesifikasi, perlengkapan bawaan, dll."
                value={itemForm.description}
                onChange={(e) => setItemForm({ ...itemForm, description: e.target.value })}
                style={{ width: '100%', padding: '0.4rem', boxSizing: 'border-box' }}
              />
            </div>
            <button
              type="submit"
              disabled={itemSubmitting}
              style={{ padding: '0.5rem 1.25rem', backgroundColor: '#2563eb', color: '#fff', border: 'none', borderRadius: 4, cursor: 'pointer' }}
            >
              {itemSubmitting ? 'Menyimpan...' : 'Tambah Barang'}
            </button>
          </form>

          {/* List Barang */}
          {items.length === 0 ? (
            <p style={{ color: '#64748b' }}>Belum ada barang di inventaris ruang.</p>
          ) : (
            <table style={{ width: '100%', borderCollapse: 'collapse', textAlign: 'left', fontSize: '0.9rem' }}>
              <thead>
                <tr style={{ borderBottom: '2px solid #cbd5e1', backgroundColor: '#f1f5f9' }}>
                  <th style={{ padding: '0.5rem' }}>Kode</th>
                  <th style={{ padding: '0.5rem' }}>Nama Barang</th>
                  <th style={{ padding: '0.5rem' }}>Deskripsi</th>
                  <th style={{ padding: '0.5rem' }}>Unit Tersedia / Total</th>
                </tr>
              </thead>
              <tbody>
                {items.map((it) => (
                  <tr key={it.id} style={{ borderBottom: '1px solid #e2e8f0' }}>
                    <td style={{ padding: '0.5rem', fontWeight: 'bold' }}>{it.code}</td>
                    <td style={{ padding: '0.5rem' }}>{it.name}</td>
                    <td style={{ padding: '0.5rem', color: '#64748b' }}>{it.description || '-'}</td>
                    <td style={{ padding: '0.5rem' }}>
                      <span style={{ fontWeight: 'bold', color: it.available_units > 0 ? '#16a34a' : '#dc2626' }}>
                        {it.available_units}
                      </span>{' '}
                      / {it.total_units} Unit
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </div>
      )}

      {/* ==================== TAB 5: DAFTAR PEMINJAMAN ==================== */}
      {activeTab === 'loans' && (
        <div>
          <h3>Manajemen Peminjaman Barang</h3>
          {loans.length === 0 ? (
            <p style={{ color: '#64748b' }}>Belum ada riwayat atau pengajuan peminjaman.</p>
          ) : (
            <table style={{ width: '100%', borderCollapse: 'collapse', textAlign: 'left', fontSize: '0.9rem' }}>
              <thead>
                <tr style={{ borderBottom: '2px solid #cbd5e1', backgroundColor: '#f1f5f9' }}>
                  <th style={{ padding: '0.5rem' }}>ID</th>
                  <th style={{ padding: '0.5rem' }}>Peminjam</th>
                  <th style={{ padding: '0.5rem' }}>Barang / Unit</th>
                  <th style={{ padding: '0.5rem' }}>Tujuan</th>
                  <th style={{ padding: '0.5rem' }}>Jadwal</th>
                  <th style={{ padding: '0.5rem' }}>Status</th>
                  <th style={{ padding: '0.5rem' }}>Aksi</th>
                </tr>
              </thead>
              <tbody>
                {loans.map((ln) => (
                  <tr key={ln.id} style={{ borderBottom: '1px solid #e2e8f0' }}>
                    <td style={{ padding: '0.5rem' }}>#{ln.id}</td>
                    <td style={{ padding: '0.5rem' }}>{ln.borrower_email}</td>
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
                    <td style={{ padding: '0.5rem' }}>
                      {ln.status === 'pending' && (
                        <div style={{ display: 'flex', gap: '0.25rem' }}>
                          <button
                            type="button"
                            onClick={() => handleTransitionLoan(ln.id, 'reject')}
                            style={{ padding: '0.2rem 0.5rem', backgroundColor: '#dc2626', color: '#fff', border: 'none', borderRadius: 4, fontSize: '0.8rem', cursor: 'pointer' }}
                          >
                            Tolak
                          </button>
                        </div>
                      )}
                      {ln.status === 'approved' && (
                        <button
                          type="button"
                          onClick={() => handleTransitionLoan(ln.id, 'handover')}
                          style={{ padding: '0.2rem 0.5rem', backgroundColor: '#2563eb', color: '#fff', border: 'none', borderRadius: 4, fontSize: '0.8rem', cursor: 'pointer' }}
                        >
                          Serahkan Barang
                        </button>
                      )}
                      {ln.status === 'handed_over' && (
                        <button
                          type="button"
                          onClick={() => handleTransitionLoan(ln.id, 'return')}
                          style={{ padding: '0.2rem 0.5rem', backgroundColor: '#16a34a', color: '#fff', border: 'none', borderRadius: 4, fontSize: '0.8rem', cursor: 'pointer' }}
                        >
                          Terima Kembali
                        </button>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </div>
      )}

      {/* ==================== TAB 6: PENGATURAN & FORMULIR DINAMIS ==================== */}
      {activeTab === 'settings' && (
        <div>
          <h3>Pengaturan Formulir Keanggotaan Dinamis</h3>
          <p style={{ color: '#64748b', fontSize: '0.9rem' }}>
            Atur field apa saja yang wajib diisi atau diunggah oleh calon peminjam ketika mengajukan bergabung ke ruang ini.
          </p>

          <div style={{ backgroundColor: '#f8fafc', padding: '1rem', borderRadius: 8, marginBottom: '1.5rem', border: '1px solid #e2e8f0' }}>
            <h4 style={{ margin: '0 0 0.5rem 0' }}>Field Pendaftaran Aktif:</h4>
            {formSchema.length === 0 ? (
              <p style={{ color: '#94a3b8' }}>Belum ada field formulir.</p>
            ) : (
              <ul style={{ margin: '0 0 1rem 1.25rem', padding: 0 }}>
                {formSchema.map((f, idx) => (
                  <li key={idx} style={{ marginBottom: '0.35rem' }}>
                    <strong>{f.label}</strong> (Key: <code>{f.key}</code>, Tipe: <code>{f.type}</code>, {f.required ? 'Wajib' : 'Opsional'}){' '}
                    <button
                      type="button"
                      onClick={() => handleRemoveField(idx)}
                      style={{ color: 'red', border: 'none', background: 'none', cursor: 'pointer' }}
                    >
                      [Hapus]
                    </button>
                  </li>
                ))}
              </ul>
            )}

            <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr 1fr auto auto', gap: '0.5rem', alignItems: 'end' }}>
              <div>
                <label style={{ display: 'block', fontSize: '0.8rem' }}>Key *</label>
                <input
                  type="text"
                  placeholder="ktp_scan"
                  value={newField.key}
                  onChange={(e) => setNewField({ ...newField, key: e.target.value })}
                  style={{ width: '100%', padding: '0.3rem', boxSizing: 'border-box' }}
                />
              </div>
              <div>
                <label style={{ display: 'block', fontSize: '0.8rem' }}>Label Pertanyaan *</label>
                <input
                  type="text"
                  placeholder="Pindaian KTP Asli"
                  value={newField.label}
                  onChange={(e) => setNewField({ ...newField, label: e.target.value })}
                  style={{ width: '100%', padding: '0.3rem', boxSizing: 'border-box' }}
                />
              </div>
              <div>
                <label style={{ display: 'block', fontSize: '0.8rem' }}>Tipe Input *</label>
                <select
                  value={newField.type}
                  onChange={(e) => setNewField({ ...newField, type: e.target.value })}
                  style={{ width: '100%', padding: '0.3rem' }}
                >
                  <option value="text">Teks Bebas</option>
                  <option value="number">Angka</option>
                  <option value="date">Tanggal</option>
                  <option value="file">Unggah Berkas (PDF/JPG/PNG)</option>
                </select>
              </div>
              <div>
                <label style={{ display: 'block', fontSize: '0.8rem' }}>Wajib?</label>
                <input
                  type="checkbox"
                  checked={newField.required}
                  onChange={(e) => setNewField({ ...newField, required: e.target.checked })}
                />
              </div>
              <button
                type="button"
                onClick={handleAddField}
                style={{ padding: '0.4rem 0.8rem', backgroundColor: '#475569', color: '#fff', border: 'none', borderRadius: 4, cursor: 'pointer' }}
              >
                + Tambah Field
              </button>
            </div>

            <div style={{ marginTop: '1.25rem' }}>
              <button
                type="button"
                onClick={handlePublishSchema}
                style={{ padding: '0.6rem 1.25rem', backgroundColor: '#16a34a', color: '#fff', border: 'none', borderRadius: 4, cursor: 'pointer', fontWeight: 'bold' }}
              >
                💾 Terbitkan Versi Formulir Baru
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
