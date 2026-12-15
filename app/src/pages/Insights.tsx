import { useStore } from '../store';
import { STAGES, STAGE_PROBABILITY } from '../types';
import { money } from '../lib';
import { PageHeader } from '../components/ui';

export default function Insights() {
  const { deals } = useStore();
  const open = deals.filter((d) => d.stage !== 'Won' && d.stage !== 'Lost');
  const won = deals.filter((d) => d.stage === 'Won');
  const lost = deals.filter((d) => d.stage === 'Lost');

  const pipeline = open.reduce((s, d) => s + d.value, 0);
  const forecast = open.reduce((s, d) => s + d.value * STAGE_PROBABILITY[d.stage], 0);
  const closed = won.length + lost.length;
  const winRate = closed ? won.length / closed : 0;
  const revenue = won.reduce((s, d) => s + d.value, 0);

  const byStage = STAGES.map((s) => ({ stage: s, count: deals.filter((d) => d.stage === s).length, value: deals.filter((d) => d.stage === s).reduce((t, d) => t + d.value, 0) }));
  const maxCount = Math.max(1, ...byStage.map((b) => b.count));

  const owners = [...new Set(deals.map((d) => d.owner))].map((owner) => {
    const w = won.filter((d) => d.owner === owner);
    return { owner, won: w.length, revenue: w.reduce((s, d) => s + d.value, 0) };
  }).sort((a, b) => b.revenue - a.revenue);

  const cards: [string, string, string?][] = [
    ['Pipeline value', money(pipeline), `${open.length} open deals`],
    ['Weighted forecast', money(forecast), 'By stage probability'],
    ['Win rate', closed ? `${Math.round(winRate * 100)}%` : '—', `${won.length} won / ${lost.length} lost`],
    ['Revenue won', money(revenue), `${won.length} deals`],
  ];

  return (
    <div>
      <PageHeader title="Insights" />
      <div className="mb-5 grid grid-cols-2 gap-4 lg:grid-cols-4">
        {cards.map(([label, value, sub]) => (
          <div key={label} className="card p-4">
            <div className="text-xs font-medium uppercase tracking-wide text-slate-500">{label}</div>
            <div className="mt-1 text-2xl font-semibold">{value}</div>
            <div className="text-xs text-slate-400">{sub}</div>
          </div>
        ))}
      </div>

      <div className="grid gap-4 lg:grid-cols-2">
        <div className="card p-4">
          <h2 className="mb-3 text-sm font-semibold">Deals by stage</h2>
          <div className="space-y-2">
            {byStage.map((b) => (
              <div key={b.stage} className="flex items-center gap-3 text-sm">
                <div className="w-28 shrink-0 text-slate-600">{b.stage}</div>
                <div className="h-4 flex-1 rounded bg-slate-100">
                  <div
                    className={`h-4 rounded ${b.stage === 'Won' ? 'bg-green-500' : b.stage === 'Lost' ? 'bg-red-400' : 'bg-indigo-500'}`}
                    style={{ width: `${(b.count / maxCount) * 100}%` }}
                  />
                </div>
                <div className="w-24 shrink-0 text-right text-xs text-slate-500">{b.count} · {money(b.value)}</div>
              </div>
            ))}
          </div>
        </div>

        <div className="card p-4">
          <h2 className="mb-3 text-sm font-semibold">Team performance</h2>
          <table className="w-full text-left text-sm">
            <thead className="text-xs uppercase text-slate-500">
              <tr><th className="pb-2 font-medium">Owner</th><th className="pb-2 font-medium">Won</th><th className="pb-2 text-right font-medium">Revenue</th></tr>
            </thead>
            <tbody>
              {owners.map((o) => (
                <tr key={o.owner} className="border-t border-slate-100">
                  <td className="py-2">{o.owner}</td>
                  <td className="py-2">{o.won}</td>
                  <td className="py-2 text-right font-medium">{money(o.revenue)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  );
}
