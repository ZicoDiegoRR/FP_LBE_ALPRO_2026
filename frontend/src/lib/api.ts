const API_URL = process.env.NEXT_PUBLIC_API_URL || 'http://localhost:8080/api/v1';

// Token Management di LocalStorage
export const getStoredToken = (): string | null => {
  if (typeof window === 'undefined') return null;
  return localStorage.getItem('pmo_token');
};

export const setStoredToken = (token: string): void => {
  if (typeof window !== 'undefined') {
    localStorage.setItem('pmo_token', token);
  }
};

export const clearStoredToken = (): void => {
  if (typeof window !== 'undefined') {
    localStorage.removeItem('pmo_token');
    localStorage.removeItem('pmo_user');
  }
};

// Generic Fetch Wrapper dengan Interceptor Token Otomatis
export async function apiRequest<T>(
  endpoint: string,
  options: RequestInit = {}
): Promise<T> {
  const token = getStoredToken();
  const headers = new Headers(options.headers || {});

  // Sisipkan Authorization Header jika token ada
  if (token) {
    headers.set('Authorization', `Bearer ${token}`);
  }

  // Jangan set 'Content-Type': 'application/json' jika body adalah FormData (upload file)
  if (!(options.body instanceof FormData) && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json');
  }

  const response = await fetch(`${API_URL}${endpoint}`, {
    cache: 'no-store',
    ...options,
    headers,
  });

  // Jika token kadaluarsa (HTTP 401), bersihkan storage
  if (response.status === 401) {
    clearStoredToken();
    if (typeof window !== 'undefined' && !window.location.pathname.includes('/login')) {
      window.location.href = '/login';
    }
  }

  const data = await response.json().catch(() => ({}));

  if (!response.ok) {
    const errorMsg = data.error || data.details || 'Terjadi kesalahan pada server';
    throw new Error(errorMsg);
  }

  return data as T;
}

// Helper untuk mengambil blob terproteksi JWT (untuk pratinjau gambar atau unduhan)
export async function fetchProtectedBlob(
  endpoint: string,
  options: RequestInit = {},
  fallbackFilename = 'document'
): Promise<{ blob: Blob; filename: string; contentType: string }> {
  const token = getStoredToken();
  const headers = new Headers(options.headers || {});
  if (token) {
    headers.set('Authorization', `Bearer ${token}`);
  }
  if (!(options.body instanceof FormData) && options.body && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json');
  }

  const response = await fetch(`${API_URL}${endpoint}`, {
    ...options,
    method: options.method || 'GET',
    headers,
  });

  if (response.status === 401) {
    clearStoredToken();
    if (typeof window !== 'undefined' && !window.location.pathname.includes('/login')) {
      window.location.href = '/login';
    }
    throw new Error('Sesi berakhir, silakan login kembali');
  }

  if (!response.ok) {
    const data = await response.json().catch(() => ({}));
    throw new Error(data.error || 'Gagal mengambil berkas terproteksi');
  }

  const disposition = response.headers.get('Content-Disposition') || '';
  const match = disposition.match(/filename="?([^"]+)"?/i);
  const filename = match?.[1] || fallbackFilename;
  const contentType = response.headers.get('Content-Type') || 'application/octet-stream';
  const blob = await response.blob();

  return { blob, filename, contentType };
}

// Helper untuk mengunduh berkas terproteksi JWT (dekripsi on-the-fly dari backend)
export async function downloadProtectedFile(
  endpoint: string,
  fallbackFilename = 'document'
): Promise<void> {
  const { blob, filename } = await fetchProtectedBlob(endpoint, { method: 'GET' }, fallbackFilename);
  const url = window.URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  a.remove();
  window.URL.revokeObjectURL(url);
}