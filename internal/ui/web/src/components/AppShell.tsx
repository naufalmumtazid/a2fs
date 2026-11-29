'use client';

import { useState, useEffect, type ReactNode, type KeyboardEvent } from 'react';
import Link from 'next/link';
import { usePathname, useRouter } from 'next/navigation';
import { useMarketData } from '@/context/MarketProvider';
import { clock } from '@/lib/format';

const TABS = [['/', 'Dashboard'], ['/screener', 'Screener'], ['/news', 'News']];

export default function AppShell({ children }: { children: ReactNode }) {
  const { stocks, loading, error } = useMarketData();
  const pathname = usePathname();
  const router = useRouter();
  const [now, setNow] = useState('');
  const [q, setQ] = useState('');

  useEffect(() => {
    const timeout = setTimeout(() => setNow(clock()), 0);
    const timer = setInterval(() => setNow(clock()), 1000);
    return () => { clearTimeout(timeout); clearInterval(timer); };
  }, []);

  const search = (e: KeyboardEvent<HTMLInputElement>) => {
    if (e.key !== 'Enter') return;
    const s = stocks.find((x) => x.code === q.trim().toUpperCase());
    if (s) { router.push('/stock/' + s.code); setQ(''); }
  };

  return (
    <div className="h-full flex flex-col">
      <header className="flex flex-wrap items-center gap-x-6 gap-y-1 px-3 py-2 border-b border-[var(--line)] bg-[#2a2a2a]">
        <div className="text-white font-semibold">A2FS Terminal</div>
        <div className="dim">{loading ? 'Loading market data…' : error || `${stocks.length} stocks loaded`}</div>
        <div className="w-36">
          <input placeholder="Stock code ↵" value={q} onChange={(e) => setQ(e.target.value)} onKeyDown={search} aria-label="Open stock detail" />
        </div>
        <div className="ml-auto dim">{now} WIB</div>
      </header>

      <nav className="flex gap-1 px-2 pt-1 border-b border-[var(--line)]">
        {TABS.map(([href, label]) => (
          <Link key={href} href={href} className={'tab ' + (pathname === href ? 'on' : '')} aria-current={pathname === href ? 'page' : undefined}>
            {label}
          </Link>
        ))}
      </nav>

      {children}

      <footer className="border-t border-[var(--line)] px-3 py-1 dim">
        Market and fundamental data are sourced from the backend database.
      </footer>
    </div>
  );
}
