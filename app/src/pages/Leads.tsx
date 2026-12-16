import { useState } from 'react';
import { useStore } from '../store';
import { LEAD_STATUSES, type Lead } from '../types';
import { fmtDate, randomLead } from '../lib';
import { Empty, PageHeader } from '../components/ui';

export default function Leads() {
  const { leads, setLeadStatus, convertLead, addLead } = useStore();
  const [filter, setFilter] = useState<'All' | Lead['status']>('All');
  const [notice, setNotice] = useState('');
  const shown = leads.filter((l) => filter === 'All' || l.status === filter);

  return (
    <div>
      <PageHeader title="Leads">
        <select className="input w-40" value={filter} onChange={(e) => setFilter(e.target.value as typeof filter)} aria-label="Filter by status">
          <option>All</option>
          {LEAD_STATUSES.map((s) => <option key={s}>{s}</option>)}
        </select>
        <button className="btn btn-primary" onClick={() => addLead(randomLead())}>+ Generate Lead</button>
      </PageHeader>

      {notice && <div className="mb-3 rounded-md bg-green-50 px-3 py-2 text-sm text-green-700">{notice}</div>}

      <div className="card overflow-hidden">
        <table className="w-full text-left text-sm">
          <thead className="border-b border-slate-200 bg-slate-50 text-xs uppercase text-slate-500">
            <tr>{['Name', 'Company', 'Email', 'Source', 'Status', 'Created', ''].map((h) => <th key={h} className="px-3 py-2 font-medium">{h}</th>)}</tr>
          </thead>
          <tbody>
            {shown.map((l) => (
              <tr key={l.id} className="border-b border-slate-100 last:border-0">
                <td className="px-3 py-2 font-medium">{l.name}</td>
                <td className="px-3 py-2">{l.company}</td>
                <td className="px-3 py-2 text-slate-500">{l.email}</td>
                <td className="px-3 py-2">{l.source}</td>
                <td className="px-3 py-2">
                  <select className="rounded border border-slate-200 px-1 py-0.5 text-xs" value={l.status} onChange={(e) => setLeadStatus(l.id, e.target.value as Lead['status'])}>
                    {LEAD_STATUSES.map((s) => <option key={s}>{s}</option>)}
                  </select>
                </td>
                <td className="px-3 py-2 text-slate-500">{fmtDate(l.createdAt)}</td>
                <td className="px-3 py-2 text-right">
                  <button
                    className="btn"
                    onClick={() => {
                      convertLead(l.id);
                      setNotice(`Converted ${l.name} — see Deals (Lead In) and Contacts.`);
                    }}
                  >
                    Convert to Deal
                  </button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
        {shown.length === 0 && <div className="p-4"><Empty>No leads match this filter.</Empty></div>}
      </div>
    </div>
  );
}
