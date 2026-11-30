import { useState } from 'react';

export default function DynamicMembershipForm({ schema = [], onSubmit, loading, error }) {
  const [answers, setAnswers] = useState({});
  const [files, setFiles] = useState({});
  const [localError, setLocalError] = useState('');

  const handleChange = (key, value) => {
    setAnswers((prev) => ({ ...prev, [key]: value }));
  };

  const handleFileChange = (key, file) => {
    if (!file) return;
    const allowed = ['image/jpeg', 'image/png', 'application/pdf'];
    if (!allowed.includes(file.type)) {
      setLocalError('Berkas harus berformat JPG, PNG, atau PDF.');
      return;
    }
    setLocalError('');
    setFiles((prev) => ({ ...prev, [key]: file }));
  };

  const handleSubmit = (e) => {
    e.preventDefault();
    for (const field of schema) {
      if (field.required) {
        if (field.type === 'file' && !files[field.key]) {
          setLocalError(`Field "${field.label}" wajib diisi.`);
          return;
        }
        if (field.type !== 'file' && !answers[field.key]) {
          setLocalError(`Field "${field.label}" wajib diisi.`);
          return;
        }
      }
    }
    const formData = new FormData();
    formData.append('answers_json', JSON.stringify(answers));
    Object.entries(files).forEach(([key, file]) => {
      formData.append(`file_${key}`, file);
    });
    onSubmit(formData);
  };

  return (
    <form onSubmit={handleSubmit}>
      {schema.map((field) => (
        <div key={field.key} style={{ marginBottom: '1rem' }}>
          <label>
            {field.label} {field.required && '*'}
          </label>
          {field.type === 'file' ? (
            <input
              type="file"
              accept=".jpg,.jpeg,.png,.pdf"
              onChange={(e) => handleFileChange(field.key, e.target.files?.[0])}
            />
          ) : (
            <input
              type={field.type === 'number' ? 'number' : field.type === 'date' ? 'date' : 'text'}
              value={answers[field.key] || ''}
              onChange={(e) => handleChange(field.key, e.target.value)}
            />
          )}
        </div>
      ))}
      {(localError || error) && <p style={{ color: 'red' }}>{localError || error}</p>}
      <button type="submit" disabled={loading}>
        {loading ? 'Mengirim...' : 'Ajukan Bergabung'}
      </button>
    </form>
  );
}