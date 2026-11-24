import YahooFinance from 'yahoo-finance2';

const yahooFinance = new YahooFinance({ suppressNotices: ['yahooSurvey'] });

export async function GET(request, { params }) {
  const { symbol } = await params;
  const url = new URL(request.url);
  const range = url.searchParams.get('range') || '1y';
  const interval = url.searchParams.get('interval') || '1d';
  const yahooSymbol = symbol.includes('.') ? symbol : `${symbol}.JK`;

  const rangeDays = { '1mo': 30, '3mo': 90, '6mo': 180, '1y': 365, '5y': 1825, '10y': 3650 };
  const period1 = new Date(Date.now() - (rangeDays[range] || 365) * 86400000);

  try {
    const [chart, quote] = await Promise.all([
      yahooFinance.chart(yahooSymbol, { period1, interval, return: 'object', events: 'div|split' }),
      yahooFinance.quote(yahooSymbol),
    ]);

    const q = chart.indicators?.quote?.[0] || {};
    const times = chart.timestamp || [];
    const candles = times.map((time, i) => ({
      time: time * 1000,
      open: q.open?.[i], close: q.close?.[i], high: q.high?.[i], low: q.low?.[i], volume: q.volume?.[i] || 0,
    })).filter((x) => x.open != null && x.close != null);

    return Response.json({
      symbol: quote.symbol || chart.meta.symbol,
      currency: quote.currency || chart.meta.currency,
      exchange: quote.fullExchangeName || chart.meta.fullExchangeName,
      regularMarketPrice: quote.regularMarketPrice ?? chart.meta.regularMarketPrice,
      previousClose: quote.regularMarketPreviousClose ?? chart.meta.previousClose,
      candles,
    }, { headers: { 'Cache-Control': 'public, s-maxage=60, stale-while-revalidate=300' } });
  } catch (error) {
    return Response.json({ error: 'Yahoo Finance unavailable', message: error?.message || 'Request failed' }, { status: 502 });
  }
}
