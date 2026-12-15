import { useState } from 'react';
import { useStore } from '../store';
import { STAGES, OWNERS, type Deal } from '../types';
import { money, fmtDate, fmtDateTime } from '../lib';
import { Badge, Drawer, Empty, Field, Modal, PageHeader, Section } from '../components/ui';

export default function Deals() {
  const { deals, contacts, moveDeal } = useStore();
  const [openId, setOpenId] = useState<string>();
  const [creating, setCreating] = useState(false);
  const [dragOver, setDragOver] = useState<string>();
  const open = deals.find((d) => d.id === openId);
  const contactName = (id: string) => contacts.find((c) => c.id === id)?.name ?? 'Unknown';

  return (
    <div>
      <PageHeader title="Deals">
        <button className="btn btn-primary" onClick={() => setCreating(true)}>+ New Deal</button>
      </PageHeader>

      <div className="flex gap-3 overflow-x-auto pb-2">
        {STAGES.map((stage) => {
          const col = deals.filter((d) => d.stage === stage);
          const total = col.reduce((sum, d) => sum + d.value, 0);
          return (
            <div
              key={stage}
              className={`w-64 shrink-0 rounded-lg border p-2 ${dragOver === stage ? 'border-indigo-400 bg-indigo-50' : 'border-slate-200 bg-slate-100'}`}
              onDragOver={(e) => { e.preventDefault(); setDragOver(stage); }}
              onDragLeave={() => setDragOver(undefined)}
              onDrop={(e) => {
                e.preventDefault();
                setDragOver(undefined);
                const id = e.dataTransfer.getData('text/plain');
                if (id) moveDeal(id, stage);
              }}
            >
              <div className="mb-2 px-1">
                <div className="flex items-center justify-between text-sm font-semibold">
                  {stage}
                  <span className="text-xs font-normal text-slate-500">{col.length}</span>
                </div>
                <div className="text-xs text-slate-500">{money(total)}</div>
              </div>
              <div className="flex min-h-12 flex-col gap-2">
                {col.map((d) => (
                  <div
                    key={d.id}
                    draggable
                    onDragStart={(e) => e.dataTransfer.setData('text/plain', d.id)}
                    onClick={() => setOpenId(d.id)}
                    className="card cursor-pointer p-2.5 shadow-sm hover:border-indigo-300"
                  >
                    <div className="text-sm font-medium">{d.title}</div>
                    <div className="text-xs text-slate-500">{contactName(d.contactId)} · {d.owner}</div>
                    <div className="mt-1.5 flex items-center justify-between gap-2">
                      <span className="text-sm font-semibold">{money(d.value)}</span>
                      <select
                        className="rounded border border-slate-200 bg-white px-1 py-0.5 text-xs"
                        value={d.stage}
                        onClick={(e) => e.stopPropagation()}
                        onChange={(e) => moveDeal(d.id, e.target.value as Deal['stage'])}
                        aria-label="Move to stage"
                      >
                        {STAGES.map((s) => <option key={s}>{s}</option>)}
                      </select>
                    </div>
                  </div>
                ))}
              </div>
            </div>
          );
        })}
      </div>

      {open && <DealDrawer deal={open} onClose={() => setOpenId(undefined)} />}
      {creating && <NewDeal onClose={() => setCreating(false)} />}
    </div>
  );
}

function DealDrawer({ deal, onClose }: { deal: Deal; onClose: () => void }) {
  const { contacts, activities, emails } = useStore();
  const contact = contacts.find((c) => c.id === deal.contactId);
  const acts = activities.filter((a) => a.dealId === deal.id);
  const mails = emails.filter((e) => e.dealId === deal.id);
  return (
    <Drawer title={deal.title} onClose={onClose}>
      <div className="mb-5 flex flex-wrap gap-2 text-sm">
        <Badge tone="indigo">{deal.stage}</Badge>
        <span className="font-semibold">{money(deal.value)}</span>
        <span className="text-slate-500">· {deal.owner} · closes {fmtDate(deal.expectedCloseDate)}</span>
      </div>
      <Section title="Contact">
        {contact ? (
          <div className="text-sm">
            <div className="font-medium">{contact.name}</div>
            <div className="text-slate-500">{contact.company} · {contact.email}</div>
          </div>
        ) : <Empty>No contact.</Empty>}
      </Section>
      <Section title="Activities">
        {acts.length === 0 ? <Empty>None.</Empty> : (
          <ul className="space-y-1.5 text-sm">
            {acts.map((a) => (
              <li key={a.id} className={a.completed ? 'text-slate-400 line-through' : ''}>
                <Badge>{a.type}</Badge> {a.subject} <span className="text-slate-400">· {fmtDateTime(a.dueDate)}</span>
              </li>
            ))}
          </ul>
        )}
      </Section>
      <Section title="Emails">
        {mails.length === 0 ? <Empty>None.</Empty> : (
          <ul className="space-y-2 text-sm">
            {mails.map((e) => (
              <li key={e.id} className="rounded border border-slate-200 p-2">
                <div className="font-medium">{e.subject}</div>
                <div className="text-xs text-slate-500">{e.direction === 'inbound' ? 'From' : 'To'} {e.direction === 'inbound' ? e.from : e.to} · {fmtDateTime(e.timestamp)}</div>
              </li>
            ))}
          </ul>
        )}
      </Section>
    </Drawer>
  );
}

function NewDeal({ onClose }: { onClose: () => void }) {
  const { contacts, addDeal } = useStore();
  const [f, setF] = useState({
    title: '',
    value: '',
    contactId: contacts[0]?.id ?? '',
    owner: OWNERS[0],
    expectedCloseDate: new Date(Date.now() + 30 * 86_400_000).toISOString().slice(0, 10),
  });
  const set = (k: keyof typeof f) => (e: { target: { value: string } }) => setF({ ...f, [k]: e.target.value });
  return (
    <Modal title="New Deal" onClose={onClose}>
      <form
        className="space-y-3"
        onSubmit={(e) => {
          e.preventDefault();
          addDeal({ ...f, value: Number(f.value) || 0 });
          onClose();
        }}
      >
        <Field label="Title"><input className="input" required autoFocus value={f.title} onChange={set('title')} /></Field>
        <Field label="Value (USD)"><input className="input" type="number" min="0" value={f.value} onChange={set('value')} /></Field>
        <Field label="Contact">
          <select className="input" required value={f.contactId} onChange={set('contactId')}>
            {contacts.map((c) => <option key={c.id} value={c.id}>{c.name} — {c.company}</option>)}
          </select>
        </Field>
        <Field label="Owner">
          <select className="input" value={f.owner} onChange={set('owner')}>{OWNERS.map((o) => <option key={o}>{o}</option>)}</select>
        </Field>
        <Field label="Expected close"><input className="input" type="date" required value={f.expectedCloseDate} onChange={set('expectedCloseDate')} /></Field>
        <div className="flex justify-end gap-2 pt-1">
          <button type="button" className="btn" onClick={onClose}>Cancel</button>
          <button className="btn btn-primary">Create</button>
        </div>
      </form>
    </Modal>
  );
}
