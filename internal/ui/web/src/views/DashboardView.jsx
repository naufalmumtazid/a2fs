'use client';

import { useState, useMemo, useEffect } from 'react';
import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { useMarketData } from '@/context/MarketProvider';
import Win from '@/components/Win';
import Chart from '@/components/Chart';
import Ranges from '@/components/Ranges';
import { INDICES, RANGES } from '@/data/stocks';
import { NEWS } from '@/data/news';
import { series } from '@/data/generators';
import { nf, f2, pct, sg, clsOf } from '@/lib/format';

// Kode awal untuk 8 chart. Semuanya bisa diganti lewat input di tiap panel.
const PANEL_H = 230; // tinggi tiap panel chart (px), header + chart
const DEFAULT_CODES = ['JCI', 'LQ45', 'BBCA', 'BBRI', 'BMRI', 'TLKM', 'ASII', 'GOTO'];

function MoversTable({ title, list, onOpen }) {
  return (
    <Win title={title}>
      <table>
        <tbody>
          {list.map((s) => (
            <tr key={s.code} className="cursor-pointer" onClick={() => onOpen(s.code)}>
              <td className="l cy">{s.code}</td>
              <td>{nf(s.price)}</td>
              <td className={clsOf(s.chg, 0)}>{sg(s.chg)}%</td>
            </tr>
          ))}
        </tbody>
      </table>
    </Win>
  );
}

// Input pencarian kode. Mengetik kode yang valid (atau memilih dari saran) langsung mengganti chart.
function SymbolInput({ value, lookup, onPick }) {
  const [draft, setDraft] = useState(value);

  const tryCommit = (text) => {
    const hit = lookup.get(text.trim().toUpperCase());
    if (hit) onPick(hit.code);
  };

  return (
    <input
      list="symbol-options"
      value={draft}
      spellCheck={false}
      autoComplete="off"
      placeholder="Cari kode"
      aria-label="Kode emiten"
      onFocus={(e) => e.target.select()}
      onChange={(e) => {
        setDraft(e.target.value);
        tryCommit(e.target.value);
      }}
      onBlur={() => setDraft(value)} // kalau input tidak valid, kembalikan ke kode aktif
      onKeyDown={(e) => e.key === 'Enter' && e.currentTarget.blur()}
      className="cy font-semibold bg-transparent outline-none w-full min-w-0 border-b border-transparent focus:border-[#9a9a9a]"
    />
  );
}

function ChartPanel({ code, lookup, rg, onPick }) {
  const entry = lookup.get(code.toUpperCase());
  const [, n, st] = RANGES.find((r) => r[0] === rg);

  const ser = useMemo(
    () => (entry ? series(entry.code, entry.price, n, st) : null),
    [entry?.code, Math.round(entry?.price ?? 0), rg]
  );

  const ch = entry ? entry.price - entry.prev : 0;
  const c = clsOf(ch, 0);
  const fmt = entry?.isIndex ? f2 : nf;

  const [candles, setCandles] = useState([]);
  useEffect(() => {
    if (!entry || entry.isIndex) { setCandles([]); return; }
    const range = rg === '1M' ? '1mo' : rg === '3M' ? '3mo' : rg === '6M' ? '6mo' : rg === '1Y' ? '1y' : rg === '5Y' ? '5y' : '10y';
    let active = true;
    fetch(`/api/yahoo/${entry.code}?range=${range}&interval=${st >= 7 ? '1wk' : '1d'}`)
      .then((r) => r.ok ? r.json() : Promise.reject())
      .then((d) => { if (active) setCandles(d.candles || []); })
      .catch(() => { if (active) setCandles([]); });
    return () => { active = false; };
  }, [entry?.code, rg, entry?.isIndex, st]);

  return (
    <div className="win min-w-0 flex flex-col overflow-hidden" style={{ height: PANEL_H }}>
      <div className="flex items-center gap-2 px-2 py-1 border-b border-[var(--line)] shrink-0">
        <div className="w-28 shrink-0">
          <SymbolInput value={code} lookup={lookup} onPick={onPick} />
        </div>
        {entry && (
          <div className={'ml-auto text-right ' + c}>
            {fmt(entry.price)} <span>{sg(pct(entry.price, entry.prev))}%</span>
          </div>
        )}
      </div>
      <div className="relative flex-1 min-h-0 overflow-hidden p-1">
        {ser ? (
          <Chart key={entry.code + rg} c={ser.c} v={ser.v} candles={candles} step={st} h={150} vol={false} />
        ) : (
          <div className="dim p-6 text-center">Kode "{code}" tidak ditemukan</div>
        )}
      </div>
    </div>
  );
}

export default function DashboardView() {
  const { stocks, idx } = useMarketData();
  const router = useRouter();
  const onOpen = (code) => router.push('/stock/' + code);

  const [rg, setRg] = useState('6M');
  const [codes, setCodes] = useState(DEFAULT_CODES);
  const setCode = (i, code) => setCodes((prev) => prev.map((c, j) => (j === i ? code : c)));

  // Semua kode yang bisa dicari: indeks + saham.
  const lookup = useMemo(() => {
    const m = new Map();
    INDICES.forEach((x, i) =>
      m.set(x[0].toUpperCase(), { code: x[0], price: i === 0 ? idx : x[1], prev: x[2], isIndex: true })
    );
    stocks.forEach((s) => m.set(s.code.toUpperCase(), { code: s.code, price: s.price, prev: s.prev }));
    return m;
  }, [stocks, idx]);

  const rows = useMemo(() => stocks.map((s) => ({ ...s, chg: pct(s.price, s.prev) })), [stocks]);
  const gain = [...rows].sort((a, b) => b.chg - a.chg).slice(0, 5);
  const lose = [...rows].sort((a, b) => a.chg - b.chg).slice(0, 5);

  return (
    <div className="flex-1 scroll p-1 grid grid-cols-1 auto-rows-max gap-1 content-start">
      <datalist id="symbol-options">
        {[...lookup.values()].map((o) => (
          <option key={o.code} value={o.code} />
        ))}
      </datalist>

      {/* 1. Delapan chart (2 baris x 4 kolom di layar lebar) */}
      <div className="win min-w-0">
        <div className="wt items-center">
          <span>Charts</span>
          <Ranges value={rg} onChange={setRg} />
        </div>
        <div className="p-1 grid gap-1 grid-cols-4">
          {codes.map((code, i) => (
            <ChartPanel key={i} code={code} lookup={lookup} rg={rg} onPick={(c) => setCode(i, c)} />
          ))}
        </div>
      </div>

      {/* 2. Top gainers & losers bersisian */}
      <div className="grid gap-1" style={{ gridTemplateColumns: 'repeat(auto-fit, minmax(320px, 1fr))' }}>
        <MoversTable title="Top gainers" list={gain} onOpen={onOpen} />
        <MoversTable title="Top losers" list={lose} onOpen={onOpen} />
      </div>

      {/* 3. News */}
      <Win title="Latest news" right={<Link href="/news" className="cy">View all</Link>}>
        <ul>
          {NEWS.slice(0, 6).map((n) => (
            <li key={n.id} className="px-3 py-2 border-b border-[var(--line)]">
              <div className="text-white">{n.title}</div>
              <div className="dim">{n.src} · {n.time}</div>
            </li>
          ))}
        </ul>
      </Win>
    </div>
  );
}