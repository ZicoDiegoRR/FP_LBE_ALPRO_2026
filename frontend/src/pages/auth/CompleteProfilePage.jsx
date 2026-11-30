import { useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { apiRequest } from '../../services/api';

export default function CompleteProfilePage({ user, onProfileCompleted }) {
  const navigate = useNavigate();
  const [form, setForm] = useState({
    full_name: '',
    phone: '',
    identity_number: '',
    address: '',
    institution: '',
  });
  const [photoFile, setPhotoFile] = useState(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');

  const handleChange = (key, value) => {
    setForm((prev) => ({ ...prev, [key]: value }));
  };

  const handleSubmit = async (e) => {
    e.preventDefault();
    setError('');
    if (!photoFile) {
      setError('Foto profil wajib diunggah sebelum mengakses dashboard.');
      return;
    }
    setLoading(true);
    try {
      await apiRequest('/profile', {
        method: 'PUT',
        body: JSON.stringify(form),
      });
      const fd = new FormData();
      fd.append('photo', photoFile);
      await apiRequest('/profile/photo', {
        method: 'POST',
        body: fd,
      });
      await onProfileCompleted();
      navigate(user?.role === 'provider' ? '/provider/dashboard' : '/borrower/dashboard');
    } catch (err) {
      setError(err.message);
    } finally {
      setLoading(false);
    }
  };

  return (
    <div style={{ maxWidth: 480, margin: '3rem auto', fontFamily: 'sans-serif' }}>
      <h2>Lengkapi Profil</h2>
      <p>Profil wajib dilengkapi sebelum mengakses dashboard PMO.</p>
      <form onSubmit={handleSubmit}>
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
        <div style={{ marginBottom: '0.75rem' }}>
          <label>Foto Profil * (JPG/PNG maks. 2 MB)</label>
          <input
            type="file"
            accept=".jpg,.jpeg,.png"
            onChange={(e) => setPhotoFile(e.target.files?.[0] || null)}
            required
            style={{ width: '100%', padding: '0.25rem 0' }}
          />
        </div>
        {error && <p style={{ color: 'red' }}>{error}</p>}
        <button type="submit" disabled={loading}>
          {loading ? 'Menyimpan...' : 'Simpan Profil'}
        </button>
      </form>
    </div>
  );
}
