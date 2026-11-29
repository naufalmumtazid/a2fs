export interface Stock {
  code: string;
  name: string;
  sector: string;
  price: number;
  prev: number;
  open: number;
  high: number;
  low: number;
  vol: number;
  per: number;
  pbv: number;
  roe: number;
  dy: number;
  mcap: number;
}

export interface MarketData {
  stocks: Stock[];
  idx: number;
  loading: boolean;
  error: string;
}

export interface Candle {
  time: number;
  open: number;
  high: number;
  low: number;
  close: number;
  volume: number;
}

export interface Filing {
  id: number;
  report_type: string;
  fiscal_year: number;
}

export interface Fact {
  category: string;
  namespace?: string;
  concept: string;
  period_type?: string;
  start_date?: string;
  end_date: string;
  dimension?: string;
  value_numeric?: string;
  value_text?: string;
  unit?: string;
}

export interface NewsItem {
  id: number;
  cat: string;
  title: string;
  src: string;
  time: string;
  codes: string[];
  sum: string;
}
