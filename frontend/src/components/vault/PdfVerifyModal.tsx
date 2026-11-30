'use client';

import { useState } from 'react';
import { X, FileCheck2, ShieldAlert, Upload } from 'lucide-react';
import { apiRequest } from '@/lib/api';

interface PdfVerifyModalProps {
  isOpen: boolean;
  onClose: () => void;
}

interface VerifyResult {
  valid: boolean;
  status: string;
  signer?: string;
  signed_at?: string;
  file_hash?: string;
  embedded_verified?: boolean;
  message: string;
}

export default function PdfVerifyModal({ isOpen, onClose }: PdfVerifyModalProps) {
  const [pdfFile, setPdfFile] = useState<File | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [result, setResult] = useState<VerifyResult | null>(null);

  if (!isOpen) return null;

  const handleVerify = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!pdfFile) return;

    setLoading(true);
    setError('');
    setResult(null);
    try {
      const formData = new FormData();
      formData.append('document', pdfFile);
      const res = await apiRequest<VerifyResult>('/vault/verify-pdf', {
        method: 'POST',
        body: formData,
      });
      setResult(res);
    } catch (err: any) {
      setError(err.message || 'Gagal memverifikasi file PDF');
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="fixed inset-0 z-50 bg-slate-950/60 backdrop-blur-sm flex items-center justify-center p-4">
      <div className="bg-white border border-slate-200 rounded-2xl shadow-2xl max-w-lg w-full p-6 space-y-5">
        <div className="flex items-center justify-between border-b border-slate-100 pb-3">
          <div className="flex items-center gap-2">
            <FileCheck2 className="w-5 h-5 text-emerald-600" />
            <h3 className="font-bold text-slate-900 text-base">Verifikasi PDF Tertandatangani (Eksternal)</h3>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="p-1 text-slate-400 hover:text-slate-700 rounded-lg"
          >
            <X className="w-5 h-5" />
          </button>
        </div>

        <p className="text-xs text-slate-500">
          Unggah file <code className="bg-slate-100 px-1 py-0.5 rounded">.pdf</code> untuk memeriksa keaslian tanda tangan digital tertanam (*embedded signature*) dan mendeteksi apakah isi dokumen pernah dimodifikasi.
        </p>

        <form onSubmit={handleVerify} className="space-y-3">
          <input
            type="file"
            accept=".pdf,application/pdf"
            required
            onChange={(e) => {
              setPdfFile(e.target.files?.[0] || null);
              setResult(null);
              setError('');
            }}
            className="w-full text-xs text-slate-600 file:mr-3 file:py-2 file:px-3 file:rounded-lg file:border-0 file:bg-emerald-50 file:text-emerald-700 file:font-semibold"
          />
          <button
            type="submit"
            disabled={loading || !pdfFile}
            className="w-full py-2.5 bg-emerald-600 hover:bg-emerald-700 disabled:bg-emerald-400 text-white rounded-xl text-xs font-bold flex items-center justify-center gap-2"
          >
            <Upload className="w-4 h-4" />
            {loading ? 'Memeriksa Embedded Signature...' : 'Verifikasi Keaslian PDF'}
          </button>
        </form>

        {error && (
          <div className="p-3 bg-red-50 border border-red-200 rounded-xl text-xs text-red-700">
            {error}
          </div>
        )}

        {result && (
          <div
            className={`p-4 rounded-xl border text-xs space-y-2 ${
              result.valid
                ? 'bg-emerald-50 border-emerald-200 text-emerald-900'
                : 'bg-red-50 border-red-200 text-red-900'
            }`}
          >
            <div className="flex items-center gap-2 font-bold text-sm">
              {result.valid ? (
                <FileCheck2 className="w-5 h-5 text-emerald-600" />
              ) : (
                <ShieldAlert className="w-5 h-5 text-red-600" />
              )}
              <span>Status: {result.status || (result.valid ? 'VALID' : 'INVALID')}</span>
            </div>
            <p>{result.message}</p>
            {result.signer && (
              <p>
                <strong>Penandatangan:</strong> {result.signer}
              </p>
            )}
            {result.signed_at && (
              <p>
                <strong>Waktu Tanda Tangan:</strong> {new Date(result.signed_at).toLocaleString('id-ID')}
              </p>
            )}
            {result.file_hash && (
              <p className="font-mono text-[11px] break-all">
                <strong>SHA-256:</strong> {result.file_hash}
              </p>
            )}
          </div>
        )}
      </div>
    </div>
  );
}
