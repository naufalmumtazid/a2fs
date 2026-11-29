'use client';

import { createContext, useContext, type ReactNode } from 'react';
import useMarket from '@/hooks/useMarket';
import type { MarketData } from '@/types/market';

const MarketContext = createContext<MarketData>({ stocks: [], idx: 0, loading: false, error: '' });

// Keeps live prices in one place so they continue across page navigation
export default function MarketProvider({ children }: { children: ReactNode }) {
  const market = useMarket();
  return <MarketContext.Provider value={market}>{children}</MarketContext.Provider>;
}

export const useMarketData = () => useContext(MarketContext);
