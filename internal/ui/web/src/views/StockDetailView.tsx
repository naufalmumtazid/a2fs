'use client';

import { useCallback, useEffect, useMemo, useRef, useState, type CSSProperties, type ReactNode, type UIEvent } from 'react';
import { createPortal } from 'react-dom';
import Link from 'next/link';
import { useParams, useRouter } from 'next/navigation';
import { useMarketData } from '@/context/MarketProvider';
import Win from '@/components/Win';
import Chart from '@/components/Chart';
import Ranges from '@/components/Ranges';
import NewsItem from '@/components/NewsItem';
import { RANGES } from '@/data/stocks';
import { NEWS } from '@/data/news';
import { nf, f2, pct, sg, clsOf } from '@/lib/format';
import { backendUrl } from '@/lib/backend';
import type { Stock, Candle, Filing, Fact } from '@/types/market';

/* ------------------------------------------------------------------ */
/* Types & helpers                                                     */
/* ------------------------------------------------------------------ */

type DayMode = 'D' | 'W' | 'M';
type Section = 'income_statement' | 'cash_flow' | 'balance_sheet' | 'notes' | 'unmapped';
type PeriodMode = 'A' | 'Q';
type DayRow = Candle & { prev: number; change: number; pct: number };
type Cells = Record<string, Fact>;
// Pohon: concept (master) -> anak per dimension -> (kalau ada beberapa axis) cucu, dst.
type PNode = { key: string; label: string; full: string; unit: string; cells: Cells; children: PNode[] };
type FlatRow = { key: string; label: string; full: string; unit: string; cells: Cells; depth: number; count: number };

const DAY_MODES: [DayMode, string][] = [['D', 'Daily'], ['W', 'Weekly'], ['M', 'Monthly']];
const PERIOD_MODES: [PeriodMode, string][] = [['A', 'Annual'], ['Q', 'Quarterly']];
const EMPTY_CANDLES: Candle[] = [];
const EMPTY_FILINGS: Filing[] = [];
const EMPTY_FACTS: Record<string, Fact[]> = {};
const SECTIONS: [Section, string][] = [
  ['income_statement', 'Income Statement'],
  ['cash_flow', 'Cash Flow'],
  ['balance_sheet', 'Balance Sheet'],
  ['notes', 'Notes'],
  ['unmapped', 'Unmapped'],
];
const BG = 'var(--panel, #0b0f14)';
// Container scroll: ditulis inline (bukan class) supaya pasti terbatas oleh tinggi parent flex dan bisa di-scroll.
const SCROLL: CSSProperties = { flex: '1 1 0', minHeight: 0, overflow: 'auto' };
// "ifrs-full:RevenueFromContract" -> "Revenue From Contract"
const prettyConcept = (c: string) =>
  c.replace(/^[^:]*:/, '').replace(/_/g, ' ').replace(/([a-z0-9])([A-Z])/g, '$1 $2').replace(/([A-Z]+)([A-Z][a-z])/g, '$1 $2');
const dstr = (t: number) => new Date(t).toISOString().slice(0, 10);

// Kategori mentah dari backend -> section di UI.
function normalizeCategory(category: string, fact: Fact): Section {
  if (category === 'income_statement') return 'income_statement';
  if (category === 'balance_sheet') return 'balance_sheet';
  if (category === 'cash_flow') return 'cash_flow';
  if (category === 'notes_breakdown' || category === 'equity_changes') return 'notes';
  if (category === 'notes_or_unmapped') {
    const concept = fact.concept.toLowerCase();
    if (fact.dimension || concept.includes('note') || concept.includes('disclosure')) return 'notes';
    return 'unmapped';
  }
  return 'unmapped';
}

// Daily / weekly / monthly dari data harian. Hasil: terbaru di atas.
function buildDayRows(candles: Candle[], mode: DayMode): DayRow[] {
  const asc = [...candles].sort((a, b) => a.time - b.time);
  let periods: Candle[];
  if (mode === 'D') {
    periods = asc;
  } else {
    const grouped = new Map<string, Candle[]>();
    asc.forEach((x) => {
      const d = new Date(x.time);
      let key: string;
      if (mode === 'M') key = `${d.getFullYear()}-${d.getMonth() + 1}`;
      else {
        d.setDate(d.getDate() - ((d.getDay() + 6) % 7));
        key = d.toISOString().slice(0, 10);
      }
      const rows = grouped.get(key) || [];
      rows.push(x);
      grouped.set(key, rows);
    });
    periods = [...grouped.values()].map((rows) => {
      const first = rows[0];
      const last = rows[rows.length - 1];
      return {
        time: last.time,
        open: first.open,
        high: Math.max(...rows.map((x) => x.high)),
        low: Math.min(...rows.map((x) => x.low)),
        close: last.close,
        volume: rows.reduce((sum, x) => sum + x.volume, 0),
      } as Candle;
    });
  }
  return periods
    .map((x, i) => {
      const prev = i > 0 ? periods[i - 1].close : x.open;
      return { ...x, prev, change: x.close - prev, pct: prev ? ((x.close - prev) / prev) * 100 : 0 };
    })
    .reverse();
}

// report_type di database: Q1 (3 bulan), H1 (6 bulan), 9M (9 bulan), FY (setahun penuh).
const RANK: Record<string, number> = { Q1: 1, H1: 2, '9M': 3, FY: 4 };
const isAnnualFiling = (f: Filing) => String(f.report_type).toUpperCase() === 'FY';
const periodRank = (f: Filing) => RANK[String(f.report_type).toUpperCase()] ?? 0;
const filingLabel = (f: Filing) => `${f.report_type} ${f.fiscal_year}`;

// Format ringkas ala TradingView: 28.65 T, 4.63 B, 529.10 M, ...
function fmtCompact(v: number): string {
  const a = Math.abs(v);
  const sign = v < 0 ? '−' : '';
  if (a >= 1e12) return sign + (a / 1e12).toFixed(2) + ' T';
  if (a >= 1e9) return sign + (a / 1e9).toFixed(2) + ' B';
  if (a >= 1e6) return sign + (a / 1e6).toFixed(2) + ' M';
  if (a >= 1e3) return sign + (a / 1e3).toFixed(2) + ' K';
  return sign + (Number.isInteger(a) ? String(a) : a.toFixed(2));
}

// Nama concept dinormalisasi (tanpa prefix namespace, huruf kecil, tanpa spasi/simbol) untuk pencocokan aturan.
const norm = (c: string) => c.replace(/^[^:]*:/, '').toLowerCase().replace(/[^a-z0-9]/g, '');

// Aturan induk-anak antar concept. Skema database tidak menyimpan relasi ini, jadi didefinisikan di sini.
// Format: [awalan nama anak, awalan nama induk] (sudah dinormalisasi). Aturan yang tidak ketemu induknya diabaikan.
// Selain itu, concept bernama "...AttributableTo..." otomatis jadi anak dari concept dasarnya (mis. ProfitLoss).
const PARENT_RULES: Record<Section, [string, string][]> = {
  income_statement: [
    ['othercomprehensiveincomeforremeasurementofdefinedbenefit', 'othercomprehensiveincomethatwillnotbereclassified'],
    ['othercomprehensiveincomethatwillnotbereclassified', 'othercomprehensiveincomebeforetax'],
    ['gainslossesoncashflowhedgesbeforetax', 'othercomprehensiveincomethatmaybereclassified'],
    ['othercomprehensiveincomethatmaybereclassified', 'othercomprehensiveincomebeforetax'],
    ['othercomprehensiveincomebeforetax', 'othercomprehensiveincomeaftertax'],
    ['taxonothercomprehensiveincome', 'othercomprehensiveincomeaftertax'],
    ['othercomprehensiveincomeaftertax', 'comprehensiveincome'],
    ['profitlossbeforeincometax', 'profitlossfromcontinuingoperations'],
    ['taxbenefitexpenses', 'profitlossfromcontinuingoperations'],
    ['profitlossfromcontinuingoperations', 'profitloss'],
  ],
  // Titik awal (perkiraan nama concept IDX). Sesuaikan dengan nama concept di datamu.
  balance_sheet: [
    ['cashandcashequivalents', 'currentassets'],
    ['tradereceivables', 'currentassets'],
    ['inventories', 'currentassets'],
    ['currentassets', 'assets'],
    ['noncurrentassets', 'assets'],
    ['propertyplantandequipment', 'noncurrentassets'],
    ['currentliabilities', 'liabilities'],
    ['noncurrentliabilities', 'liabilities'],
    ['equityattributabletoequityownersofparententity', 'equity'],
    ['noncontrollinginterests', 'equity'],
  ],
  cash_flow: [],
  notes: [],
  unmapped: [],
};

// Susun concept (root) menjadi pohon berdasarkan PARENT_RULES.
function nestRoots(roots: PNode[], section: Section): PNode[] {
  const names = roots.map((n) => norm(n.full));
  const rules = PARENT_RULES[section] || [];
  const parent = roots.map((_, i) => {
    const nm = names[i];
    let want: string | null = null;
    const at = nm.indexOf('attributableto');
    if (at > 0) want = nm.slice(0, at);
    else {
      const rule = rules.find(([c]) => nm.startsWith(c));
      if (rule) want = rule[1];
    }
    if (!want) return -1;
    const exact = names.findIndex((x, j) => j !== i && x === want);
    if (exact >= 0) return exact;
    let best = -1;
    names.forEach((x, j) => {
      if (j !== i && x.startsWith(want as string) && (best < 0 || x.length < names[best].length)) best = j;
    });
    return best;
  });
  // Cegah siklus.
  parent.forEach((_, i) => {
    let j = parent[i];
    for (let step = 0; j >= 0 && step <= roots.length; step++) {
      if (j === i) { parent[i] = -1; break; }
      j = parent[j];
    }
  });
  parent.forEach((pi, i) => { if (pi >= 0) roots[pi].children.push(roots[i]); });
  return roots.filter((_, i) => parent[i] < 0);
}

function Chevron({ open }: { open: boolean }) {
  return (
    <svg width="12" height="12" viewBox="0 0 12 12" style={{ display: 'inline-block', marginRight: 8, verticalAlign: 'middle', transform: open ? 'none' : 'rotate(-90deg)', transition: 'transform .12s' }}>
      <path d="M2.5 4.5 L6 8 L9.5 4.5" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" />
    </svg>
  );
}
function Help({ text }: { text: string }) {
  return (
    <span title={text} style={{ display: 'inline-flex', alignItems: 'center', justifyContent: 'center', width: 14, height: 14, marginLeft: 8, borderRadius: '50%', background: 'rgba(255,255,255,.16)', fontSize: 10, lineHeight: 1, cursor: 'help', verticalAlign: 'middle' }}>?</span>
  );
}

// Pecah string dimension jadi bagian-bagian "Axis=Member". Pemisah yang dikenali: | ; ,
const parseDim = (raw: string) => raw.split(/\s*[|;,]\s*(?=[^=|;,]*=)/).map((p) => p.trim()).filter(Boolean);
// "ifrs-full:RetainedEarningsMember" -> "Retained Earnings"
const dimLabel = (part: string) => {
  const member = part.includes('=') ? part.split('=').slice(1).join('=') : part;
  return prettyConcept(member).replace(/\s*Member$/i, '') || part;
};

// Pivot bertingkat: master = concept, anak = dimension. Kolom = filing.
function buildPivot(cols: Filing[], factsBy: Record<string, Fact[]>, section: Section): PNode[] {
  const roots = new Map<string, PNode>();
  const index = new Map<string, PNode>();
  const put = (cells: Cells, id: string, fact: Fact) => {
    const existing = cells[id];
    // Satu filing memuat angka pembanding (tahun lalu); ambil yang periodenya paling baru.
    if (!existing || (fact.end_date || '') > (existing.end_date || '')) cells[id] = fact;
  };
  cols.forEach((f) => {
    const id = String(f.id);
    (factsBy[id] || []).forEach((fact) => {
      if (normalizeCategory(fact.category, fact) !== section) return;
      let node = roots.get(fact.concept);
      if (!node) {
        node = { key: fact.concept, label: prettyConcept(fact.concept), full: fact.concept, unit: '', cells: {}, children: [] };
        roots.set(fact.concept, node);
        index.set(fact.concept, node);
      }
      if (!node.unit && fact.unit) node.unit = fact.unit;
      let target = node;
      if (fact.dimension) {
        let path = fact.concept;
        for (const part of parseDim(fact.dimension)) {
          path += '|' + part;
          let child = index.get(path);
          if (!child) {
            child = { key: path, label: dimLabel(part), full: part, unit: '', cells: {}, children: [] };
            index.set(path, child);
            target.children.push(child);
          }
          target = child;
        }
        if (!target.unit && fact.unit) target.unit = fact.unit;
      }
      put(target.cells, id, fact);
    });
  });
  return nestRoots([...roots.values()], section);
}

// Windowing sederhana supaya tabel ribuan baris tetap ringan.
// Posisi scroll disimpan bersama `reset`: kalau `reset` berubah, posisi dianggap 0 (tanpa setState di effect).
function useVirtual(count: number, rh: number, reset: unknown) {
  const [el, setEl] = useState<HTMLDivElement | null>(null);
  const elRef = useRef<HTMLDivElement | null>(null);
  // Callback ref: simpan node ke ref (untuk dimanipulasi) dan ke state (untuk memicu ResizeObserver).
  const setRef = useCallback((node: HTMLDivElement | null) => {
    elRef.current = node;
    setEl(node);
  }, []);
  const [pos, setPos] = useState<{ top: number; key: unknown }>({ top: 0, key: reset });
  const [vh, setVh] = useState(600);
  const top = Object.is(pos.key, reset) ? pos.top : 0;

  // Ukur tinggi container lewat ResizeObserver (setState hanya di dalam callback).
  useEffect(() => {
    if (!el) return;
    const ro = new ResizeObserver(() => setVh(el.clientHeight));
    ro.observe(el);
    return () => ro.disconnect();
  }, [el]);

  // Kembalikan posisi scroll DOM ke atas saat konteks berganti.
  useEffect(() => {
    if (elRef.current) elRef.current.scrollTop = 0;
  }, [reset]);

  const start = Math.max(0, Math.floor(top / rh) - 10);
  const end = Math.min(count, start + Math.ceil(vh / rh) + 20);
  return {
    ref: setRef,
    start,
    end,
    onScroll: (e: UIEvent<HTMLDivElement>) => setPos({ top: e.currentTarget.scrollTop, key: reset }),
  };
}

/* ------------------------------------------------------------------ */
/* UI kecil: Modal, Seg                                                */
/* ------------------------------------------------------------------ */

function DetailModal({ title, onClose, toolbar, children }: { title: ReactNode; onClose: () => void; toolbar?: ReactNode; children: ReactNode }) {
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => event.key === 'Escape' && onClose();
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [onClose]);

  if (typeof document === 'undefined') return null;
  // Portal ke <body>; dialog dipusatkan dengan top/left 50% + translate.
  return createPortal(
    <>
      <div style={{ position: 'fixed', top: 0, left: 0, right: 0, bottom: 0, zIndex: 60, background: 'rgba(0,0,0,.65)' }} onMouseDown={onClose} />
      <div
        className="win flex flex-col"
        role="dialog"
        aria-modal="true"
        style={{
          position: 'fixed', zIndex: 61, top: '50%', left: '50%', right: 'auto', bottom: 'auto',
          transform: 'translate(-50%, -50%)', margin: 0, width: '92vw', maxWidth: 'none', height: '90vh',
          display: 'grid', gridTemplateRows: 'auto auto minmax(0, 1fr)', overflow: 'hidden',
          boxShadow: '0 12px 40px rgba(0,0,0,.75)',
        }}
      >
        <div className="wt items-center">
          <span>{title}</span>
          <button className="btn" onClick={onClose} aria-label="Close">×</button>
        </div>
        <div className="p-2 flex flex-wrap items-center gap-x-4 gap-y-1 border-b border-[var(--line)]">{toolbar}</div>
        <div style={{ position: 'relative', minHeight: 0, overflow: 'hidden' }}>
          <div style={{ position: 'absolute', top: 0, left: 0, right: 0, bottom: 0, display: 'flex', flexDirection: 'column' }}>{children}</div>
        </div>
      </div>
    </>,
    document.body
  );
}

function Seg<T extends string>({ value, onChange, options }: { value: T; onChange: (v: T) => void; options: readonly (readonly [T, string])[] }) {
  return (
    <div className="flex gap-1">
      {options.map(([k, label]) => (
        <button key={k} className={'btn ' + (value === k ? 'on' : '')} onClick={() => onChange(k)}>{label}</button>
      ))}
    </div>
  );
}

/* ------------------------------------------------------------------ */
/* Daytrade: tabel, sidebar, modal                                     */
/* ------------------------------------------------------------------ */

function DaytradeTable({ rows, compact }: { rows: DayRow[]; compact?: boolean }) {
  const RH = compact ? 22 : 26;
  const { ref, start, end, onScroll } = useVirtual(rows.length, RH, rows);
  const heads = compact ? ['Close', '%', 'Volume'] : ['Open', 'High', 'Low', 'Close', 'Change', '%', 'Volume', 'Value (Rp M)'];
  const cols = heads.length + 1;
  const th = { position: 'sticky' as const, top: 0, background: BG, zIndex: 1 };
  // Mode compact: padding rapat + lebar kolom dikunci supaya semua data muat tanpa scroll horizontal.
  const cs = compact ? { padding: '0 6px', whiteSpace: 'nowrap' as const, fontSize: 11, textAlign: 'right' as const, overflow: 'hidden' } : undefined;
  const left = compact ? { textAlign: 'left' as const } : undefined;
  const widths = ['27%', '20%', '23%', '30%'];

  return (
    <div ref={ref} className="xs scroll" style={compact ? { ...SCROLL, overflowX: 'hidden' } : SCROLL} onScroll={onScroll}>
      {rows.length ? (
        <table className={compact ? undefined : 'fin'} style={{ width: '100%', tableLayout: compact ? 'fixed' : 'auto', borderCollapse: 'collapse' }}>
          {compact && <colgroup>{widths.map((w, i) => <col key={i} style={{ width: w }} />)}</colgroup>}
          <thead>
            <tr>
              <th className="l" style={{ ...th, ...cs, ...left }}>Date</th>
              {heads.map((h) => <th key={h} style={{ ...th, ...cs }}>{h}</th>)}
            </tr>
          </thead>
          <tbody>
            {start > 0 && <tr style={{ height: start * RH }}><td colSpan={cols} /></tr>}
            {rows.slice(start, end).map((x) => {
              const c = clsOf(x.close, x.prev);
              return (
                <tr key={x.time} className="border-t border-[var(--line)]" style={{ height: RH }}>
                  <td className="l dim" style={{ ...cs, ...left }}>{dstr(x.time)}</td>
                  {!compact && <><td>{nf(x.open)}</td><td>{nf(x.high)}</td><td>{nf(x.low)}</td></>}
                  <td className={c} style={cs}>{nf(x.close)}</td>
                  {!compact && <td className={c}>{sg(x.change)}</td>}
                  <td className={c} style={cs}>{sg(x.pct)}%</td>
                  <td style={cs}>{nf(x.volume)}</td>
                  {!compact && <td>{nf((x.volume * x.close) / 1e6)}</td>}
                </tr>
              );
            })}
            {end < rows.length && <tr style={{ height: (rows.length - end) * RH }}><td colSpan={cols} /></tr>}
          </tbody>
        </table>
      ) : (
        <div className="p-4 dim">No stored price data for this symbol.</div>
      )}
    </div>
  );
}

function DaytradeSidebar({ rows, loading, mode, setMode, minimized, setMinimized, onExpand }: {
  rows: DayRow[]; loading: boolean; mode: DayMode; setMode: (m: DayMode) => void;
  minimized: boolean; setMinimized: (v: boolean) => void; onExpand: () => void;
}) {
  if (minimized) {
    return (
      <div style={{ flex: '0 0 34px', width: 34, minHeight: 440, position: 'relative' }}>
        <button
          className="win"
          onClick={() => setMinimized(false)}
          title="Show daytrade prices"
          aria-label="Show daytrade prices"
          style={{
            position: 'absolute', top: 0, left: 0, right: 0, bottom: 0, width: '100%', cursor: 'pointer',
            display: 'flex', flexDirection: 'column', alignItems: 'center', justifyContent: 'flex-start', gap: 10, paddingTop: 10,
          }}
        >
          <span>◀</span>
          <span style={{ writingMode: 'vertical-rl' }} className="dim">Daytrade prices</span>
        </button>
      </div>
    );
  }
  return (
    <div style={{ flex: '0 0 320px', width: 320, minHeight: 440, position: 'relative' }}>
      <div className="win flex flex-col" style={{ position: 'absolute', top: 0, left: 0, right: 0, bottom: 0, overflow: 'hidden' }}>
        <div className="wt items-center">
          <span>Daytrade prices</span>
          <div className="flex gap-1">
            <button className="btn" onClick={() => setMinimized(true)} title="Minimize" aria-label="Minimize daytrade prices">▶</button>
            <button className="btn" onClick={onExpand} title="Expand" aria-label="Expand daytrade prices">⤢ Expand</button>
          </div>
        </div>
        <div className="p-2 flex items-center justify-between gap-2 border-b border-[var(--line)]">
          <Seg<DayMode> value={mode} onChange={setMode} options={DAY_MODES.map(([k, l]) => [k, l[0]] as [DayMode, string])} />
          <span className="dim xs">{loading ? 'Loading…' : nf(rows.length) + ' rows'}</span>
        </div>
        {loading ? <div className="p-4 dim">Loading…</div> : <DaytradeTable rows={rows} compact />}
      </div>
    </div>
  );
}

/* ------------------------------------------------------------------ */
/* Financials modal (data dari backend, pivot per filing)              */
/* ------------------------------------------------------------------ */

function FinancialsModal({ code, filings, factsBy, loading, loaded, onClose }: {
  code: string; filings: Filing[]; factsBy: Record<string, Fact[]>; loading: boolean; loaded: number; onClose: () => void;
}) {
  const [sec, setSec] = useState<Section>('income_statement');
  const [mode, setMode] = useState<PeriodMode>('A');
  const [query, setQuery] = useState('');
  const [open, setOpen] = useState<Set<string>>(new Set());

  // Kolom: terbaru di kiri. Annual = FY saja, Quarterly = semua (Q1, H1, 9M, FY). Angka interim bersifat kumulatif (YTD).
  const cols = useMemo(() => {
    const list = filings.filter((f) => mode === 'Q' || isAnnualFiling(f));
    return [...list].sort((a, b) => Number(b.fiscal_year) - Number(a.fiscal_year) || periodRank(b) - periodRank(a));
  }, [filings, mode]);

  const roots = useMemo(() => buildPivot(cols, factsBy, sec), [cols, factsBy, sec]);
  const q = query.trim().toLowerCase();

  // Ratakan pohon jadi daftar baris. Anak hanya tampil kalau induknya dibuka (atau sedang mencari).
  const flat = useMemo(() => {
    const out: FlatRow[] = [];
    const walk = (n: PNode, depth: number, forceAll: boolean, unit: string, into: FlatRow[]) => {
      const selfHit = !q || n.label.toLowerCase().includes(q) || n.full.toLowerCase().includes(q);
      const u = n.unit || unit;
      const sub: FlatRow[] = [];
      if (n.children.length && (q || open.has(n.key))) {
        n.children.forEach((c) => walk(c, depth + 1, forceAll || selfHit, u, sub));
      }
      if (!(forceAll || selfHit) && !sub.length) return;
      into.push({ key: n.key, label: n.label, full: n.full, unit: u, cells: n.cells, depth, count: n.children.length });
      for (const r of sub) into.push(r);
    };
    roots.forEach((n) => walk(n, 0, false, '', out));
    return out;
  }, [roots, q, open]);

  const toggle = (key: string) => setOpen((prev) => {
    const next = new Set(prev);
    if (next.has(key)) next.delete(key); else next.add(key);
    return next;
  });
  const expandAll = () => {
    const keys = new Set<string>();
    const collect = (n: PNode) => { if (n.children.length) { keys.add(n.key); n.children.forEach(collect); } };
    roots.forEach(collect);
    setOpen(keys);
  };
  const collapseAll = () => setOpen(new Set());

  const mainUnit = useMemo(() => {
    const t: Record<string, number> = {};
    const walk = (n: PNode) => { if (n.unit) t[n.unit] = (t[n.unit] || 0) + 1; n.children.forEach(walk); };
    roots.forEach(walk);
    return Object.entries(t).sort((a, b) => b[1] - a[1])[0]?.[0] ?? '';
  }, [roots]);

  const RH = 32;
  const { ref, start, end, onScroll } = useVirtual(flat.length, RH, sec + mode + q);
  const th: CSSProperties = { position: 'sticky', top: 0, background: BG, zIndex: 1 };

  return (
    <DetailModal
      title={`Financials · ${code}`}
      onClose={onClose}
      toolbar={
        <>
          <Seg<Section> value={sec} onChange={setSec} options={SECTIONS} />
          <input
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Filter item…"
            className="xs"
            style={{ background: 'transparent', border: '1px solid var(--line)', padding: '2px 8px', width: 200, flex: 'none' }}
          />
          <div className="flex gap-1">
            <button className="btn" onClick={expandAll}>Expand all</button>
            <button className="btn" onClick={collapseAll}>Collapse all</button>
          </div>
          <span className="dim xs">
            {loading ? `Loading filings ${loaded}/${filings.length}…` : `${mainUnit ? mainUnit + ' · ' : ''}${cols.length} period(s) · ${nf(roots.length)} items`}
          </span>
          {/* Annual / Quarterly di sisi kanan */}
          <div style={{ marginLeft: 'auto' }}>
            <Seg<PeriodMode> value={mode} onChange={setMode} options={PERIOD_MODES} />
          </div>
        </>
      }
    >
      {!filings.length ? (
        <div className="p-4 dim">No filings returned by the backend.</div>
      ) : (
        <div ref={ref} className="xs scroll" style={SCROLL} onScroll={onScroll}>
          {flat.length ? (
            <table className="fin" style={{ width: '100%', borderCollapse: 'collapse' }}>
              <thead>
                <tr>
                  <th className="l" style={{ ...th, left: 0, zIndex: 2, minWidth: 380 }}>Fiscal period</th>
                  {cols.map((f) => <th key={String(f.id)} style={{ ...th, whiteSpace: 'nowrap', minWidth: 120 }}>{filingLabel(f)}</th>)}
                </tr>
              </thead>
              <tbody>
                {start > 0 && <tr style={{ height: start * RH }}><td colSpan={cols.length + 1} /></tr>}
                {flat.slice(start, end).map((r) => {
                  const expandable = r.count > 0;
                  const opened = q ? true : open.has(r.key);
                  const strong = expandable || r.depth === 0;
                  return (
                    <tr
                      key={r.key}
                      className="border-b border-[var(--line)]"
                      style={{ height: RH, cursor: expandable ? 'pointer' : undefined }}
                      onClick={expandable ? () => toggle(r.key) : undefined}
                    >
                      <td
                        className={'l ' + (strong ? 'text-white' : '')}
                        style={{
                          position: 'sticky', left: 0, background: BG, paddingLeft: 10 + r.depth * 22,
                          fontWeight: strong ? 600 : 400, maxWidth: 520, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap',
                        }}
                      >
                        {expandable ? <Chevron open={opened} /> : <span style={{ display: 'inline-block', width: 20 }} />}
                        {r.label}
                        <Help text={r.full} />
                        {r.unit && r.unit !== mainUnit && <span className="dim xs" style={{ fontWeight: 400 }}> · {r.unit}</span>}
                      </td>
                      {cols.map((f) => {
                        const fact = r.cells[String(f.id)];
                        const parsed = fact?.value_numeric != null ? Number(fact.value_numeric) : NaN;
                        const num = Number.isFinite(parsed) ? parsed : null;
                        const text = !fact ? '—' : num != null ? fmtCompact(num) : (fact.value_text || '—');
                        return (
                          <td
                            key={String(f.id)}
                            className={num != null && num < 0 ? 'down' : ''}
                            title={num != null ? Intl.NumberFormat('en-US').format(num) : undefined}
                            style={{ textAlign: 'right', whiteSpace: 'nowrap', fontWeight: strong ? 600 : 400, maxWidth: 220, overflow: 'hidden', textOverflow: 'ellipsis' }}
                          >
                            {text}
                          </td>
                        );
                      })}
                    </tr>
                  );
                })}
                {end < flat.length && <tr style={{ height: (flat.length - end) * RH }}><td colSpan={cols.length + 1} /></tr>}
              </tbody>
            </table>
          ) : (
            <div className="p-4 dim">{loading ? 'Loading…' : 'No facts available in this section for the selected period type.'}</div>
          )}
        </div>
      )}
    </DetailModal>
  );
}

/* ------------------------------------------------------------------ */
/* Halaman                                                             */
/* ------------------------------------------------------------------ */

export default function StockDetailView() {
  const { code } = useParams();
  const { stocks, loading } = useMarketData();
  const s = stocks.find((x) => x.code === String(code).toUpperCase());

  if (loading) return <div className="flex-1 p-4 dim">Loading stock data…</div>;
  if (!s) return (
    <div className="flex-1 p-4"><Win title="Stock not found">
      <div className="p-4">No stock with code {String(code).toUpperCase()} was returned by the backend.{' '}
        <Link href="/screener" className="cy">Back to screener</Link>
      </div>
    </Win></div>
  );
  return <StockDetailContent s={s} />;
}

function StockDetailContent({ s }: { s: Stock }) {
  const router = useRouter();
  const [rg, setRg] = useState('1Y');
  // Data disimpan bersama kode sahamnya; kalau kode berganti, data lama otomatis dianggap kosong (tanpa reset manual).
  const [priceData, setPriceData] = useState<{ code: string; rows: Candle[] } | null>(null);
  const [filingData, setFilingData] = useState<{ code: string; rows: Filing[] } | null>(null);
  const [factData, setFactData] = useState<{ code: string; map: Record<string, Fact[]> } | null>(null);
  const [tab, setTab] = useState<'Overview' | 'News'>('Overview');
  const [dayMode, setDayMode] = useState<DayMode>('D');
  const [dayMinimized, setDayMinimized] = useState(false);
  const [modal, setModal] = useState<'daytrade' | 'financials' | null>(null);

  const allCandles = priceData?.code === s.code ? priceData.rows : EMPTY_CANDLES;
  const loadingPrices = priceData?.code !== s.code;
  const filings = filingData?.code === s.code ? filingData.rows : EMPTY_FILINGS;
  const factsBy = factData?.code === s.code ? factData.map : EMPTY_FACTS;
  // Sedang memuat facts: modal Financials terbuka dan masih ada filing yang belum terambil.
  const factsLoading = modal === 'financials' && filings.length > 0 && filings.some((f) => !(String(f.id) in factsBy));

  // Riwayat harga penuh (sejak data tersedia / IPO). Dipakai untuk chart, sidebar, dan modal daytrade.
  useEffect(() => {
    let active = true;
    const code = s.code;
    fetch(`${backendUrl(`daytrade/prices/${encodeURIComponent(code)}`)}?limit=5000`, { cache: 'no-store' })
      .then((r) => r.ok ? r.json() : Promise.reject(new Error('Price data unavailable')))
      .then((data) => {
        if (!active) return;
        const rows = (data.data || []).slice().reverse();
        setPriceData({
          code,
          rows: rows.map((x: { trade_date: string; open: number; high: number; low: number; close: number; volume: number }) => ({
            time: new Date(x.trade_date).getTime(),
            open: x.open, high: x.high, low: x.low, close: x.close, volume: x.volume,
          })),
        });
      })
      .catch(() => { if (active) setPriceData({ code, rows: [] }); });
    return () => { active = false; };
  }, [s.code]);

  // Daftar filing.
  useEffect(() => {
    let active = true;
    const code = s.code;
    fetch(backendUrl(`fundamental/entities/${encodeURIComponent(code)}/filings`), { cache: 'no-store' })
      .then((r) => r.ok ? r.json() : Promise.reject(new Error('Filings unavailable')))
      .then((data) => { if (active) setFilingData({ code, rows: data.data || [] }); })
      .catch(() => { if (active) setFilingData({ code, rows: [] }); });
    return () => { active = false; };
  }, [s.code]);

  // Facts semua filing dimuat saat modal Financials dibuka (4 request paralel, hasilnya di-cache).
  useEffect(() => {
    if (modal !== 'financials' || !filings.length) return;
    const todo = filings.filter((f) => !(String(f.id) in factsBy));
    if (!todo.length) return;
    let active = true;
    const code = s.code;
    (async () => {
      for (let i = 0; i < todo.length && active; i += 4) {
        const chunk = todo.slice(i, i + 4);
        const got = await Promise.all(chunk.map(async (f) => {
          try {
            const r = await fetch(backendUrl(`fundamental/filings/${f.id}/facts?limit=5000`), { cache: 'no-store' });
            const d = r.ok ? await r.json() : { data: [] };
            return [String(f.id), (d.data || []) as Fact[]] as const;
          } catch {
            return [String(f.id), [] as Fact[]] as const;
          }
        }));
        if (active) {
          setFactData((prev) => ({ code, map: { ...(prev?.code === code ? prev.map : {}), ...Object.fromEntries(got) } }));
        }
      }
    })();
    return () => { active = false; };
  }, [modal, filings, s.code]); // eslint-disable-line react-hooks/exhaustive-deps

  const c = clsOf(s.price, s.prev);
  const ch = s.price - s.prev;
  const news = NEWS.filter((x) => x.codes.includes(s.code));
  const [, , st] = RANGES.find((r) => r[0] === rg) ?? ['1Y', 250, 1];

  // Chart mengikuti range yang dipilih, diambil dari riwayat penuh.
  const candles = useMemo(() => {
    const days: Record<string, number> = { '1M': 30, '3M': 90, '6M': 180, '1Y': 365, '5Y': 1825, '10Y': 3650 };
    // Acuan waktu = candle terakhir (bukan Date.now) supaya render tetap murni.
    const latest = allCandles.reduce((m, x) => Math.max(m, x.time), 0);
    const from = latest - (days[rg] ?? 365) * 86400000;
    return allCandles.filter((x) => x.time >= from);
  }, [allCandles, rg]);
  const closes = candles.map((x) => x.close);
  const vols = candles.map((x) => x.volume);

  const dayRows = useMemo(() => buildDayRows(allCandles, dayMode), [allCandles, dayMode]);

  // Statistik harga dari data riwayat (return & 52 minggu).
  const stats = useMemo(() => {
    if (!allCandles.length) return null;
    const asc = [...allCandles].sort((a, b) => a.time - b.time);
    const last = asc[asc.length - 1];
    const ret = (days: number) => {
      const ref = asc.find((x) => x.time >= last.time - days * 86400000) ?? asc[0];
      return ref.close ? ((last.close - ref.close) / ref.close) * 100 : 0;
    };
    const y = asc.filter((x) => x.time >= last.time - 365 * 86400000);
    return {
      first: asc[0].time,
      r1m: ret(30), r3m: ret(90), r1y: ret(365),
      hi: Math.max(...y.map((x) => x.high)),
      lo: Math.min(...y.map((x) => x.low)),
    };
  }, [allCandles]);

  const latestFiling = useMemo(
    () => [...filings].sort((a, b) => Number(b.fiscal_year) - Number(a.fiscal_year) || periodRank(b) - periodRank(a))[0],
    [filings]
  );

  const colorPct = (v: number) => <span className={clsOf(v, 0)}>{sg(v)}%</span>;
  const cards: [string, [string, ReactNode][]][] = [
    ['Valuation', [['PER', s.per ? f2(s.per) + 'x' : '-'], ['PBV', s.pbv ? f2(s.pbv) + 'x' : '-'], ['ROE', s.roe ? f2(s.roe) + '%' : '-'], ['Dividend yield', s.dy ? f2(s.dy) + '%' : '-']]],
    ['Market', [['Prev', nf(s.prev)], ['Open', nf(s.open)], ['High', nf(s.high)], ['Low', nf(s.low)], ['Volume', nf(s.vol)]]],
    ['Price performance', stats
      ? [['1 month', colorPct(stats.r1m)], ['3 months', colorPct(stats.r3m)], ['1 year', colorPct(stats.r1y)], ['52W High', nf(stats.hi)], ['52W Low', nf(stats.lo)]]
      : [['Price data', '-']]],
    ['Fundamental filings', latestFiling
      ? [['Latest filing', filingLabel(latestFiling)], ['Filings available', String(filings.length)], ['Annual', String(filings.filter(isAnnualFiling).length)], ['Interim', String(filings.filter((f) => !isAnnualFiling(f)).length)]]
      : [['Filings', 'None returned']]],
  ];
  const profile: [string, ReactNode][] = [
    ['Company', s.name],
    ['Code', s.code],
    ['Sector', s.sector || '-'],
    ['First price date', stats ? dstr(stats.first) : '-'],
    ['Price history', allCandles.length ? nf(allCandles.length) + ' days' : '-'],
    ['Last price', nf(s.price)],
    ['Latest filing', latestFiling ? filingLabel(latestFiling) : '-'],
    ['Filings', String(filings.length)],
  ];

  return (
    <div className="flex-1 scroll p-1 flex flex-col gap-1">
      <Win title={<button className="cy" onClick={() => router.back()}>← Back</button>} right={s.sector || 'Entity'}>
        <div className="p-3 flex flex-wrap items-end gap-x-8 gap-y-2">
          <div><div className="text-sm text-white">{s.code} · {s.name}</div>
            <div className={'text-3xl font-semibold ' + c}>{nf(s.price)} <span className="text-sm">{sg(ch)} ({sg(pct(s.price, s.prev))}%)</span></div>
          </div>
          {[['Prev', nf(s.prev)], ['Open', nf(s.open)], ['High', nf(s.high)], ['Low', nf(s.low)], ['Volume', nf(s.vol)]].map(([k, v]) => (
            <div key={k}><div className="dim">{k}</div><div>{v}</div></div>
          ))}
        </div>
      </Win>

      {/* Chart + sidebar Daytrade (kanan) */}
      <div style={{ display: 'flex', flexDirection: 'row', flexWrap: 'wrap', alignItems: 'stretch', gap: 2 }}>
        <div style={{ flex: '1 1 560px', minWidth: 0 }}>
          <Win title="Chart" right={<Ranges value={rg} onChange={setRg} />}>
            {loadingPrices ? <div className="p-6 dim">Loading price history…</div> : candles.length ? (
              // padding bawah: ruang untuk label harga saat hover
              <div style={{ padding: '8px 8px 36px' }}>
                <Chart key={s.code + rg} c={closes} v={vols} candles={candles} step={st} h={440} ma drawingId={s.code} editable />
              </div>
            ) : <div className="p-6 dim">No stored price data for this symbol.</div>}
          </Win>
        </div>
        <DaytradeSidebar
          rows={dayRows}
          loading={loadingPrices}
          mode={dayMode}
          setMode={setDayMode}
          minimized={dayMinimized}
          setMinimized={setDayMinimized}
          onExpand={() => setModal('daytrade')}
        />
      </div>

      {/* Overview & News inline, Financials membuka modal */}
      <div className="flex gap-1 border-b border-[var(--line)]" style={{ marginTop: 16 }}>
        {(['Overview', 'News'] as const).map((t) => (
          <button key={t} className={'tab ' + (tab === t && modal !== 'financials' ? 'on' : '')} onClick={() => { setTab(t); setModal(null); }}>{t}</button>
        ))}
        <button className={'tab ' + (modal === 'financials' ? 'on' : '')} onClick={() => setModal('financials')}>Financials</button>
      </div>

      {tab === 'Overview' && (
        <div style={{ display: 'grid', gridTemplateColumns: 'repeat(2, minmax(0, 1fr))', gap: 2 }}>
          <div style={{ gridColumn: '1 / -1', minWidth: 0 }}>
            <Win title={'About ' + s.code}>
              <div style={{ display: 'grid', gridTemplateColumns: 'repeat(4, minmax(0, 1fr))', gap: '8px 24px', padding: 12 }}>
                {profile.map(([k, v]) => (
                  <div key={k} style={{ minWidth: 0 }}>
                    <div className="dim">{k}</div>
                    <div className="text-white">{v}</div>
                  </div>
                ))}
              </div>
            </Win>
          </div>
          {cards.map(([title, rows]) => (
            <div key={title} style={{ minWidth: 0 }}>
              <Win title={title}>
                <table style={{ width: '100%' }}>
                  <tbody>
                    {rows.map(([k, v]) => (
                      <tr key={k} className="border-b border-[var(--line)]">
                        <td className="l dim py-1">{k}</td>
                        <td className="text-white" style={{ textAlign: 'right' }}>{v}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </Win>
            </div>
          ))}
        </div>
      )}

      {tab === 'News' && (
        <Win title={'News ' + s.code}>
          {(news.length ? news : NEWS.slice(0, 3)).map((x) => <NewsItem key={x.id} n={x} />)}
          {!news.length && <div className="p-3 dim">No news specific to {s.code} yet. Showing the latest market news.</div>}
        </Win>
      )}

      {modal === 'daytrade' && (
        <DetailModal
          title={`Daytrade prices · ${s.code}`}
          onClose={() => setModal(null)}
          toolbar={
            <>
              <span className="dim xs">
                {stats ? `Since ${dstr(stats.first)} · ` : ''}{nf(dayRows.length)} rows
              </span>
              <div style={{ marginLeft: 'auto' }}>
                <Seg<DayMode> value={dayMode} onChange={setDayMode} options={DAY_MODES} />
              </div>
            </>
          }
        >
          {loadingPrices ? <div className="p-4 dim">Loading…</div> : <DaytradeTable rows={dayRows} />}
        </DetailModal>
      )}

      {modal === 'financials' && (
        <FinancialsModal
          code={s.code}
          filings={filings}
          factsBy={factsBy}
          loading={factsLoading}
          loaded={Object.keys(factsBy).length}
          onClose={() => setModal(null)}
        />
      )}
    </div>
  );
}