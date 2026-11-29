export const dlab = (n: number, step: number, i: number) => {
  const date = new Date();
  date.setDate(date.getDate() - (n - 1 - i) * step);
  return date.toLocaleDateString('en-GB', { day: 'numeric', month: 'short', year: 'numeric' });
};
