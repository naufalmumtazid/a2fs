'use client';

import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { useEffect, useMemo, useState } from 'react';
import { useMarketData } from '@/context/MarketProvider';
import Win from '@/components/Win';
import { NEWS } from '@/data/news';
import { nf, pct, sg, clsOf } from '@/lib/format';
import type { Stock, Candle } from '@/types/market';
import Chart from '@/components/Chart';
import { backendUrl } from '@/lib/backend';

type DashboardRow = Stock & { chg: number };
type RawCandle = Record<string, unknown>;
type RawIndex = { code: string; name: string; candles?: RawCandle[] | null; error?: string };
type IndexState =
  | { status: 'loading' }
  | { status: 'error'; message: string }
  | { status: 'ok'; items: RawIndex[] };

// Endpoint indeks. Kalau backend belum punya route ini (404), dipakai cadangan: ambil harga per kode indeks
// lewat endpoint harga yang sudah ada. Sesuaikan kode indeks dengan yang tersimpan di database kamu.
const INDEX_ENDPOINT = 'market/indices';
const INDEX_CODES: [string, string][] = [['JCI', 'IDX Composite']];

async function loadIndices(): Promise<RawIndex[]> {
  const res = await fetch(backendUrl(INDEX_ENDPOINT), { cache: 'no-store' });
  if (res.ok) {
    const data = await res.json();
    return (Array.isArray(data) ? data : data?.data || []) as RawIndex[];
  }
  if (res.status !== 404) throw new Error(`HTTP ${res.status}`);
  return Promise.all(
    INDEX_CODES.map(async ([code, name]): Promise<RawIndex> => {
      try {
        const r = await fetch(`${backendUrl(`daytrade/prices/${encodeURIComponent(code)}`)}?limit=250`, { cache: 'no-store' });
        if (!r.ok) return { code, name, candles: [], error: `HTTP ${r.status} for daytrade/prices/${code}` };
        const d = await r.json();
        return { code, name, candles: (d.data || []) as RawCandle[] };
      } catch (e) {
        return { code, name, candles: [], error: (e as Error).message };
      }
    })
  );
}

const toNum = (v: unknown) => {
  const n = Number(v);
  return Number.isFinite(n) ? n : null;
};

// Backend bisa mengirim angka sebagai string (NUMERIC) dan tanggal dengan nama field berbeda.
// Di sini semuanya dinormalkan ke bentuk Candle: time (ms), open, high, low, close, volume.
function normalizeCandles(raw: RawCandle[] | null | undefined): Candle[] {
  return (raw || [])
    .map((x) => {
      const t = x.time ?? x.trade_date ?? x.date ?? x.t ?? x.timestamp;
      const time = typeof t === 'number' ? (t < 1e12 ? t * 1000 : t) : new Date(String(t)).getTime();
      const close = toNum(x.close ?? x.c);
      if (close == null || !Number.isFinite(time)) return null;
      return {
        time,
        open: toNum(x.open ?? x.o) ?? close,
        high: toNum(x.high ?? x.h) ?? close,
        low: toNum(x.low ?? x.l) ?? close,
        close,
        volume: toNum(x.volume ?? x.v) ?? 0,
      } as Candle;
    })
    .filter((x): x is Candle => x !== null)
    .sort((a, b) => a.time - b.time);
}

export default function DashboardView() {
  const { stocks, loading, error } = useMarketData();
  const router = useRouter();
  const open = (code: string) => router.push('/stock/' + code);
  const rows = useMemo(() => stocks.map((s) => ({ ...s, chg: pct(s.price, s.prev) })), [stocks]);
  const gain = [...rows].sort((a, b) => b.chg - a.chg).slice(0, 5);
  const lose = [...rows].sort((a, b) => a.chg - b.chg).slice(0, 5);
  const [indexState, setIndexState] = useState<IndexState>({ status: 'loading' });

  useEffect(() => {
    let active = true;
    loadIndices()
      .then((items) => { if (active) setIndexState({ status: 'ok', items }); })
      .catch((err: Error) => {
        if (active) setIndexState({ status: 'error', message: err.message || 'Request failed' });
      });
    return () => { active = false; };
  }, []);

  const indices = useMemo(
    () => (indexState.status === 'ok' ? indexState.items.map((i) => ({ ...i, candles: normalizeCandles(i.candles) })) : []),
    [indexState]
  );

  const table = (title: string, list: DashboardRow[]) => (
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

      {indexState.status === 'loading' && <div className="win p-3 dim">Loading indices…</div>}
      {indexState.status === 'error' && <div className="win p-3 down">Index data failed to load: {indexState.message}</div>}
      {indexState.status === 'ok' && !indices.length && <div className="win p-3 dim">The backend returned no index data.</div>}

      <div className="grid gap-1" style={{ gridTemplateColumns: 'repeat(auto-fit, minmax(240px, 1fr))' }}>
        {indices.map((index) => {
          const candles = index.candles;
          const closes = candles.map((c) => c.close);
          const volumes = candles.map((c) => c.volume);
          const last = closes[closes.length - 1];
          const prev = closes[closes.length - 2];
          const change = last != null && prev ? ((last - prev) / prev) * 100 : 0;
          return (
            <Win
              key={index.code}
              title={index.name}
              right={<span className={clsOf(change, 0)}>{last != null ? nf(last) + ' ' : ''}{sg(change)}%</span>}
            >
              {candles.length > 1 ? (
                <div style={{ padding: 4 }}>
                  <Chart key={index.code} c={closes} v={volumes} candles={candles} step={1} h={180} vol={false} />
                </div>
              ) : (
                <div className="p-4 dim">{index.error || 'No valid candle data for this index.'}</div>
              )}
            </Win>
          );
        })}
      </div>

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