import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom';
import { useAuth } from './hooks/useAuth';
import Navbar from './components/layout/Navbar';
import LoginPage from './pages/auth/LoginPage';
import RegisterPage from './pages/auth/RegisterPage';
import CompleteProfilePage from './pages/auth/CompleteProfilePage';
import ProfilePage from './pages/ProfilePage';

function DashboardPlaceholder({ title, user, onLogout }) {
  return (
    <>
      <Navbar user={user} onLogout={onLogout} />
      <div style={{ maxWidth: 720, margin: '0 auto', fontFamily: 'sans-serif', padding: '0 1rem' }}>
        <h1>{title}</h1>
        <p>Masuk sebagai: <strong>{user.email}</strong> ({user.role === 'provider' ? 'Penyedia' : 'Peminjam'})</p>
        <p>Gunakan menu <strong>Profil</strong> di atas untuk melihat atau mengubah data diri dan foto profil Anda.</p>
      </div>
    </>
  );
}

export default function App() {
  const { user, setUser, loading, refreshMe, logout } = useAuth();

  if (loading) {
    return <p style={{ textAlign: 'center', marginTop: '3rem' }}>Memuat sesi...</p>;
  }

  return (
    <BrowserRouter>
      <Routes>
        <Route path="/login" element={<LoginPage onLoginSuccess={setUser} />} />
        <Route path="/register" element={<RegisterPage />} />
        <Route
          path="/complete-profile"
          element={
            user ? (
              <CompleteProfilePage user={user} onProfileCompleted={refreshMe} />
            ) : (
              <Navigate to="/login" replace />
            )
          }
        />
        <Route
          path="/profile"
          element={
            !user ? (
              <Navigate to="/login" replace />
            ) : !user.is_profile_complete ? (
              <Navigate to="/complete-profile" replace />
            ) : (
              <>
                <Navbar user={user} onLogout={logout} />
                <ProfilePage user={user} />
              </>
            )
          }
        />
        <Route
          path="/provider/dashboard"
          element={
            !user ? (
              <Navigate to="/login" replace />
            ) : !user.is_profile_complete ? (
              <Navigate to="/complete-profile" replace />
            ) : user.role !== 'provider' ? (
              <Navigate to="/borrower/dashboard" replace />
            ) : (
              <DashboardPlaceholder title="Dashboard Penyedia PMO" user={user} onLogout={logout} />
            )
          }
        />
        <Route
          path="/borrower/dashboard"
          element={
            !user ? (
              <Navigate to="/login" replace />
            ) : !user.is_profile_complete ? (
              <Navigate to="/complete-profile" replace />
            ) : user.role !== 'borrower' ? (
              <Navigate to="/provider/dashboard" replace />
            ) : (
              <DashboardPlaceholder title="Dashboard Peminjam PMO" user={user} onLogout={logout} />
            )
          }
        />
        <Route
          path="*"
          element={
            <Navigate
              to={
                !user
                  ? '/login'
                  : !user.is_profile_complete
                  ? '/complete-profile'
                  : user.role === 'provider'
                  ? '/provider/dashboard'
                  : '/borrower/dashboard'
              }
              replace
            />
          }
        />
      </Routes>
    </BrowserRouter>
  );
}
