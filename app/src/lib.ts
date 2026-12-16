export const money = (n: number) =>
  n.toLocaleString('en-US', { style: 'currency', currency: 'USD', maximumFractionDigits: 0 });

export const fmtDate = (iso: string) =>
  new Date(iso).toLocaleDateString('en-US', { month: 'short', day: 'numeric' });

export const fmtDateTime = (iso: string) =>
  new Date(iso).toLocaleString('en-US', { month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit' });

export const startOfDay = (d: Date) => new Date(d.getFullYear(), d.getMonth(), d.getDate());

export const sameDay = (a: Date, b: Date) => startOfDay(a).getTime() === startOfDay(b).getTime();

/** <input type="datetime-local"> value from an ISO string, in local time. */
export const toLocalInput = (iso: string) => {
  const d = new Date(iso);
  const p = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}T${p(d.getHours())}:${p(d.getMinutes())}`;
};

export const parseNote = (n: string) => {
  const i = n.indexOf('|');
  return i > 0 ? { at: n.slice(0, i), text: n.slice(i + 1) } : { at: '', text: n };
};

const pick = <T,>(a: T[]): T => a[Math.floor(Math.random() * a.length)];

/** Random but plausible lead for demos. */
export function randomLead() {
  const first = pick(['Harry', 'Ron', 'Ginny', 'Cedric', 'Cho', 'Dean', 'Seamus', 'Oliver', 'Minerva', 'Severus', 'Sirius', 'Remus']);
  const last = pick(['Diggory', 'Chang', 'Thomas', 'Finnigan', 'Wood', 'McGonagall', 'Snape', 'Black', 'Lupin', 'Bones', 'Abbott']);
  const company = `${pick(['Nimbus', 'Firebolt', 'Phoenix', 'Gryffin', 'Hollow', 'Diagon', 'Hogsmeade', 'Platform'])} ${pick(['Brooms', 'Potions', 'Apothecary', 'Sweets', 'Owlery', 'Press', 'Healers'])}`;
  const domain = company.toLowerCase().replace(/[^a-z]/g, '') + '.example.com';
  return {
    name: `${first} ${last}`,
    company,
    email: `${first}.${last}${Math.floor(Math.random() * 90 + 10)}@${domain}`.toLowerCase(),
    source: pick(['Web', 'Referral', 'Cold Outreach'] as const),
    status: 'New' as const,
  };
}
