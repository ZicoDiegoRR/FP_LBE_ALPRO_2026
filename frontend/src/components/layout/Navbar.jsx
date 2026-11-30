import { Link } from 'react-router-dom';

export default function Navbar({ user, onLogout }) {
  const dashboardPath = user?.role === 'provider' ? '/provider/dashboard' : '/borrower/dashboard';

  return (
    <header
      style={{
        display: 'flex',
        justifyContent: 'space-between',
        alignItems: 'center',
        padding: '0.75rem 1.5rem',
        borderBottom: '1px solid #ddd',
        marginBottom: '1.5rem',
        fontFamily: 'sans-serif',
      }}
    >
      <div style={{ display: 'flex', gap: '1.25rem', alignItems: 'center' }}>
        <strong>PMO</strong>
        <Link to={dashboardPath}>Dashboard</Link>
        <Link to="/vault">Brankas Dokumen</Link>
        <Link to="/shares">Berbagi Privat</Link>
        <Link to="/signing">Tanda Tangan PDF</Link>
        <Link to="/profile">Profil</Link>
      </div>
      <div style={{ display: 'flex', gap: '1rem', alignItems: 'center' }}>
        <span>
          {user?.email} ({user?.role === 'provider' ? 'Penyedia' : 'Peminjam'})
        </span>
        <button type="button" onClick={onLogout}>
          Keluar
        </button>
      </div>
    </header>
  );
}
