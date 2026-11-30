'use client';

import { useEffect, useState } from 'react';
import { Send, Inbox, KeyRound, Copy, Check, Unlock, ShieldOff, XCircle, CheckCircle2 } from 'lucide-react';
import { apiRequest, fetchProtectedBlob } from '@/lib/api';

interface ShareRequestItem {
  id: number;
  file_id: number;
  file?: {
    id: number;
    filename: string;
    data_type?: string;
    access_code?: string;
  };
  requester?: {
    id: number;
    username: string;
  };
  owner?: {
    id: number;
    username: string;
  };
  status: string;
  reason: string;
  encrypted_key_for_req?: string;
  created_at: string;
}

export default function OutOfBandSharePanel() {
  const [subTab, setSubTab] = useState<'request' | 'incoming' | 'outgoing'>('request');
  const [incoming, setIncoming] = useState<ShareRequestItem[]>([]);
  const [outgoing, setOutgoing] = useState<ShareRequestItem[]>([]);

  // Form Tahap 1
  const [accessCode, setAccessCode] = useState('');
  const [fileIdInput, setFileIdInput] = useState('');
  const [reason, setReason] = useState('');

  // Form Tahap 6A & 6B
  const [encryptedKeyInput, setEncryptedKeyInput] = useState('');
  const [symmetricKeyHex, setSymmetricKeyHex] = useState('');
  const [openFileTarget, setOpenFileTarget] = useState('');
  const [sharedTextResult, setSharedTextResult] = useState<string | null>(null);
  const [sharedImageUrl, setSharedImageUrl] = useState<string | null>(null);

  const [loading, setLoading] = useState(false);
  const [copiedKeyId, setCopiedKeyId] = useState<number | null>(null);
  const [msg, setMsg] = useState<{ type: 'success' | 'error'; text: string } | null>(null);

  const loadShareLists = async () => {
    try {
      const [incRes, outRes]: any = await Promise.all([
        apiRequest('/vault/share/incoming'),
        apiRequest('/vault/share/outgoing'),
      ]);
      setIncoming(incRes.requests || []);
      setOutgoing(outRes.requests || []);
    } catch {
      // Abaikan jika belum ada data
    }
  };

  useEffect(() => {
    loadShareLists();
  }, []);

  const handleRequestAccess = async (e: React.FormEvent) => {
    e.preventDefault();
    setLoading(true);
    setMsg(null);
    try {
      const payload: any = { reason };
      if (accessCode.trim()) {
        payload.access_code = accessCode.trim();
      } else if (fileIdInput.trim()) {
        payload.file_id = Number(fileIdInput.trim());
      }
      await apiRequest('/vault/share/request', {
        method: 'POST',
        body: JSON.stringify(payload),
      });
      setMsg({ type: 'success', text: 'Permohonan akses berhasil dikirim ke pemilik (dalam 1 room yang sama)!' });
      setAccessCode('');
      setFileIdInput('');
      setReason('');
      await loadShareLists();
    } catch (err: any) {
      setMsg({ type: 'error', text: err.message });
    } finally {
      setLoading(false);
    }
  };

  const handleOwnerAction = async (reqId: number, action: 'approve' | 'reject' | 'revoke') => {
    setLoading(true);
    setMsg(null);
    try {
      const res: any = await apiRequest(`/vault/share/requests/${reqId}/${action}`, { method: 'POST' });
      setMsg({ type: 'success', text: res.message || `Aksi ${action} berhasil!` });
      await loadShareLists();
    } catch (err: any) {
      setMsg({ type: 'error', text: err.message });
    } finally {
      setLoading(false);
    }
  };

  const handleCopyEncryptedKey = async (reqId: number, keyHex: string) => {
    await navigator.clipboard.writeText(keyHex);
    setCopiedKeyId(reqId);
    setTimeout(() => setCopiedKeyId(null), 2000);
  };

  const handleDecryptSharedKey = async (e: React.FormEvent) => {
    e.preventDefault();
    setLoading(true);
    setMsg(null);
    try {
      const res: any = await apiRequest('/vault/share/decrypt-key', {
        method: 'POST',
        body: JSON.stringify({ encrypted_key_hex: encryptedKeyInput.trim() }),
      });
      setSymmetricKeyHex(res.symmetric_key_hex || '');
      setMsg({ type: 'success', text: 'Tahap 6A berhasil! Symmetric Key asli siap digunakan pada Tahap 6B.' });
    } catch (err: any) {
      setMsg({ type: 'error', text: err.message });
    } finally {
      setLoading(false);
    }
  };

  const handleAccessSharedData = async (e: React.FormEvent) => {
    e.preventDefault();
    setLoading(true);
    setMsg(null);
    setSharedTextResult(null);
    if (sharedImageUrl) {
      window.URL.revokeObjectURL(sharedImageUrl);
      setSharedImageUrl(null);
    }

    try {
      const target = openFileTarget.trim();
      const payload: any = { symmetric_key_hex: symmetricKeyHex.trim() };
      if (/^VLT-/i.test(target)) {
        payload.access_code = target;
      } else {
        payload.file_id = Number(target);
      }

      const { blob, filename, contentType } = await fetchProtectedBlob(
        '/vault/share/access',
        {
          method: 'POST',
          body: JSON.stringify(payload),
        },
        'shared_data'
      );

      if (contentType.includes('application/json')) {
        const json = JSON.parse(await blob.text());
        setSharedTextResult(json.content || '');
        setMsg({ type: 'success', text: `Data teks "${json.filename}" berhasil didekripsi!` });
      } else if (contentType.startsWith('image/')) {
        setSharedImageUrl(window.URL.createObjectURL(blob));
        setMsg({ type: 'success', text: 'Gambar privat berhasil didekripsi!' });
      } else {
        const url = window.URL.createObjectURL(blob);
        const a = document.createElement('a');
        a.href = url;
        a.download = filename;
        document.body.appendChild(a);
        a.click();
        a.remove();
        window.URL.revokeObjectURL(url);
        setMsg({ type: 'success', text: `Dokumen "${filename}" berhasil didekripsi & diunduh!` });
      }
    } catch (err: any) {
      setMsg({ type: 'error', text: err.message });
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="bg-white border border-slate-200 rounded-2xl shadow-sm p-6 space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-slate-100 pb-4">
        <div>
          <h3 className="font-bold text-slate-900 text-sm">Berbagi Data Privat Out-of-Band (RSA-OAEP + AES-256)</h3>
          <p className="text-xs text-slate-500 mt-0.5">
            Hanya berlaku untuk sesama anggota <strong>APPROVED</strong> dalam 1 room/organisasi.
          </p>
        </div>
        <div className="flex gap-1.5 bg-slate-100 p-1 rounded-xl text-xs">
          <button
            type="button"
            onClick={() => setSubTab('request')}
            className={`px-3 py-1.5 rounded-lg font-semibold flex items-center gap-1.5 ${
              subTab === 'request' ? 'bg-white text-slate-900 shadow-sm' : 'text-slate-600'
            }`}
          >
            <Send className="w-3.5 h-3.5" /> Minta Akses
          </button>
          <button
            type="button"
            onClick={() => setSubTab('incoming')}
            className={`px-3 py-1.5 rounded-lg font-semibold flex items-center gap-1.5 ${
              subTab === 'incoming' ? 'bg-white text-slate-900 shadow-sm' : 'text-slate-600'
            }`}
          >
            <Inbox className="w-3.5 h-3.5" /> Masuk ({incoming.length})
          </button>
          <button
            type="button"
            onClick={() => setSubTab('outgoing')}
            className={`px-3 py-1.5 rounded-lg font-semibold flex items-center gap-1.5 ${
              subTab === 'outgoing' ? 'bg-white text-slate-900 shadow-sm' : 'text-slate-600'
            }`}
          >
            <KeyRound className="w-3.5 h-3.5" /> Keluar &amp; Buka Data ({outgoing.length})
          </button>
        </div>
      </div>

      {msg && (
        <div
          className={`p-3 rounded-xl border text-xs font-medium ${
            msg.type === 'success'
              ? 'bg-emerald-50 border-emerald-200 text-emerald-800'
              : 'bg-red-50 border-red-200 text-red-700'
          }`}
        >
          {msg.text}
        </div>
      )}

      {/* SUB-TAB 1: MINTA AKSES */}
      {subTab === 'request' && (
        <form onSubmit={handleRequestAccess} className="space-y-3 text-xs max-w-xl">
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <div>
              <label className="block font-semibold text-slate-700 mb-1">Kode Akses (Disarankan)</label>
              <input
                type="text"
                value={accessCode}
                onChange={(e) => setAccessCode(e.target.value)}
                placeholder="cth: VLT-A1B2C3"
                className="w-full px-3 py-2 border border-slate-300 rounded-xl font-mono uppercase"
              />
            </div>
            <div>
              <label className="block font-semibold text-slate-700 mb-1">Atau File ID</label>
              <input
                type="number"
                value={fileIdInput}
                onChange={(e) => setFileIdInput(e.target.value)}
                placeholder="cth: 1"
                className="w-full px-3 py-2 border border-slate-300 rounded-xl"
              />
            </div>
          </div>
          <div>
            <label className="block font-semibold text-slate-700 mb-1">Alasan Permohonan</label>
            <input
              type="text"
              required
              value={reason}
              onChange={(e) => setReason(e.target.value)}
              placeholder="Jelaskan keperluan Anda mengakses data privat ini"
              className="w-full px-3 py-2 border border-slate-300 rounded-xl"
            />
          </div>
          <button
            type="submit"
            disabled={loading}
            className="px-5 py-2.5 bg-emerald-600 hover:bg-emerald-700 text-white rounded-xl font-bold"
          >
            {loading ? 'Mengirim...' : 'Kirim Permohonan Akses'}
          </button>
        </form>
      )}

      {/* SUB-TAB 2: PERMINTAAN MASUK (OWNER) */}
      {subTab === 'incoming' && (
        <div className="space-y-3 text-xs">
          {incoming.length === 0 ? (
            <p className="text-slate-400 py-6 text-center">Belum ada permintaan akses masuk.</p>
          ) : (
            incoming.map((req) => (
              <div key={req.id} className="p-4 border border-slate-200 rounded-xl space-y-2 bg-slate-50/50">
                <div className="flex flex-wrap justify-between items-center gap-2">
                  <div>
                    <span className="font-bold text-slate-900">{req.requester?.username}</span>
                    <span className="text-slate-500"> meminta akses ke </span>
                    <span className="font-semibold text-emerald-700">{req.file?.filename}</span>
                    {req.file?.access_code && (
                      <span className="ml-2 font-mono text-[10px] bg-slate-200 px-1.5 py-0.5 rounded">
                        {req.file.access_code}
                      </span>
                    )}
                  </div>
                  <span className="px-2.5 py-0.5 rounded-full font-bold bg-slate-200 text-slate-800 text-[11px]">
                    {req.status}
                  </span>
                </div>
                <p className="text-slate-600">Alasan: {req.reason}</p>

                <div className="flex flex-wrap gap-2 pt-1">
                  {req.status === 'PENDING' && (
                    <>
                      <button
                        type="button"
                        disabled={loading}
                        onClick={() => handleOwnerAction(req.id, 'approve')}
                        className="px-3 py-1.5 bg-emerald-600 hover:bg-emerald-700 text-white rounded-lg font-bold inline-flex items-center gap-1"
                      >
                        <CheckCircle2 className="w-3.5 h-3.5" /> Setujui
                      </button>
                      <button
                        type="button"
                        disabled={loading}
                        onClick={() => handleOwnerAction(req.id, 'reject')}
                        className="px-3 py-1.5 bg-red-600 hover:bg-red-700 text-white rounded-lg font-bold inline-flex items-center gap-1"
                      >
                        <XCircle className="w-3.5 h-3.5" /> Tolak
                      </button>
                    </>
                  )}
                  {req.status === 'APPROVED' && (
                    <button
                      type="button"
                      disabled={loading}
                      onClick={() => handleOwnerAction(req.id, 'revoke')}
                      className="px-3 py-1.5 bg-amber-600 hover:bg-amber-700 text-white rounded-lg font-bold inline-flex items-center gap-1"
                    >
                      <ShieldOff className="w-3.5 h-3.5" /> Cabut Akses (Revoke)
                    </button>
                  )}
                </div>

                {req.status === 'APPROVED' && req.encrypted_key_for_req && (
                  <div className="mt-2 p-3 bg-emerald-50 border border-emerald-200 rounded-lg space-y-1.5">
                    <div className="flex items-center justify-between">
                      <span className="font-bold text-emerald-900">Encrypted Symmetric Key (Kirim via WA/Email):</span>
                      <button
                        type="button"
                        onClick={() => handleCopyEncryptedKey(req.id, req.encrypted_key_for_req!)}
                        className="px-2.5 py-1 bg-emerald-600 text-white rounded font-semibold inline-flex items-center gap-1"
                      >
                        {copiedKeyId === req.id ? <Check className="w-3 h-3" /> : <Copy className="w-3 h-3" />}
                        {copiedKeyId === req.id ? 'Tersalin!' : 'Salin untuk WA/Email'}
                      </button>
                    </div>
                    <p className="font-mono text-[10px] break-all text-emerald-800 bg-white p-2 rounded border border-emerald-100">
                      {req.encrypted_key_for_req}
                    </p>
                  </div>
                )}
              </div>
            ))
          )}
        </div>
      )}

      {/* SUB-TAB 3: PERMINTAAN KELUAR & BUKA DATA (TAHAP 6A & 6B) */}
      {subTab === 'outgoing' && (
        <div className="space-y-6 text-xs">
          <div className="space-y-2">
            <h4 className="font-bold text-slate-800">Status Permohonan Anda</h4>
            {outgoing.length === 0 ? (
              <p className="text-slate-400">Belum ada permohonan keluar.</p>
            ) : (
              <div className="divide-y border rounded-xl">
                {outgoing.map((req) => (
                  <div key={req.id} className="p-3 flex flex-wrap justify-between items-center gap-2">
                    <div>
                      <span className="font-semibold text-slate-900">{req.file?.filename}</span>
                      <span className="text-slate-500"> (ID: {req.file_id}</span>
                      {req.file?.access_code && <span className="text-slate-500"> / {req.file.access_code}</span>}
                      <span className="text-slate-500">) — Pemilik: {req.owner?.username}</span>
                    </div>
                    <span className="px-2.5 py-0.5 rounded-full font-bold bg-slate-100 text-slate-800 text-[11px]">
                      {req.status}
                    </span>
                  </div>
                ))}
              </div>
            )}
          </div>

          <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
            {/* Tahap 6A */}
            <form onSubmit={handleDecryptSharedKey} className="p-4 bg-slate-50 border border-slate-200 rounded-xl space-y-3">
              <h4 className="font-bold text-slate-900">Tahap 6A — Dekripsi Kunci dari WA/Email</h4>
              <textarea
                rows={3}
                required
                value={encryptedKeyInput}
                onChange={(e) => setEncryptedKeyInput(e.target.value)}
                placeholder="Tempel Encrypted Symmetric Key (hex) yang dikirim pemilik..."
                className="w-full p-2.5 bg-white border border-slate-300 rounded-lg font-mono text-[11px]"
              />
              <button
                type="submit"
                disabled={loading}
                className="w-full py-2 bg-slate-900 hover:bg-slate-800 text-white rounded-lg font-bold"
              >
                Dekripsi dengan Private Key Saya
              </button>
              {symmetricKeyHex && (
                <div className="p-2.5 bg-emerald-50 border border-emerald-200 rounded-lg">
                  <span className="font-bold text-emerald-900 block mb-1">Symmetric Key (AES-256 Hex):</span>
                  <code className="font-mono text-[11px] break-all text-emerald-800">{symmetricKeyHex}</code>
                </div>
              )}
            </form>

            {/* Tahap 6B */}
            <form onSubmit={handleAccessSharedData} className="p-4 bg-slate-50 border border-slate-200 rounded-xl space-y-3">
              <h4 className="font-bold text-slate-900">Tahap 6B — Buka Data Privat</h4>
              <input
                type="text"
                required
                value={openFileTarget}
                onChange={(e) => setOpenFileTarget(e.target.value)}
                placeholder="Masukkan File ID (cth: 1) atau Kode Akses (VLT-...)"
                className="w-full px-3 py-2 bg-white border border-slate-300 rounded-lg"
              />
              <input
                type="text"
                required
                value={symmetricKeyHex}
                onChange={(e) => setSymmetricKeyHex(e.target.value)}
                placeholder="Masukkan Symmetric Key Hex (64 karakter)"
                className="w-full px-3 py-2 bg-white border border-slate-300 rounded-lg font-mono text-[11px]"
              />
              <button
                type="submit"
                disabled={loading}
                className="w-full py-2 bg-emerald-600 hover:bg-emerald-700 text-white rounded-lg font-bold inline-flex items-center justify-center gap-1.5"
              >
                <Unlock className="w-3.5 h-3.5" /> Buka Data Privat
              </button>
            </form>
          </div>

          {sharedTextResult !== null && (
            <div className="p-4 bg-emerald-50 border border-emerald-200 rounded-xl space-y-1">
              <h4 className="font-bold text-emerald-900">Konten Teks Terdekripsi:</h4>
              <pre className="whitespace-pre-wrap text-xs text-slate-800 bg-white p-3 rounded-lg border">
                {sharedTextResult}
              </pre>
            </div>
          )}

          {sharedImageUrl && (
            <div className="p-4 bg-emerald-50 border border-emerald-200 rounded-xl space-y-2">
              <h4 className="font-bold text-emerald-900">Pratinjau Gambar Terdekripsi:</h4>
              <img src={sharedImageUrl} alt="Shared private image" className="max-h-80 rounded-lg border bg-white" />
            </div>
          )}
        </div>
      )}
    </div>
  );
}
