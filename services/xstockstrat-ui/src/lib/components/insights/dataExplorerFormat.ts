// How the Data Explorer writes its figures; shared by its three panels.

export function fmtNum(value: number, digits = 2): string {
  return value.toLocaleString('en-US', { maximumFractionDigits: digits });
}

/** A metric the provider did not supply is a dash, never a zero. */
export function fmtMetric(value: number | null): string {
  if (value === null) return '—';
  if (Math.abs(value) >= 1e6) {
    return value.toLocaleString('en-US', { notation: 'compact', maximumFractionDigits: 2 });
  }
  return fmtNum(value);
}

export function fmtRefreshed(ms: number | undefined): string {
  if (ms === undefined) return '—';
  const iso = new Date(ms).toISOString();
  return `${iso.slice(0, 10)} ${iso.slice(11, 16)} UTC`;
}

// Market cap and price are in USD even for a filer that reports in another currency; such a row says so.
const USD_BASIS_METRICS: ReadonlySet<string> = new Set(['market_cap', 'price']);

/** Whether a metric of a row in `currency` needs the "USD" mark beside its value. */
export function needsUsdMark(metricName: string, currency: string): boolean {
  return USD_BASIS_METRICS.has(metricName) && currency !== '' && currency !== 'USD';
}
