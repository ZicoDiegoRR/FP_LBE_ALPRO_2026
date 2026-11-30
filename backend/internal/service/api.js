const API_BASE = import.meta.env.VITE_API_BASE_URL || '/api/v1';

export async function apiRequest(path, options = {}) {
  const isFormData = options.body instanceof FormData;
  const headers = isFormData
    ? { ...(options.headers || {}) }
    : { 'Content-Type': 'application/json', ...(options.headers || {}) };

  const res = await fetch(`${API_BASE}${path}`, {
    ...options,
    headers,
    credentials: 'include', // Wajib untuk mengirim cookie HttpOnly
  });

  const payload = await res.json().catch(() => null);
  if (!res.ok) {
    const err = new Error(payload?.error?.message || 'Terjadi kesalahan pada server');
    err.code = payload?.error?.code || 'UNKNOWN_ERROR';
    err.status = res.status;
    throw err;
  }
  return payload?.data;
}