export const nf = (n: number | null | undefined) => Math.round(n || 0).toLocaleString('en-US');
export const f2 = (n: number | null | undefined) => (n || 0).toLocaleString('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 });
export const pct = (a: number, b: number) => b ? ((a - b) / b) * 100 : 0;
export const sg = (n: number) => (n > 0 ? '+' : '') + f2(n);
export const clsOf = (a: number, b: number) => (a > b ? 'up' : a < b ? 'down' : 'flat');
export const clock = () => new Date().toLocaleTimeString('en-GB');
