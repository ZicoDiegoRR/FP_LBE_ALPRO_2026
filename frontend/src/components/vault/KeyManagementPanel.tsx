'use client';

import { useEffect, useState } from 'react';
import { Key, Copy, Check, ShieldCheck, Fingerprint, RefreshCw } from 'lucide-react';
import { apiRequest } from '@/lib/api';

interface KeyStatusResponse {
  user_id: number;
  has_key: boolean;
  public_key: string;
}

interface KeyManagementPanelProps {
  refreshTrigger?: number;
}

export default function KeyManagementPanel({ refreshTrigger = 0 }: KeyManagementPanelProps) {
  const [hasKey, setHasKey] = useState(false);
  const [userId, setUserId] = useState<number | null>(null);
  const [publicKey, setPublicKey] = useState('');
  const [loading, setLoading] = useState(true);
  const [generating, setGenerating] = useState(false);
  const [copied, setCopied] = useState(false);
  const [error, setError] = useState('');

  const loadKeyStatus = async () => {
    setLoading(true);
    setError('');
    try {
      const res = await apiRequest<KeyStatusResponse>('/vault/keys/my');
      setHasKey(res.has_key);
      setUserId(res.user_id);
      setPublicKey(res.public_key || '');
    } catch (err: any) {
      setError(err.message || 'Gagal memeriksa status kunci RSA');
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    loadKeyStatus();
  }, [refreshTrigger]);

  const handleGenerate = async () => {
    setGenerating(true);
    setError('');
    try {
      const res: any = await apiRequest('/vault/keys/generate', { method: 'POST' });
      setHasKey(true);
      setPublicKey(res.public_key || '');
      await loadKeyStatus();
    } catch (err: any) {
      setError(err.message || 'Gagal membuat pasangan kunci RSA');
    } finally {
      setGenerating(false);
    }
  };

  const handleCopyPublicKey = async () => {
    if (!publicKey) return;
    await navigator.clipboard.writeText(publicKey);
    setCopied(true);
    setTimeout(() => setCopied(false), 2000);
  };

  return (
    <div className="bg-slate-900 border border-slate-800 rounded-2xl p-6 sm:p-8 text-white shadow-xl space-y-5">
      <div className="flex flex-col sm:flex-row justify-between items-start sm:items-center gap-4">
        <div>
          <div className="inline-flex items-center gap-2 px-3 py-1 bg-emerald-500/10 text-emerald-400 rounded-full text-xs font-semibold mb-3 border border-emerald-500/20">
            <Fingerprint className="w-3.5 h-3.5" /> Asymmetric RSA-2048 &amp; KEK Encrypted at-Rest
          </div>
          <h2 className="text-2xl font-bold tracking-tight">Brankas Kriptografi Pribadi</h2>
          <p className="text-xs text-slate-400 mt-1 max-w-2xl">
            Amankan data privat (teks/profil, gambar, dokumen), bubuhkan tanda tangan digital PDF tertanam, dan bagikan kunci secara aman via RSA-OAEP.
          </p>
        </div>

        <div className="flex items-center gap-2">
          <button
            type="button"
            onClick={loadKeyStatus}
            disabled={loading}
            className="px-3 py-2 bg-slate-800 hover:bg-slate-700 text-slate-200 rounded-xl text-xs font-semibold flex items-center gap-1.5 border border-slate-700"
          >
            <RefreshCw className={`w-3.5 h-3.5 ${loading ? 'animate-spin' : ''}`} /> Refresh
          </button>
          {!hasKey && (
            <button
              type="button"
              onClick={handleGenerate}
              disabled={generating || loading}
              className="px-5 py-2.5 bg-emerald-600 hover:bg-emerald-500 disabled:bg-emerald-800 text-white font-semibold rounded-xl text-xs transition-all shadow-lg shadow-emerald-600/30 flex items-center gap-2"
            >
              <Key className="w-4 h-4" />
              {generating ? 'Membuat Kunci...' : 'Generate Pasangan Kunci RSA'}
            </button>
          )}
        </div>
      </div>

      {error && (
        <div className="p-3 bg-red-950/60 border border-red-800 rounded-xl text-xs text-red-200">
          {error}
        </div>
      )}

      {!loading && hasKey && (
        <div className="bg-slate-800/80 border border-slate-700 rounded-xl p-4 space-y-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2 text-xs">
              <ShieldCheck className="w-4 h-4 text-emerald-400" />
              <span className="font-semibold text-emerald-300">Kunci RSA-2048 Aktif</span>
              {userId && (
                <span className="px-2 py-0.5 bg-slate-900 border border-slate-700 rounded font-mono text-[11px] text-slate-300">
                  User ID: {userId}
                </span>
              )}
            </div>
            <button
              type="button"
              onClick={handleCopyPublicKey}
              className="px-3 py-1.5 bg-emerald-600 hover:bg-emerald-500 text-white rounded-lg text-xs font-semibold flex items-center gap-1.5"
            >
              {copied ? <Check className="w-3.5 h-3.5" /> : <Copy className="w-3.5 h-3.5" />}
              {copied ? 'Tersalin!' : 'Salin Public Key'}
            </button>
          </div>

          <textarea
            readOnly
            rows={4}
            value={publicKey}
            className="w-full p-3 bg-slate-950 border border-slate-700 rounded-lg font-mono text-[11px] text-emerald-200 focus:outline-none"
          />

          <p className="text-[11px] text-slate-400">
            Catatan keamanan: <span className="text-slate-200 font-medium">Private Key RSA</span> Anda disimpan terenkripsi AES-256-GCM (Master Key / KEK) di server dan tidak pernah dikirim keluar ke browser.
          </p>
        </div>
      )}

      {!loading && !hasKey && (
        <div className="p-4 bg-amber-950/40 border border-amber-800/60 rounded-xl text-xs text-amber-200">
          Anda belum memiliki pasangan kunci RSA. Klik <strong>Generate Pasangan Kunci RSA</strong> untuk mengaktifkan fitur tanda tangan digital dan berbagi berkas terenkripsi.
        </div>
      )}
    </div>
  );
}
