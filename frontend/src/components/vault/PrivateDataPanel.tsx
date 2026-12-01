'use client';

import { useEffect, useState } from 'react';
import {
  Lock,
  FileText,
  PenTool,
  CheckCircle2,
  Download,
  Copy,
  Check,
  Eye,
  ShieldCheck,
  FileSearch,
  X,
} from 'lucide-react';
import { apiRequest, downloadProtectedFile, fetchProtectedBlob } from '@/lib/api';
import PdfVerifyModal from './PdfVerifyModal';

interface VaultFileItem {
  id: number;
  filename: string;
  data_type?: string;
  mime_type?: string;
  file_hash: string;
  is_signed: boolean;
  access_code?: string;
  created_at: string;
}

interface VerifyBadgeState {
  fileId: number;
  valid: boolean;
  status: string;
  message: string;
  signer?: string;
}

interface PrivateDataPanelProps {
  onKeyGenerated?: () => void;
}

export default function PrivateDataPanel({ onKeyGenerated }: PrivateDataPanelProps) {
  const [files, setFiles] = useState<VaultFileItem[]>([]);
  const [mode, setMode] = useState<'FILE' | 'TEXT'>('FILE');
  const [fileDataType, setFileDataType] = useState<'DOCUMENT' | 'IMAGE'>('DOCUMENT');
  const [uploadFile, setUploadFile] = useState<File | null>(null);
  const [textTitle, setTextTitle] = useState('');
  const [textContent, setTextContent] = useState('');

  const [loading, setLoading] = useState(false);
  const [msg, setMsg] = useState<{ type: 'success' | 'error'; text: string } | null>(null);
  const [copiedId, setCopiedId] = useState<number | null>(null);
  const [verifyModalOpen, setVerifyModalOpen] = useState(false);
  const [verifyResult, setVerifyResult] = useState<VerifyBadgeState | null>(null);

  const [previewUrl, setPreviewUrl] = useState<string | null>(null);
  const [previewText, setPreviewText] = useState<string | null>(null);
  const [previewTitle, setPreviewTitle] = useState('');

  const loadFiles = async () => {
    try {
      const res: any = await apiRequest('/vault/files');
      setFiles(res.files || []);
    } catch (err: any) {
      setMsg({ type: 'error', text: err.message || 'Gagal memuat daftar berkas brankas' });
    }
  };

  useEffect(() => {
    loadFiles();
  }, []);

  const handleUpload = async (e: React.FormEvent) => {
    e.preventDefault();
    setLoading(true);
    setMsg(null);
    try {
      if (mode === 'TEXT') {
        await apiRequest('/vault/private-data', {
          method: 'POST',
          body: JSON.stringify({
            data_type: 'TEXT',
            title: textTitle.trim() || 'Profil Privat',
            content: textContent,
          }),
        });
        setTextTitle('');
        setTextContent('');
        setMsg({ type: 'success', text: 'Data teks/profil privat berhasil dienkripsi dan disimpan!' });
      } else {
        if (!uploadFile) {
          setMsg({ type: 'error', text: 'Pilih file terlebih dahulu' });
          setLoading(false);
          return;
        }
        const formData = new FormData();
        formData.append('data_type', fileDataType);
        formData.append('document', uploadFile);
        await apiRequest('/vault/private-data', {
          method: 'POST',
          body: formData,
        });
        setUploadFile(null);
        setMsg({ type: 'success', text: 'File berhasil dienkripsi AES-256-GCM dan disimpan ke Brankas!' });
      }
      await loadFiles();
    } catch (err: any) {
      setMsg({ type: 'error', text: err.message });
    } finally {
      setLoading(false);
    }
  };

  const handleCopyCode = async (fileId: number, code: string) => {
    await navigator.clipboard.writeText(code);
    setCopiedId(fileId);
    setTimeout(() => setCopiedId(null), 1500);
  };

  const handlePreviewOrDownload = async (file: VaultFileItem) => {
    setMsg(null);
    try {
      const dt = (file.data_type || '').toUpperCase();
      if (dt === 'IMAGE' || dt === 'TEXT') {
        const { blob, contentType } = await fetchProtectedBlob(`/vault/files/${file.id}/download`, {}, file.filename);
        setPreviewTitle(file.filename);
        if (dt === 'TEXT' || contentType.startsWith('text/')) {
          setPreviewUrl(null);
          setPreviewText(await blob.text());
        } else {
          setPreviewText(null);
          setPreviewUrl(window.URL.createObjectURL(blob));
        }
      } else {
        await downloadProtectedFile(`/vault/files/${file.id}/download`, file.filename);
      }
    } catch (err: any) {
      setMsg({ type: 'error', text: err.message });
    }
  };

  const handleSignPDF = async (fileId: number) => {
    setLoading(true);
    setMsg(null);
    try {
      const res: any = await apiRequest(`/vault/files/${fileId}/sign`, { method: 'POST' });
      if (res?.key_auto_generated) {
        onKeyGenerated?.();
      }
      const keyNote = res?.key_auto_generated ? ' (Pasangan kunci RSA-2048 otomatis dibuatkan).' : '';
      setMsg({ type: 'success', text: `PDF berhasil ditandatangani oleh ${res?.signer || 'Anda'} dengan embedded digital signature!${keyNote}` });
      await loadFiles();
    } catch (err: any) {
      setMsg({ type: 'error', text: err.message });
    } finally {
      setLoading(false);
    }
  };

  const handleVerifyInternal = async (fileId: number) => {
    setMsg(null);
    try {
      const res: any = await apiRequest(`/vault/files/${fileId}/verify`);
      setVerifyResult({
        fileId,
        valid: !!res.valid,
        status: res.status || (res.valid ? 'VALID' : 'INVALID'),
        message: res.message,
        signer: res.signer,
      });
    } catch (err: any) {
      setMsg({ type: 'error', text: err.message });
    }
  };

  const handleDownloadSigned = async (file: VaultFileItem) => {
    setMsg(null);
    try {
      const signedName = file.filename.toLowerCase().endsWith('.pdf')
        ? file.filename.replace(/\.pdf$/i, '_signed.pdf')
        : `${file.filename}_signed.pdf`;
      await downloadProtectedFile(`/vault/files/${file.id}/download-signed`, signedName);
    } catch (err: any) {
      setMsg({ type: 'error', text: err.message });
    }
  };

  const closePreview = () => {
    if (previewUrl) window.URL.revokeObjectURL(previewUrl);
    setPreviewUrl(null);
    setPreviewText(null);
  };

  return (
    <div className="space-y-6">
      {msg && (
        <div
          className={`p-3.5 rounded-xl border text-xs font-medium ${
            msg.type === 'success'
              ? 'bg-emerald-50 border-emerald-200 text-emerald-800'
              : 'bg-red-50 border-red-200 text-red-700'
          }`}
        >
          {msg.text}
        </div>
      )}

      {/* Form Upload / Simpan Data Privat */}
      <div className="bg-white border border-slate-200 rounded-2xl p-6 shadow-sm space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h3 className="font-bold text-slate-900 text-sm flex items-center gap-2">
              <Lock className="w-4 h-4 text-emerald-600" /> Simpan Data Privat ke Brankas
            </h3>
            <p className="text-xs text-slate-500 mt-0.5">
              Mendukung dokumen/PDF, gambar, maupun teks/profil privat dengan kode akses unik.
            </p>
          </div>
          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={() => setVerifyModalOpen(true)}
              className="px-3 py-1.5 bg-slate-900 hover:bg-slate-800 text-white rounded-xl text-xs font-semibold flex items-center gap-1.5"
            >
              <FileSearch className="w-3.5 h-3.5" /> Verifikasi PDF Eksternal
            </button>
          </div>
        </div>

        <div className="flex gap-2 bg-slate-100 p-1 rounded-xl w-fit text-xs">
          <button
            type="button"
            onClick={() => setMode('FILE')}
            className={`px-3 py-1.5 rounded-lg font-semibold ${
              mode === 'FILE' ? 'bg-white text-slate-900 shadow-sm' : 'text-slate-600'
            }`}
          >
            Upload File (Dokumen / Gambar)
          </button>
          <button
            type="button"
            onClick={() => setMode('TEXT')}
            className={`px-3 py-1.5 rounded-lg font-semibold ${
              mode === 'TEXT' ? 'bg-white text-slate-900 shadow-sm' : 'text-slate-600'
            }`}
          >
            Teks / Profil Privat
          </button>
        </div>

        <form onSubmit={handleUpload} className="space-y-3">
          {mode === 'FILE' ? (
            <div className="flex flex-col sm:flex-row gap-3">
              <select
                value={fileDataType}
                onChange={(e) => setFileDataType(e.target.value as 'DOCUMENT' | 'IMAGE')}
                className="px-3 py-2 bg-slate-50 border border-slate-300 rounded-xl text-xs font-semibold"
              >
                <option value="DOCUMENT">Dokumen / PDF</option>
                <option value="IMAGE">Gambar (PNG/JPG)</option>
              </select>
              <input
                type="file"
                required
                onChange={(e) => setUploadFile(e.target.files?.[0] || null)}
                className="flex-1 text-xs text-slate-500 file:mr-4 file:py-2 file:px-4 file:rounded-xl file:border-0 file:bg-emerald-50 file:text-emerald-700 file:font-semibold"
              />
              <button
                type="submit"
                disabled={loading || !uploadFile}
                className="px-5 py-2.5 bg-emerald-600 hover:bg-emerald-700 disabled:bg-emerald-400 text-white rounded-xl text-xs font-bold"
              >
                {loading ? 'Mengenkripsi...' : 'Enkripsi & Simpan'}
              </button>
            </div>
          ) : (
            <div className="space-y-2.5 text-xs">
              <input
                type="text"
                value={textTitle}
                onChange={(e) => setTextTitle(e.target.value)}
                placeholder="Judul data privat (cth: Biodata / Catatan Rahasia)"
                className="w-full px-3 py-2 border border-slate-300 rounded-xl"
              />
              <textarea
                rows={3}
                required
                value={textContent}
                onChange={(e) => setTextContent(e.target.value)}
                placeholder="Masukkan isi teks atau data profil privat..."
                className="w-full px-3 py-2 border border-slate-300 rounded-xl"
              />
              <button
                type="submit"
                disabled={loading}
                className="px-5 py-2.5 bg-emerald-600 hover:bg-emerald-700 disabled:bg-emerald-400 text-white rounded-xl text-xs font-bold"
              >
                {loading ? 'Mengenkripsi...' : 'Enkripsi & Simpan Teks'}
              </button>
            </div>
          )}
        </form>
      </div>

      {/* Hasil Verifikasi Internal */}
      {verifyResult && (
        <div
          className={`p-4 rounded-xl border text-xs flex items-start justify-between gap-4 ${
            verifyResult.valid
              ? 'bg-emerald-50 border-emerald-200 text-emerald-900'
              : 'bg-red-50 border-red-200 text-red-900'
          }`}
        >
          <div>
            <p className="font-bold">
              Verifikasi Berkas #{verifyResult.fileId}: {verifyResult.status}
            </p>
            <p className="mt-0.5">{verifyResult.message}</p>
            {verifyResult.signer && <p className="mt-0.5">Penandatangan: {verifyResult.signer}</p>}
          </div>
          <button type="button" onClick={() => setVerifyResult(null)} className="text-slate-500 hover:text-slate-800">
            <X className="w-4 h-4" />
          </button>
        </div>
      )}

      {/* Daftar Berkas Brankas */}
      <div className="bg-white border border-slate-200 rounded-2xl shadow-sm overflow-hidden">
        <div className="px-6 py-4 border-b border-slate-200 flex items-center justify-between">
          <div className="flex items-center gap-2">
            <FileText className="w-4 h-4 text-emerald-600" />
            <h3 className="font-bold text-slate-900 text-sm">Daftar Data Privat &amp; Tanda Tangan PDF</h3>
          </div>
          <span className="text-xs bg-slate-100 text-slate-600 px-3 py-1 rounded-full font-semibold">
            {files.length} Item
          </span>
        </div>

        {files.length === 0 ? (
          <div className="p-8 text-center text-xs text-slate-400">
            Belum ada data privat di brankas Anda.
          </div>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-left text-xs">
              <thead className="bg-slate-50 text-slate-500 uppercase font-semibold border-b border-slate-200">
                <tr>
                  <th className="py-3 px-4">Nama / Tipe</th>
                  <th className="py-3 px-4">Kode Akses</th>
                  <th className="py-3 px-4">SHA-256</th>
                  <th className="py-3 px-4">Tanda Tangan</th>
                  <th className="py-3 px-4 text-right">Aksi</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {files.map((file) => {
                  const isPdf = file.filename.toLowerCase().endsWith('.pdf') || file.mime_type === 'application/pdf';
                  return (
                    <tr key={file.id} className="hover:bg-slate-50">
                      <td className="py-3 px-4">
                        <div className="font-semibold text-slate-900">{file.filename}</div>
                        <span className="inline-block mt-0.5 px-2 py-0.5 bg-slate-100 text-slate-600 rounded text-[10px] font-bold">
                          {file.data_type || 'DOCUMENT'}
                        </span>
                      </td>
                      <td className="py-3 px-4">
                        {file.access_code ? (
                          <div className="inline-flex items-center gap-1.5">
                            <span className="font-mono font-bold text-emerald-700 bg-emerald-50 px-2 py-0.5 rounded border border-emerald-200">
                              {file.access_code}
                            </span>
                            <button
                              type="button"
                              onClick={() => handleCopyCode(file.id, file.access_code!)}
                              className="p-1 text-slate-400 hover:text-emerald-600"
                              title="Salin kode akses"
                            >
                              {copiedId === file.id ? <Check className="w-3.5 h-3.5 text-emerald-600" /> : <Copy className="w-3.5 h-3.5" />}
                            </button>
                          </div>
                        ) : (
                          <span className="text-slate-400">-</span>
                        )}
                      </td>
                      <td className="py-3 px-4 font-mono text-[11px] text-slate-500">
                        {file.file_hash?.slice(0, 14)}...
                      </td>
                      <td className="py-3 px-4">
                        {file.is_signed ? (
                          <span className="inline-flex items-center gap-1 px-2.5 py-0.5 bg-emerald-50 text-emerald-700 rounded-full font-semibold">
                            <CheckCircle2 className="w-3 h-3" /> Tertandatangani
                          </span>
                        ) : (
                          <span className="px-2.5 py-0.5 bg-slate-100 text-slate-500 rounded-full">Belum</span>
                        )}
                      </td>
                      <td className="py-3 px-4 text-right whitespace-nowrap space-x-1.5">
                        <button
                          type="button"
                          onClick={() => handlePreviewOrDownload(file)}
                          className="inline-flex items-center gap-1 px-2.5 py-1 bg-slate-100 hover:bg-slate-200 text-slate-700 rounded-lg font-semibold"
                        >
                          <Eye className="w-3 h-3" /> Buka
                        </button>
                        {isPdf && !file.is_signed && (
                          <button
                            type="button"
                            disabled={loading}
                            onClick={() => handleSignPDF(file.id)}
                            className="inline-flex items-center gap-1 px-2.5 py-1 bg-blue-600 hover:bg-blue-700 text-white rounded-lg font-semibold"
                          >
                            <PenTool className="w-3 h-3" /> Tandatangani PDF
                          </button>
                        )}
                        {isPdf && file.is_signed && (
                          <>
                            <button
                              type="button"
                              onClick={() => handleDownloadSigned(file)}
                              className="inline-flex items-center gap-1 px-2.5 py-1 bg-emerald-600 hover:bg-emerald-700 text-white rounded-lg font-semibold"
                            >
                              <Download className="w-3 h-3" /> Signed PDF
                            </button>
                            <button
                              type="button"
                              onClick={() => handleVerifyInternal(file.id)}
                              className="inline-flex items-center gap-1 px-2.5 py-1 bg-slate-800 hover:bg-slate-900 text-white rounded-lg font-semibold"
                            >
                              <ShieldCheck className="w-3 h-3" /> Verifikasi
                            </button>
                          </>
                        )}
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}
      </div>

      {/* Modal Preview Gambar / Teks */}
      {(previewUrl || previewText !== null) && (
        <div className="fixed inset-0 z-50 bg-slate-950/60 backdrop-blur-sm flex items-center justify-center p-4">
          <div className="bg-white border border-slate-200 rounded-2xl shadow-2xl max-w-xl w-full p-5 space-y-4">
            <div className="flex items-center justify-between border-b pb-2">
              <h4 className="font-bold text-slate-900 text-sm">{previewTitle}</h4>
              <button type="button" onClick={closePreview} className="text-slate-400 hover:text-slate-700">
                <X className="w-5 h-5" />
              </button>
            </div>
            {previewUrl && (
              <img src={previewUrl} alt={previewTitle} className="max-h-96 mx-auto rounded-lg border" />
            )}
            {previewText !== null && (
              <pre className="p-4 bg-slate-50 border rounded-xl text-xs text-slate-800 whitespace-pre-wrap max-h-96 overflow-y-auto">
                {previewText}
              </pre>
            )}
          </div>
        </div>
      )}

      <PdfVerifyModal isOpen={verifyModalOpen} onClose={() => setVerifyModalOpen(false)} />
    </div>
  );
}
