import { useState } from 'react';
import { useStore } from '../store';
import { fmtDate, fmtDateTime, money, parseNote } from '../lib';
import type { Contact } from '../types';
import { Badge, Drawer, Empty, Field, Modal, PageHeader, Section } from '../components/ui';

export default function Contacts() {
  const { contacts } = useStore();
  const [creating, setCreating] = useState(false);
  const [q, setQ] = useState('');
  const [openId, setOpenId] = useState<string>();
  const term = q.trim().toLowerCase();
  const shown = contacts.filter((c) => !term || [c.name, c.email, c.company].some((v) => v.toLowerCase().includes(term)));
  const open = contacts.find((c) => c.id === openId);

  return (
    <div>
      <PageHeader title="Contacts">
        <input className="input w-64" placeholder="Search name, email, company…" value={q} onChange={(e) => setQ(e.target.value)} />
        <button className="btn btn-primary" onClick={() => setCreating(true)}>+ New Contact</button>
      </PageHeader>
      <div className="card overflow-hidden">
        <table className="w-full text-left text-sm">
          <thead className="border-b border-slate-200 bg-slate-50 text-xs uppercase text-slate-500">
            <tr>{['Name', 'Company', 'Email', 'Phone', 'Last contacted'].map((h) => <th key={h} className="px-3 py-2 font-medium">{h}</th>)}</tr>
          </thead>
          <tbody>
            {shown.map((c) => (
              <tr key={c.id} className="cursor-pointer border-b border-slate-100 last:border-0 hover:bg-slate-50" onClick={() => setOpenId(c.id)}>
                <td className="px-3 py-2 font-medium">{c.name}</td>
                <td className="px-3 py-2">{c.company}</td>
                <td className="px-3 py-2 text-slate-500">{c.email}</td>
                <td className="px-3 py-2 text-slate-500">{c.phone ?? '—'}</td>
                <td className="px-3 py-2 text-slate-500">{c.lastContactedAt ? fmtDate(c.lastContactedAt) : '—'}</td>
              </tr>
            ))}
          </tbody>
        </table>
        {shown.length === 0 && <div className="p-4"><Empty>No contacts found.</Empty></div>}
      </div>
      {creating && <NewContact onClose={() => setCreating(false)} />}
      {open && <ContactDrawer contact={open} onClose={() => setOpenId(undefined)} />}
    </div>
  );
}

type FeedItem = { at: string; badge: string; tone: 'slate' | 'indigo' | 'green' | 'amber'; text: string; sub?: string };

function ContactDrawer({ contact, onClose }: { contact: Contact; onClose: () => void }) {
  const { deals, activities, emails, addNote } = useStore();
  const [note, setNote] = useState('');

  const feed: FeedItem[] = [
    ...contact.notes.map((n) => {
      const p = parseNote(n);
      return { at: p.at, badge: 'Note', tone: 'amber' as const, text: p.text };
    }),
    ...deals.filter((d) => d.contactId === contact.id).map((d) => ({
      at: d.updatedAt, badge: 'Deal', tone: 'indigo' as const, text: d.title, sub: `${d.stage} · ${money(d.value)}`,
    })),
    ...activities.filter((a) => a.contactId === contact.id).map((a) => ({
      at: a.dueDate, badge: a.type, tone: 'green' as const, text: a.subject, sub: a.completed ? 'Completed' : 'Scheduled',
    })),
    ...emails.filter((e) => e.contactId === contact.id).map((e) => ({
      at: e.timestamp, badge: 'Email', tone: 'slate' as const, text: e.subject, sub: e.direction === 'inbound' ? 'Received' : 'Sent',
    })),
  ].sort((a, b) => b.at.localeCompare(a.at)); // undated (legacy) notes sort last

  return (
    <Drawer title={contact.name} onClose={onClose}>
      <div className="mb-5 space-y-0.5 text-sm text-slate-600">
        <div>{contact.company}</div>
        <div>{contact.email}</div>
        {contact.phone && <div>{contact.phone}</div>}
        <div className="text-slate-400">Last contacted: {contact.lastContactedAt ? fmtDate(contact.lastContactedAt) : 'never'}</div>
      </div>

      <Section title="Quick note">
        <form
          className="flex gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            if (!note.trim()) return;
            addNote(contact.id, note.trim());
            setNote('');
          }}
        >
          <input className="input" placeholder="Add a note…" value={note} onChange={(e) => setNote(e.target.value)} />
          <button className="btn btn-primary">Add</button>
        </form>
      </Section>

      <Section title="Timeline">
        {feed.length === 0 ? <Empty>Nothing yet.</Empty> : (
          <ul className="space-y-3">
            {feed.map((f, i) => (
              <li key={i} className="text-sm">
                <div className="flex items-center gap-2">
                  <Badge tone={f.tone}>{f.badge}</Badge>
                  <span className="text-xs text-slate-400">{f.at ? fmtDateTime(f.at) : ''}</span>
                </div>
                <div className="mt-0.5">{f.text}</div>
                {f.sub && <div className="text-xs text-slate-500">{f.sub}</div>}
              </li>
            ))}
          </ul>
        )}
      </Section>
    </Drawer>
  );
}

function NewContact({ onClose }: { onClose: () => void }) {
  const { addContact } = useStore();
  const [f, setF] = useState({ name: '', email: '', company: '', phone: '' });
  const set = (k: keyof typeof f) => (e: { target: { value: string } }) => setF({ ...f, [k]: e.target.value });
  return (
    <Modal title="New Contact" onClose={onClose}>
      <form
        className="space-y-3"
        onSubmit={(e) => {
          e.preventDefault();
          addContact({ ...f, phone: f.phone || undefined });
          onClose();
        }}
      >
        <Field label="Name"><input className="input" required autoFocus value={f.name} onChange={set('name')} /></Field>
        <Field label="Email"><input className="input" type="email" required value={f.email} onChange={set('email')} /></Field>
        <Field label="Company"><input className="input" required value={f.company} onChange={set('company')} /></Field>
        <Field label="Phone"><input className="input" value={f.phone} onChange={set('phone')} /></Field>
        <div className="flex justify-end gap-2 pt-1">
          <button type="button" className="btn" onClick={onClose}>Cancel</button>
          <button className="btn btn-primary">Create</button>
        </div>
      </form>
    </Modal>
  );
}
