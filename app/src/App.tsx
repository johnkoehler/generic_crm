import { useState } from 'react';
import { NavLink, Navigate, Route, Routes } from 'react-router-dom';
import { api, setToken } from './api';
import { useStore } from './store';
import Admin from './pages/Admin';
import Deals from './pages/Deals';
import Leads from './pages/Leads';
import Contacts from './pages/Contacts';
import Activities from './pages/Activities';
import Inbox from './pages/Inbox';
import Insights from './pages/Insights';

const NAV = [
  ['/deals', 'Deals'],
  ['/leads', 'Leads'],
  ['/contacts', 'Contacts'],
  ['/activities', 'Activities'],
  ['/inbox', 'Inbox'],
  ['/insights', 'Insights'],
];

function TokenGate({ retry }: { retry: () => void }) {
  const [t, setT] = useState('');
  return (
    <div className="flex h-screen items-center justify-center">
      <form className="card w-96 space-y-3 p-5" onSubmit={(e) => { e.preventDefault(); setToken(t); retry(); }}>
        <h1 className="text-base font-semibold">API token required</h1>
        <p className="text-sm text-slate-500">Paste the token printed by the server (or set via API_TOKEN).</p>
        <input className="input font-mono" autoFocus value={t} onChange={(e) => setT(e.target.value)} />
        <button className="btn btn-primary">Continue</button>
      </form>
    </div>
  );
}

export default function App() {
  const { resetDemoData, status, error, clearError, refresh } = useStore();
  const [stopped, setStopped] = useState(false);
  if (stopped) return <div className="p-10 text-sm text-slate-500">Server stopped. You can close this tab.</div>;
  if (status === 'unauthorized') return <TokenGate retry={refresh} />;
  if (status === 'loading') return <div className="p-10 text-sm text-slate-400">Loading…</div>;
  return (
    <div className="flex h-screen">
      <nav className="flex w-52 shrink-0 flex-col border-r border-slate-200 bg-white p-3">
        <div className="mb-4 flex items-center gap-2 px-2">
          <svg viewBox="0 0 32 32" className="h-7 w-7 shrink-0" aria-hidden="true">
            <rect width="32" height="32" rx="7" className="fill-indigo-600" />
            <g fill="#fff"><circle cx="16" cy="12" r="4.5" /><path d="M7 25c0-5 4-7.5 9-7.5s9 2.5 9 7.5z" /></g>
          </svg>
          <div className="leading-tight">
            <div className="text-sm font-bold tracking-tight">Generic CRM</div>
            <div className="text-[10px] font-semibold uppercase tracking-wider text-slate-400">Mock · source system</div>
          </div>
        </div>
        <div className="flex flex-col gap-0.5">
          {NAV.map(([to, label]) => (
            <NavLink
              key={to}
              to={to}
              className={({ isActive }) =>
                `rounded-md px-2 py-1.5 text-sm ${isActive ? 'bg-indigo-50 font-medium text-indigo-700' : 'text-slate-600 hover:bg-slate-100'}`
              }
            >
              {label}
            </NavLink>
          ))}
        </div>
        <div className="mt-auto flex flex-col gap-1.5">
          <NavLink to="/admin" className={({ isActive }) => `btn justify-center ${isActive ? 'border-indigo-600 text-indigo-700' : ''}`}>DB browser</NavLink>
          <button
            className="btn justify-center"
            onClick={() => confirm('Restore the original demo data? Your changes will be lost.') && resetDemoData()}
          >
            Reset demo data
          </button>
          <button
            className="btn justify-center text-red-700"
            onClick={() => confirm('Stop the server?') && api('/admin/shutdown', 'POST').then(() => setStopped(true))}
          >
            Quit server
          </button>
        </div>
      </nav>
      <main className="min-w-0 flex-1 overflow-auto p-6">
        {error && (
          <div className="mb-4 flex items-center justify-between rounded-md bg-red-50 px-3 py-2 text-sm text-red-700">
            {error}
            <button onClick={clearError} aria-label="Dismiss">✕</button>
          </div>
        )}
        <Routes>
          <Route path="/" element={<Navigate to="/deals" replace />} />
          <Route path="/deals" element={<Deals />} />
          <Route path="/leads" element={<Leads />} />
          <Route path="/contacts" element={<Contacts />} />
          <Route path="/activities" element={<Activities />} />
          <Route path="/inbox" element={<Inbox />} />
          <Route path="/insights" element={<Insights />} />
          <Route path="/admin" element={<Admin />} />
        </Routes>
      </main>
    </div>
  );
}
