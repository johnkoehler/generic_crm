import { useState } from 'react';
import { ME, useStore } from '../store';
import { fmtDateTime } from '../lib';
import type { EmailMessage } from '../types';
import { Badge, Empty, PageHeader } from '../components/ui';

// A thread = all messages exchanged with one external address.
const counterparty = (e: EmailMessage) => (e.direction === 'inbound' ? e.from : e.to);

export default function Inbox() {
  const { emails, contacts, deals, simulateEmail, sendEmail, assignEmail } = useStore();
  const [sel, setSel] = useState<string>();
  const [reply, setReply] = useState('');

  const threads = new Map<string, EmailMessage[]>();
  [...emails].sort((a, b) => a.timestamp.localeCompare(b.timestamp)).forEach((e) => {
    const k = counterparty(e).toLowerCase();
    threads.set(k, [...(threads.get(k) ?? []), e]);
  });
  const list = [...threads.entries()].sort((a, b) => b[1].at(-1)!.timestamp.localeCompare(a[1].at(-1)!.timestamp));
  const active = (sel && threads.get(sel)) || list[0]?.[1];
  const activeKey = active ? counterparty(active[0]).toLowerCase() : undefined;
  const last = active?.at(-1);
  // Link state comes from the latest message in the thread.
  const contact = contacts.find((c) => c.id === last?.contactId);
  const deal = deals.find((d) => d.id === last?.dealId);

  const nameFor = (e: EmailMessage) => contacts.find((c) => c.id === e.contactId)?.name ?? counterparty(e);

  return (
    <div className="flex h-[calc(100vh-3rem)] flex-col">
      <PageHeader title="Inbox">
        <button className="btn btn-primary" onClick={simulateEmail}>Simulate Incoming Email</button>
      </PageHeader>

      <div className="card grid min-h-0 flex-1 grid-cols-[20rem_1fr] overflow-hidden">
        <ul className="overflow-y-auto border-r border-slate-200">
          {list.length === 0 && <li className="p-4"><Empty>No emails.</Empty></li>}
          {list.map(([key, msgs]) => {
            const m = msgs.at(-1)!;
            return (
              <li key={key}>
                <button
                  onClick={() => setSel(key)}
                  className={`w-full border-b border-slate-100 p-3 text-left hover:bg-slate-50 ${key === activeKey ? 'bg-indigo-50' : ''}`}
                >
                  <div className="flex items-center justify-between gap-2">
                    <span className="truncate text-sm font-medium">{nameFor(m)}</span>
                    <span className="shrink-0 text-xs text-slate-400">{fmtDateTime(m.timestamp)}</span>
                  </div>
                  <div className="truncate text-sm">{m.subject}</div>
                  <div className="truncate text-xs text-slate-500">{m.body}</div>
                </button>
              </li>
            );
          })}
        </ul>

        {active && last ? (
          <div className="flex min-h-0 flex-col">
            <div className="flex flex-wrap items-center gap-2 border-b border-slate-200 px-4 py-3 text-sm">
              <span className="font-semibold">{activeKey}</span>
              {contact ? (
                <>
                  <Badge tone="indigo">{contact.name}</Badge>
                  {deal && <Badge tone="green">{deal.title}</Badge>}
                </>
              ) : (
                <>
                  <Badge tone="amber">Unmatched</Badge>
                  <select
                    className="rounded border border-slate-300 px-1 py-0.5 text-xs"
                    value=""
                    onChange={(e) => e.target.value && active.forEach((m) => assignEmail(m.id, e.target.value))}
                    aria-label="Assign to contact"
                  >
                    <option value="">Assign to contact…</option>
                    {contacts.map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
                  </select>
                </>
              )}
            </div>

            <div className="flex-1 space-y-3 overflow-y-auto p-4">
              {active.map((m) => (
                <div key={m.id} className={`max-w-xl rounded-lg border p-3 text-sm ${m.direction === 'outbound' ? 'ml-auto border-indigo-200 bg-indigo-50' : 'border-slate-200 bg-white'}`}>
                  <div className="mb-1 flex justify-between gap-4 text-xs text-slate-500">
                    <span>{m.direction === 'inbound' ? m.from : `To ${m.to}`}</span>
                    <span>{fmtDateTime(m.timestamp)}</span>
                  </div>
                  <div className="font-medium">{m.subject}</div>
                  <p className="mt-1 whitespace-pre-wrap text-slate-700">{m.body}</p>
                </div>
              ))}
            </div>

            <form
              className="flex gap-2 border-t border-slate-200 p-3"
              onSubmit={(e) => {
                e.preventDefault();
                if (!reply.trim() || !activeKey) return;
                const subject = last.subject.startsWith('Re:') ? last.subject : `Re: ${last.subject}`;
                sendEmail(counterparty(last), subject, reply.trim());
                setReply('');
              }}
            >
              <input className="input" placeholder={`Reply as ${ME}…`} value={reply} onChange={(e) => setReply(e.target.value)} />
              <button className="btn btn-primary">Send</button>
            </form>
          </div>
        ) : (
          <div className="p-6"><Empty>Select a thread.</Empty></div>
        )}
      </div>
    </div>
  );
}
