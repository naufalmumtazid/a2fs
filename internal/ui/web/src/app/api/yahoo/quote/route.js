import YahooFinance from 'yahoo-finance2';

const yahooFinance = new YahooFinance({ suppressNotices: ['yahooSurvey'] });

export async function GET(request) {
  const symbols = new URL(request.url).searchParams.get('symbols')?.split(',').filter(Boolean) || [];
  if (!symbols.length) return Response.json({ quotes: [] });
  try {
    const yahooSymbols = symbols.map((s) => s.includes('.') ? s : `${s}.JK`);
    const quotes = await yahooFinance.quote(yahooSymbols);
    const rows = (Array.isArray(quotes) ? quotes : [quotes]).map((q) => ({
      symbol: q.symbol,
      price: q.regularMarketPrice,
      previousClose: q.regularMarketPreviousClose,
      open: q.regularMarketOpen,
      high: q.regularMarketDayHigh,
      low: q.regularMarketDayLow,
      volume: q.regularMarketVolume,
      marketCap: q.marketCap,
      per: q.trailingPE,
      dividendYield: q.trailingAnnualDividendYield,
    }));
    return Response.json({ quotes: rows }, { headers: { 'Cache-Control': 'public, s-maxage=60, stale-while-revalidate=300' } });
  } catch (error) {
    return Response.json({ error: error?.message || 'Yahoo quote unavailable' }, { status: 502 });
  }
}
