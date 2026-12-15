import { useState } from 'react';
import { useStore } from '../store';
import { ACTIVITY_TYPES, type Activity } from '../types';
import { fmtDateTime, sameDay, startOfDay, toLocalInput } from '../lib';
import { Empty, Field, Modal, PageHeader } from '../components/ui';

type View = 'list' | 'week' | 'month';

export default function Activities() {
  const { activities, contacts, toggleActivity } = useStore();
  const [view, setView] = useState<View>('list');
  const [anchor, setAnchor] = useState(() => startOfDay(new Date()));
  const [editing, setEditing] = useState<Activity | 'new'>();

  const contactName = (id?: string) => contacts.find((c) => c.id === id)?.name;
  const today = startOfDay(new Date());
  const sorted = [...activities].sort((a, b) => a.dueDate.localeCompare(b.dueDate));
  const day = (a: Activity) => startOfDay(new Date(a.dueDate)).getTime();
  const groups: [string, Activity[]][] = [
    ['Overdue', sorted.filter((a) => !a.completed && day(a) < today.getTime())],
    ['Today', sorted.filter((a) => !a.completed && day(a) === today.getTime())],
    ['Upcoming', sorted.filter((a) => !a.completed && day(a) > today.getTime())],
    ['Completed', sorted.filter((a) => a.completed)],
  ];

  const row = (a: Activity) => (
    <li key={a.id} className="flex items-center gap-3 px-3 py-2 text-sm">
      <input type="checkbox" className="h-4 w-4 cursor-pointer" checked={a.completed} onChange={() => toggleActivity(a.id)} aria-label="Mark complete" />
      <button className={`flex-1 text-left ${a.completed ? 'text-slate-400 line-through' : ''}`} onClick={() => setEditing(a)}>
        <span className="font-medium">{a.subject}</span>
        <span className="text-slate-500"> · {a.type}{contactName(a.contactId) ? ` · ${contactName(a.contactId)}` : ''}</span>
      </button>
      <span className="text-xs text-slate-500">{fmtDateTime(a.dueDate)}</span>
    </li>
  );

  return (
    <div>
      <PageHeader title="Activities">
        <div className="flex overflow-hidden rounded-md border border-slate-300">
          {(['list', 'week', 'month'] as View[]).map((v) => (
            <button key={v} className={`px-3 py-1.5 text-sm capitalize ${view === v ? 'bg-indigo-600 text-white' : 'bg-white text-slate-600 hover:bg-slate-50'}`} onClick={() => setView(v)}>
              {v === 'list' ? 'To-Do' : v}
            </button>
          ))}
        </div>
        <button className="btn btn-primary" onClick={() => setEditing('new')}>+ New Activity</button>
      </PageHeader>

      {view === 'list' ? (
        <div className="space-y-4">
          {groups.map(([name, items]) => (
            <div key={name}>
              <h3 className={`mb-1 text-xs font-semibold uppercase tracking-wide ${name === 'Overdue' && items.length ? 'text-red-600' : 'text-slate-500'}`}>{name} ({items.length})</h3>
              <div className="card">
                {items.length ? <ul className="divide-y divide-slate-100">{items.map(row)}</ul> : <div className="p-3"><Empty>Nothing here.</Empty></div>}
              </div>
            </div>
          ))}
        </div>
      ) : (
        <Calendar view={view} anchor={anchor} setAnchor={setAnchor} activities={sorted} onPick={setEditing} />
      )}

      {editing && <ActivityForm activity={editing === 'new' ? undefined : editing} onClose={() => setEditing(undefined)} />}
    </div>
  );
}

function Calendar({ view, anchor, setAnchor, activities, onPick }: {
  view: 'week' | 'month';
  anchor: Date;
  setAnchor: (d: Date) => void;
  activities: Activity[];
  onPick: (a: Activity) => void;
}) {
  const first = view === 'week'
    ? new Date(anchor.getFullYear(), anchor.getMonth(), anchor.getDate() - anchor.getDay())
    : (() => { const m = new Date(anchor.getFullYear(), anchor.getMonth(), 1); m.setDate(1 - m.getDay()); return m; })();
  const count = view === 'week' ? 7 : 42;
  const days = Array.from({ length: count }, (_, i) => new Date(first.getFullYear(), first.getMonth(), first.getDate() + i));
  const step = (n: number) =>
    setAnchor(view === 'week'
      ? new Date(anchor.getFullYear(), anchor.getMonth(), anchor.getDate() + 7 * n)
      : new Date(anchor.getFullYear(), anchor.getMonth() + n, 1));
  const title = anchor.toLocaleDateString('en-US', view === 'month' ? { month: 'long', year: 'numeric' } : { month: 'short', day: 'numeric', year: 'numeric' });

  return (
    <div>
      <div className="mb-3 flex items-center gap-2">
        <button className="btn" onClick={() => step(-1)}>‹</button>
        <button className="btn" onClick={() => setAnchor(startOfDay(new Date()))}>Today</button>
        <button className="btn" onClick={() => step(1)}>›</button>
        <span className="ml-2 text-sm font-medium">{view === 'week' ? 'Week of ' : ''}{title}</span>
      </div>
      <div className="card grid grid-cols-7 overflow-hidden text-xs">
        {['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'].map((d) => <div key={d} className="border-b border-slate-200 bg-slate-50 px-2 py-1 font-medium text-slate-500">{d}</div>)}
        {days.map((d) => {
          const items = activities.filter((a) => sameDay(new Date(a.dueDate), d));
          const dim = view === 'month' && d.getMonth() !== anchor.getMonth();
          return (
            <div key={d.toISOString()} className={`border-b border-r border-slate-100 p-1 ${view === 'week' ? 'min-h-48' : 'min-h-24'} ${dim ? 'bg-slate-50 text-slate-300' : ''}`}>
              <div className={`mb-1 inline-block rounded px-1 ${sameDay(d, new Date()) ? 'bg-indigo-600 text-white' : ''}`}>{d.getDate()}</div>
              {items.map((a) => (
                <button key={a.id} onClick={() => onPick(a)} className={`mb-0.5 block w-full truncate rounded px-1 py-0.5 text-left ${a.completed ? 'bg-slate-100 text-slate-400 line-through' : 'bg-indigo-50 text-indigo-700'}`}>
                  {a.subject}
                </button>
              ))}
            </div>
          );
        })}
      </div>
    </div>
  );
}

function ActivityForm({ activity, onClose }: { activity?: Activity; onClose: () => void }) {
  const { contacts, deals, addActivity, updateActivity } = useStore();
  const [f, setF] = useState({
    type: activity?.type ?? ACTIVITY_TYPES[0],
    subject: activity?.subject ?? '',
    dueDate: toLocalInput(activity?.dueDate ?? new Date(Date.now() + 3_600_000).toISOString()),
    contactId: activity?.contactId ?? '',
    dealId: activity?.dealId ?? '',
  });
  const set = (k: keyof typeof f) => (e: { target: { value: string } }) => setF({ ...f, [k]: e.target.value });
  return (
    <Modal title={activity ? 'Edit Activity' : 'New Activity'} onClose={onClose}>
      <form
        className="space-y-3"
        onSubmit={(e) => {
          e.preventDefault();
          const data = { type: f.type, subject: f.subject, dueDate: new Date(f.dueDate).toISOString(), contactId: f.contactId || undefined, dealId: f.dealId || undefined };
          if (activity) updateActivity(activity.id, data);
          else addActivity(data);
          onClose();
        }}
      >
        <Field label="Type">
          <select className="input" value={f.type} onChange={set('type')}>{ACTIVITY_TYPES.map((t) => <option key={t}>{t}</option>)}</select>
        </Field>
        <Field label="Subject"><input className="input" required autoFocus value={f.subject} onChange={set('subject')} /></Field>
        <Field label="Due"><input className="input" type="datetime-local" required value={f.dueDate} onChange={set('dueDate')} /></Field>
        <Field label="Contact">
          <select className="input" value={f.contactId} onChange={set('contactId')}>
            <option value="">—</option>
            {contacts.map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
          </select>
        </Field>
        <Field label="Deal">
          <select className="input" value={f.dealId} onChange={set('dealId')}>
            <option value="">—</option>
            {deals.map((d) => <option key={d.id} value={d.id}>{d.title}</option>)}
          </select>
        </Field>
        <div className="flex justify-end gap-2 pt-1">
          <button type="button" className="btn" onClick={onClose}>Cancel</button>
          <button className="btn btn-primary">Save</button>
        </div>
      </form>
    </Modal>
  );
}
