import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom';
import { useAuth } from './hooks/useAuth';
import Navbar from './components/layout/Navbar';
import LoginPage from './pages/auth/LoginPage';
import RegisterPage from './pages/auth/RegisterPage';
import CompleteProfilePage from './pages/auth/CompleteProfilePage';
import ProfilePage from './pages/ProfilePage';
import VaultPage from './pages/VaultPage';
import ShareRequestsPage from './pages/ShareRequestsPage';
import SigningPage from './pages/SigningPage';
import ProviderDashboardPage from './pages/provider/ProviderDashboardPage';
import BorrowerDashboardPage from './pages/borrower/BorrowerDashboardPage';
import BorrowerRoomDetailPage from './pages/borrower/BorrowerRoomDetailPage';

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
          path="/vault"
          element={
            !user ? (
              <Navigate to="/login" replace />
            ) : !user.is_profile_complete ? (
              <Navigate to="/complete-profile" replace />
            ) : (
              <>
                <Navbar user={user} onLogout={logout} />
                <VaultPage />
              </>
            )
          }
        />
        <Route
          path="/shares"
          element={
            !user ? (
              <Navigate to="/login" replace />
            ) : !user.is_profile_complete ? (
              <Navigate to="/complete-profile" replace />
            ) : (
              <>
                <Navbar user={user} onLogout={logout} />
                <ShareRequestsPage />
              </>
            )
          }
        />
        <Route
          path="/signing"
          element={
            !user ? (
              <Navigate to="/login" replace />
            ) : !user.is_profile_complete ? (
              <Navigate to="/complete-profile" replace />
            ) : (
              <>
                <Navbar user={user} onLogout={logout} />
                <SigningPage />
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
              <>
                <Navbar user={user} onLogout={logout} />
                <ProviderDashboardPage />
              </>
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
              <>
                <Navbar user={user} onLogout={logout} />
                <BorrowerDashboardPage />
              </>
            )
          }
        />
        <Route
          path="/borrower/rooms/:roomId"
          element={
            !user ? (
              <Navigate to="/login" replace />
            ) : !user.is_profile_complete ? (
              <Navigate to="/complete-profile" replace />
            ) : user.role !== 'borrower' ? (
              <Navigate to="/provider/dashboard" replace />
            ) : (
              <>
                <Navbar user={user} onLogout={logout} />
                <BorrowerRoomDetailPage />
              </>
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
