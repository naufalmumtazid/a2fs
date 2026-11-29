'use client';

import { useEffect, useState } from 'react';
import { backendUrl } from '@/lib/backend';
import type { Stock } from '@/types/market';

// Yahoo Finance quote synchronization for the shared market state.
export default function useMarket() {
  const [stocks, setStocks] = useState<Stock[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  useEffect(() => {
    let active = true;
    const refresh = async () => {
      try {
        const res = await fetch(backendUrl('market/stocks'), { cache: 'no-store' });
        if (!res.ok) throw new Error(`Backend returned ${res.status}`);
        const data = await res.json();
        if (active) {
          setStocks(Array.isArray(data.data) ? data.data as Stock[] : []);
          setError('');
        }
      } catch (e) {
        if (active) {
          setStocks([]);
          setError(e instanceof Error ? e.message : 'Unable to load market data');
        }
      } finally {
        if (active) setLoading(false);
      }
    };
    refresh();
    const timer = setInterval(refresh, 60000);
    return () => { active = false; clearInterval(timer); };
  }, []);

  return { stocks, idx: 0, loading, error };
}
