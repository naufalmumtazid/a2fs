'use client';

import { useEffect, useRef, useState, type MouseEvent } from 'react';
import type { Candle } from '@/types/market';
import { f2, nf } from '@/lib/format';
import { dlab } from '@/data/generators';

interface ChartProps {
  c: number[];
  v: number[];
  candles?: Candle[];
  step?: number;
  h?: number;
  ma?: boolean;
  vol?: boolean;
  drawingId?: string;
  editable?: boolean;
}

interface Drawing {
  type: 'trend' | 'range';
  x1: number;
  y1: number;
  x2: number;
  y2: number;
}

export default function Chart({ c, v, candles = [], step = 1, h = 360, ma = false, vol = true, drawingId, editable = false }: ChartProps) {
  const [hv, setHv] = useState<number | null>(null);
  const [tool, setTool] = useState<'trend' | 'range' | null>(null);
  const [draft, setDraft] = useState<Drawing | null>(null);
  const [drawings, setDrawings] = useState<Drawing[]>(() => {
    if (!drawingId || typeof window === 'undefined') return [];
    try { return JSON.parse(localStorage.getItem(`chart-drawings:${drawingId}`) || '[]') as Drawing[]; } catch { return []; }
  });
  const svgRef = useRef<SVGSVGElement>(null);
  const w = 900;
  const ph = vol ? h * 0.8 : h;
  const pad = 12;
  const close = candles.length ? candles.map((x) => x.close) : c;
  const volume = candles.length ? candles.map((x) => x.volume) : v;
  const mn = Math.min(...(close.length ? close : [0]));
  const mx = Math.max(...(close.length ? close : [1]));
  const X = (i: number) => (i / Math.max(1, close.length - 1)) * w;
  const Y = (x: number) => pad + (1 - (x - mn) / (mx - mn || 1)) * (ph - pad * 2);
  const bw = Math.max(1, (w / close.length) * 0.58);

  useEffect(() => {
    if (!drawingId) return;
    let active = true;
    const timeout = setTimeout(() => {
      if (!active) return;
      try { setDrawings(JSON.parse(localStorage.getItem(`chart-drawings:${drawingId}`) || '[]') as Drawing[]); } catch { setDrawings([]); }
    }, 0);
    return () => { active = false; clearTimeout(timeout); };
  }, [drawingId]);

  const saveDrawings = (next: Drawing[]) => { setDrawings(next); if (drawingId) localStorage.setItem(`chart-drawings:${drawingId}`, JSON.stringify(next)); };
  const point = (e: MouseEvent<SVGSVGElement>) => {
    const rect = svgRef.current?.getBoundingClientRect();
    if (!rect) return { x: 0, y: 0 };
    return { x: ((e.clientX-rect.left)/rect.width)*w, y: ((e.clientY-rect.top)/rect.height)*ph };
  };
  const onDown = (e: MouseEvent<SVGSVGElement>) => { if (!editable || !tool) return; const p = point(e); setDraft({ x1:p.x,y1:p.y,x2:p.x,y2:p.y,type:tool }); };
  const onMove = (e: MouseEvent<SVGSVGElement>) => {
    const rect = e.currentTarget.getBoundingClientRect();
    const index = Math.round(((e.clientX-rect.left)/rect.width)*(close.length-1));
    setHv(Math.max(0, Math.min(close.length-1, index)));
    if (draft) { const p = point(e); setDraft(d => d ? {...d,x2:p.x,y2:p.y} : d); }
  };
  const onUp = () => { if(!draft)return; saveDrawings([...drawings,draft]);setDraft(null); };
  const mline = ma ? close.map((_: number,i:number)=>i<19?null: (()=>{let s=0;for(let k=i-19;k<=i;k++)s+=close[k];return X(i)+','+Y(s/20)})()).filter((point): point is string => Boolean(point)).join(' ') : '';
  const vm=Math.max(...(volume.length ? volume : [1]),1);

  return <div className="relative">
    {editable&&<div className="chart-tools"><button className={'btn '+(tool==='trend'?'on':'')} onClick={()=>setTool(tool==='trend'?null:'trend')}>╱</button><button className={'btn '+(tool==='range'?'on':'')} onClick={()=>setTool(tool==='range'?null:'range')}>▭</button><button className="btn" onClick={()=>saveDrawings([])}>Clear</button></div>}
    <svg ref={svgRef} viewBox={`0 0 ${w} ${h}`} className="w-full" style={{height:h,cursor:'crosshair'}} preserveAspectRatio="none" onMouseMove={onMove} onMouseLeave={()=>setHv(null)} onMouseDown={onDown} onMouseUp={onUp} role="img" aria-label="Price chart">
      {[0,1,2,3].map(i=><line key={i} x1="0" x2={w} y1={pad+(i*(ph-pad*2))/3} y2={pad+(i*(ph-pad*2))/3} stroke="#2a2a2a"/>)}
      {close.map((cc,i)=>{if(candles[i]){const d=candles[i],x=X(i),rising=d.close>=d.open;return <g key={i}><line x1={x} x2={x} y1={Y(d.high)} y2={Y(d.low)} stroke="#bdbdbd"/><rect x={x-bw/2} y={Y(Math.max(d.open,d.close))} width={bw} height={Math.max(1,Math.abs(Y(d.open)-Y(d.close)))} fill={rising?'#f4f4f4':'#111'} stroke="#f4f4f4"/></g>}const rising=i===0||cc>=close[i-1];return <line key={i} x1={X(i)} x2={X(i)} y1={Y(cc*1.002)} y2={Y(cc*.998)} stroke={rising?'#f4f4f4':'#777'}/>})}
      {vol&&volume.map((x,i)=><rect key={'v'+i} x={X(i)-bw/2} width={bw} y={h-(x/vm)*(h-ph-8)} height={(x/vm)*(h-ph-8)} fill="#777" opacity=".55"/>)}
      {ma&&<polyline points={mline} fill="none" stroke="#f2d94e" strokeWidth="1.2"/>}
      {drawings.map((d,i)=>d.type==='range'?<rect key={i} x={Math.min(d.x1,d.x2)} y={Math.min(d.y1,d.y2)} width={Math.abs(d.x2-d.x1)} height={Math.abs(d.y2-d.y1)} fill="none" stroke="#e6e6e6"/>:<line key={i} x1={d.x1} y1={d.y1} x2={d.x2} y2={d.y2} stroke="#e6e6e6"/>)}
      {draft&&(draft.type==='range'?<rect x={Math.min(draft.x1,draft.x2)} y={Math.min(draft.y1,draft.y2)} width={Math.abs(draft.x2-draft.x1)} height={Math.abs(draft.y2-draft.y1)} fill="none" stroke="#e6e6e6"/>:<line x1={draft.x1} y1={draft.y1} x2={draft.x2} y2={draft.y2} stroke="#e6e6e6"/>)}
      {hv!=null&&<line x1={X(hv)} x2={X(hv)} y1="0" y2={h} stroke="#9a9a9a" strokeDasharray="3 3"/>}
    </svg>
    <div className="absolute right-1 top-0 dim">{f2(mx)}</div><div className="absolute right-1 dim" style={{top:ph-16}}>{f2(mn)}</div>
    <div className="absolute left-2 top-1 text-[11px]">{hv!=null&&<><span className="text-white">{dlab(close.length,step,hv)}</span>{' '}<span className="text-white">{f2(close[hv])}</span>{volume&&<span className="dim"> Vol {nf(volume[hv])}</span>}</>}</div>
  </div>;
}
