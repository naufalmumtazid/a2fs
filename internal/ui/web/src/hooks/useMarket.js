'use client';

import { useEffect, useState } from 'react';
import { RAW, INDICES } from '@/data/stocks';

// Yahoo Finance quote synchronization for the shared market state.
export default function useMarket() {
  const [stocks, setStocks] = useState(RAW);
  const [idx, setIdx] = useState(INDICES[0][1]);

  useEffect(() => {
    let active = true;
    const refresh = async () => {
      try {
        const codes = RAW.map((s) => s.code).join(',');
        const res = await fetch(`/api/yahoo/quote?symbols=${encodeURIComponent(codes)}`);
        if (!res.ok) return;
        const data = await res.json();
        if (!active || !Array.isArray(data.quotes)) return;
        setStocks((cur) =>
          cur.map((s) => {
            const symbol = `${s.code}.JK`;
            const q = data.quotes.find((x) => x.symbol === symbol || x.symbol === s.code);
            if (!q?.price) return s;
            return { ...s, price: q.price, prev: q.previousClose || s.prev, open: q.open || s.open, high: q.high || s.high, low: q.low || s.low, vol: q.volume || s.vol };
          })
        );
      } catch {}
    };
    refresh();
    const t = setInterval(refresh, 60000);
    return () => { active = false; clearInterval(t); };
  }, []);

  return { stocks, idx };
}
