'use client';

import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { useMemo } from 'react';
import { useMarketData } from '@/context/MarketProvider';
import Win from '@/components/Win';
import { NEWS } from '@/data/news';
import { nf, pct, sg, clsOf } from '@/lib/format';

export default function DashboardView() {
  const { stocks, loading, error } = useMarketData();
  const router = useRouter();
  const open = (code) => router.push('/stock/' + code);
  const rows = useMemo(() => stocks.map((s) => ({ ...s, chg: pct(s.price, s.prev) })), [stocks]);
  const gain = [...rows].sort((a, b) => b.chg - a.chg).slice(0, 5);
  const lose = [...rows].sort((a, b) => a.chg - b.chg).slice(0, 5);

  const table = (title, list) => (
    <Win title={title}>
      <table><tbody>{list.map((s) => (
        <tr key={s.code} className="cursor-pointer" onClick={() => open(s.code)}>
          <td className="l cy">{s.code}</td><td>{nf(s.price)}</td>
          <td className={clsOf(s.chg, 0)}>{sg(s.chg)}%</td>
        </tr>
      ))}</tbody></table>
      {!list.length && <div className="p-3 dim">No market data available.</div>}
    </Win>
  );

  return (
    <div className="flex-1 scroll p-1 grid grid-cols-1 auto-rows-max gap-1 content-start">
      {loading && <div className="win p-3 dim">Loading market data…</div>}
      {error && <div className="win p-3 down">{error}</div>}
      <div className="grid gap-1" style={{ gridTemplateColumns: 'repeat(auto-fit, minmax(320px, 1fr))' }}>
        {table('Top gainers', gain)}
        {table('Top losers', lose)}
      </div>
      <Win title="Latest news" right={<Link href="/news" className="cy">View all</Link>}>
        <ul>{NEWS.slice(0, 6).map((n) => (
          <li key={n.id} className="px-3 py-2 border-b border-[var(--line)]">
            <div className="text-white">{n.title}</div><div className="dim">{n.src} · {n.time}</div>
          </li>
        ))}</ul>
      </Win>
    </div>
  );
}