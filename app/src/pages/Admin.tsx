import { useEffect, useState } from 'react';
import { api } from '../api';
import { Empty, PageHeader } from '../components/ui';

type TableData = { columns: string[]; rows: unknown[][] };

// Schema-agnostic, read-only view of whatever tables exist in the SQLite file.
export default function Admin() {
  const [tables, setTables] = useState<string[]>([]);
  const [name, setName] = useState('');
  const [data, setData] = useState<TableData>();
  const [error, setError] = useState('');

  useEffect(() => {
    api<string[]>('/admin/tables').then((t) => { setTables(t); setName((n) => n || t[0] || ''); }).catch((e) => setError(e.message));
  }, []);
  useEffect(() => {
    if (name) api<TableData>(`/admin/tables/${encodeURIComponent(name)}`).then(setData).catch((e) => setError(e.message));
  }, [name]);

  return (
    <div>
      <PageHeader title="Database browser" />
      {error && <p className="mb-3 text-sm text-red-600">{error}</p>}
      <div className="mb-3 flex flex-wrap gap-1">
        {tables.map((t) => (
          <button key={t} className={`btn ${t === name ? 'border-indigo-600 text-indigo-700' : ''}`} onClick={() => setName(t)}>{t}</button>
        ))}
      </div>
      {data && (
        <div className="card overflow-x-auto">
          <table className="w-full text-left text-xs">
            <thead className="border-b border-slate-200 bg-slate-50 text-slate-500">
              <tr>{data.columns.map((c) => <th key={c} className="whitespace-nowrap px-3 py-2 font-medium">{c}</th>)}</tr>
            </thead>
            <tbody>
              {data.rows.map((r, i) => (
                <tr key={i} className="border-b border-slate-100 last:border-0">
                  {r.map((v, j) => <td key={j} className="max-w-xs truncate px-3 py-1.5 font-mono">{v === null ? <span className="text-slate-300">null</span> : String(v)}</td>)}
                </tr>
              ))}
            </tbody>
          </table>
          {data.rows.length === 0 && <div className="p-4"><Empty>Empty table.</Empty></div>}
        </div>
      )}
    </div>
  );
}
