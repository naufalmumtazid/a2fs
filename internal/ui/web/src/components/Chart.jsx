'use client';

import { useEffect, useRef, useState } from 'react';
import { f2, nf } from '@/lib/format';
import { dlab } from '@/data/generators';

export default function Chart({ c, v, candles, step = 1, h = 360, ma = false, vol = true, drawingId, editable = false }) {
  const [hv, setHv] = useState(null);
  const [tool, setTool] = useState(null);
  const [draft, setDraft] = useState(null);
  const [drawings, setDrawings] = useState([]);
  const svgRef = useRef(null);
  const w = 900;
  const ph = vol ? h * 0.8 : h;
  const pad = 12;
  const close = candles?.length ? candles.map((x) => x.close) : c;
  const volume = candles?.length ? candles.map((x) => x.volume) : v;
  const mn = Math.min(...close);
  const mx = Math.max(...close);
  const X = (i) => (i / Math.max(1, close.length - 1)) * w;
  const Y = (x) => pad + (1 - (x - mn) / (mx - mn || 1)) * (ph - pad * 2);
  const bw = Math.max(1, (w / close.length) * 0.58);

  useEffect(() => {
    if (!drawingId) return;
    try { setDrawings(JSON.parse(localStorage.getItem(`chart-drawings:${drawingId}`) || '[]')); } catch { setDrawings([]); }
  }, [drawingId]);

  const saveDrawings = (next) => {
    setDrawings(next);
    if (drawingId) localStorage.setItem(`chart-drawings:${drawingId}`, JSON.stringify(next));
  };

  const point = (e) => {
    const r = svgRef.current.getBoundingClientRect();
    return { x: ((e.clientX - r.left) / r.width) * w, y: ((e.clientY - r.top) / r.height) * ph };
  };

  const onDown = (e) => {
    if (!editable || !tool) return;
    const p = point(e);
    setDraft({ x1: p.x, y1: p.y, x2: p.x, y2: p.y, type: tool });
  };
  const onMove = (e) => {
    const r = e.currentTarget.getBoundingClientRect();
    setHv(Math.max(0, Math.min(close.length - 1, Math.round(((e.clientX - r.left) / r.width) * (close.length - 1)))));
    if (draft) {
      const p = point(e);
      setDraft((d) => ({ ...d, x2: p.x, y2: p.y }));
    }
  };
  const onUp = () => {
    if (!draft) return;
    const next = [...drawings, draft];
    saveDrawings(next);
    setDraft(null);
  };

  const mline = ma
    ? close.map((_, i) => i < 19 ? null : (() => {
        let s = 0; for (let k = i - 19; k <= i; k++) s += close[k];
        return X(i) + ',' + Y(s / 20);
      })()).filter(Boolean).join(' ') : '';
  const vm = Math.max(...(volume || [1]), 1);

  return (
    <div className="relative">
      {editable && (
        <div className="chart-tools">
          <button className={'btn ' + (tool === 'trend' ? 'on' : '')} onClick={() => setTool(tool === 'trend' ? null : 'trend')} title="Trend line">╱</button>
          <button className={'btn ' + (tool === 'range' ? 'on' : '')} onClick={() => setTool(tool === 'range' ? null : 'range')} title="Price range">▭</button>
          <button className="btn" onClick={() => saveDrawings([])} title="Clear drawings">Clear</button>
        </div>
      )}
      <svg ref={svgRef} viewBox={`0 0 ${w} ${h}`} className="w-full" style={{ height: h, cursor: editable && tool ? 'crosshair' : 'crosshair' }} preserveAspectRatio="none"
        onMouseMove={onMove} onMouseLeave={() => { setHv(null); }} onMouseDown={onDown} onMouseUp={onUp} role="img" aria-label="Candlestick price chart">
        {[0, 1, 2, 3].map((i) => <line key={i} x1="0" x2={w} y1={pad + (i * (ph - pad * 2)) / 3} y2={pad + (i * (ph - pad * 2)) / 3} stroke="#2a2a2a" />)}
        {close.map((candleClose, i) => {
          if (candles?.[i]) {
            const d = candles[i]; const x = X(i); const rising = d.close >= d.open;
            const color = rising ? '#f4f4f4' : '#111111';
            return <g key={i}><line x1={x} x2={x} y1={Y(d.high)} y2={Y(d.low)} stroke="#bdbdbd" strokeWidth="1" vectorEffect="non-scaling-stroke" /><rect x={x - bw / 2} y={Y(Math.max(d.open, d.close))} width={bw} height={Math.max(1, Math.abs(Y(d.open) - Y(d.close)))} fill={color} stroke="#f4f4f4" strokeWidth="0.7" vectorEffect="non-scaling-stroke" /></g>;
          }
          const rising = i === 0 || candleClose >= close[i - 1];
          const color = rising ? '#f4f4f4' : '#111111';
          const o = i === 0 ? candleClose : close[i - 1];
          return <g key={i}><line x1={X(i)} x2={X(i)} y1={Y(candleClose * 1.002)} y2={Y(candleClose * 0.998)} stroke="#bdbdbd" /><rect x={X(i)-bw/2} y={Y(Math.max(o,candleClose))} width={bw} height={Math.max(1,Math.abs(Y(o)-Y(candleClose)))} fill={color} stroke="#f4f4f4" strokeWidth="0.7" /></g>;
        })}
        {vol && volume.map((x, i) => <rect key={'v'+i} x={X(i)-bw/2} width={bw} y={h-(x/vm)*(h-ph-8)} height={(x/vm)*(h-ph-8)} fill="#777" opacity=".55" />)}
        {ma && <polyline points={mline} fill="none" stroke="#f2d94e" strokeWidth="1.2" vectorEffect="non-scaling-stroke" />}
        {drawings.map((d, i) => d.type === 'range'
          ? <rect key={i} x={Math.min(d.x1,d.x2)} y={Math.min(d.y1,d.y2)} width={Math.abs(d.x2-d.x1)} height={Math.abs(d.y2-d.y1)} fill="none" stroke="#e6e6e6" strokeDasharray="5 3" vectorEffect="non-scaling-stroke" />
          : <line key={i} x1={d.x1} y1={d.y1} x2={d.x2} y2={d.y2} stroke="#e6e6e6" strokeWidth="1.5" vectorEffect="non-scaling-stroke" />)}
        {draft && (draft.type === 'range'
          ? <rect x={Math.min(draft.x1,draft.x2)} y={Math.min(draft.y1,draft.y2)} width={Math.abs(draft.x2-draft.x1)} height={Math.abs(draft.y2-draft.y1)} fill="none" stroke="#e6e6e6" strokeDasharray="5 3" />
          : <line x1={draft.x1} y1={draft.y1} x2={draft.x2} y2={draft.y2} stroke="#e6e6e6" strokeWidth="1.5" />)}
        {hv != null && <line x1={X(hv)} x2={X(hv)} y1="0" y2={h} stroke="#9a9a9a" strokeDasharray="3 3" vectorEffect="non-scaling-stroke" />}
      </svg>
      <div className="absolute right-1 top-0 dim">{f2(mx)}</div>
      <div className="absolute right-1 dim" style={{ top: ph - 16 }}>{f2(mn)}</div>
      <div className="absolute left-2 top-1 text-[11px]">{hv != null && <><span className="text-white">{dlab(close.length, step, hv)}</span>{' '}<span className="text-white">{f2(close[hv])}</span>{volume && <span className="dim"> Vol {nf(volume[hv])}</span>}</>}</div>
    </div>
  );
}
