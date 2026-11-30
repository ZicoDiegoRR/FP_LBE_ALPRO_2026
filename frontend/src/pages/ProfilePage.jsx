import { useEffect, useState } from 'react';
import { apiRequest } from '../services/api';

const API_BASE = import.meta.env.VITE_API_BASE_URL || '/api/v1';

export default function ProfilePage({ user }) {
  const [form, setForm] = useState({
    full_name: '',
    phone: '',
    identity_number: '',
    address: '',
    institution: '',
  });
  const [hasPhoto, setHasPhoto] = useState(false);
  const [photoVersion, setPhotoVersion] = useState(Date.now());
  const [selectedFile, setSelectedFile] = useState(null);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [uploading, setUploading] = useState(false);
  const [error, setError] = useState('');
  const [success, setSuccess] = useState('');

  useEffect(() => {
    let active = true;
    (async () => {
      try {
        const data = await apiRequest('/profile');
        if (!active) return;
        setForm({
          full_name: data.full_name || '',
          phone: data.phone || '',
          identity_number: data.identity_number || '',
          address: data.address || '',
          institution: data.institution || '',
        });
        setHasPhoto(Boolean(data.has_photo));
      } catch (err) {
        if (active) setError(err.message);
      } finally {
        if (active) setLoading(false);
      }
    })();
    return () => {
      active = false;
    };
  }, []);

  const handleChange = (key, value) => {
    setForm((prev) => ({ ...prev, [key]: value }));
  };

  const handleSaveProfile = async (e) => {
    e.preventDefault();
    setError('');
    setSuccess('');
    setSaving(true);
    try {
      await apiRequest('/profile', {
        method: 'PUT',
        body: JSON.stringify(form),
      });
      setSuccess('Profil berhasil diperbarui.');
    } catch (err) {
      setError(err.message);
    } finally {
      setSaving(false);
    }
  };

  const handleUploadPhoto = async (e) => {
    e.preventDefault();
    if (!selectedFile) return;
    setError('');
    setSuccess('');
    setUploading(true);
    try {
      const fd = new FormData();
      fd.append('photo', selectedFile);
      await apiRequest('/profile/photo', {
        method: 'POST',
        body: fd,
      });
      setHasPhoto(true);
      setPhotoVersion(Date.now());
      setSelectedFile(null);
      setSuccess('Foto profil berhasil diperbarui.');
    } catch (err) {
      setError(err.message);
    } finally {
      setUploading(false);
    }
  };

  if (loading) {
    return <p style={{ maxWidth: 600, margin: '2rem auto', fontFamily: 'sans-serif' }}>Memuat profil...</p>;
  }

  return (
    <div style={{ maxWidth: 600, margin: '0 auto 3rem', fontFamily: 'sans-serif', padding: '0 1rem' }}>
      <h2>Profil Pengguna</h2>
      <p>
        Email: <strong>{user?.email}</strong> | Peran:{' '}
        <strong>{user?.role === 'provider' ? 'Penyedia' : 'Peminjam'}</strong>
      </p>

      <div style={{ margin: '1.5rem 0', padding: '1rem', border: '1px solid #ddd', borderRadius: 6 }}>
        <h3>Foto Profil</h3>
        {hasPhoto ? (
          <img
            src={`${API_BASE}/profile/photo?v=${photoVersion}`}
            alt="Foto Profil"
            style={{ width: 120, height: 120, objectFit: 'cover', borderRadius: '50%', display: 'block', marginBottom: '0.75rem' }}
          />
        ) : (
          <p style={{ color: '#666' }}>Belum ada foto profil.</p>
        )}
        <form onSubmit={handleUploadPhoto} style={{ display: 'flex', gap: '0.5rem', alignItems: 'center' }}>
          <input
            type="file"
            accept=".jpg,.jpeg,.png"
            onChange={(e) => setSelectedFile(e.target.files?.[0] || null)}
          />
          <button type="submit" disabled={!selectedFile || uploading}>
            {uploading ? 'Mengunggah...' : 'Unggah Foto'}
          </button>
        </form>
        <small style={{ color: '#666' }}>Format: JPG atau PNG, maksimal 2 MB.</small>
      </div>

      <form onSubmit={handleSaveProfile}>
        <div style={{ marginBottom: '0.75rem' }}>
          <label>Nama Lengkap *</label>
          <input
            type="text"
            value={form.full_name}
            onChange={(e) => handleChange('full_name', e.target.value)}
            required
            style={{ width: '100%', padding: '0.5rem' }}
          />
        </div>
        <div style={{ marginBottom: '0.75rem' }}>
          <label>Nomor Telepon *</label>
          <input
            type="text"
            value={form.phone}
            onChange={(e) => handleChange('phone', e.target.value)}
            required
            style={{ width: '100%', padding: '0.5rem' }}
          />
        </div>
        <div style={{ marginBottom: '0.75rem' }}>
          <label>Nomor Identitas (NIM/NIP/KTP) *</label>
          <input
            type="text"
            value={form.identity_number}
            onChange={(e) => handleChange('identity_number', e.target.value)}
            required
            style={{ width: '100%', padding: '0.5rem' }}
          />
        </div>
        <div style={{ marginBottom: '0.75rem' }}>
          <label>Alamat</label>
          <input
            type="text"
            value={form.address}
            onChange={(e) => handleChange('address', e.target.value)}
            style={{ width: '100%', padding: '0.5rem' }}
          />
        </div>
        <div style={{ marginBottom: '0.75rem' }}>
          <label>Institusi / Unit</label>
          <input
            type="text"
            value={form.institution}
            onChange={(e) => handleChange('institution', e.target.value)}
            style={{ width: '100%', padding: '0.5rem' }}
          />
        </div>
        {error && <p style={{ color: 'red' }}>{error}</p>}
        {success && <p style={{ color: 'green' }}>{success}</p>}
        <button type="submit" disabled={saving}>
          {saving ? 'Menyimpan...' : 'Simpan Perubahan'}
        </button>
      </form>
    </div>
  );
}
