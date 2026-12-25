import { timestampFromDate } from '@bufbuild/protobuf/wkt';
import { BackfillStatus } from '@xstockstrat/proto/ingest/v1/ingest_pb';

/** A job's status as its badge: the word, and the tone class that repeats it. */
export function backfillStatusBadge(status: BackfillStatus): { label: string; tone?: string } {
  switch (status) {
    case BackfillStatus.COMPLETED:
      return { label: 'completed', tone: 'tone-buy' };
    case BackfillStatus.RUNNING:
      return { label: 'running', tone: 'tone-info' };
    case BackfillStatus.QUEUED:
      return { label: 'queued' };
    case BackfillStatus.PARTIAL:
      return { label: 'partial', tone: 'tone-warning' };
    case BackfillStatus.FAILED:
      return { label: 'failed', tone: 'tone-destructive' };
    case BackfillStatus.CANCELED:
      return { label: 'canceled' };
    default:
      return { label: 'unknown' };
  }
}

export function isCancelable(status: BackfillStatus): boolean {
  return status === BackfillStatus.QUEUED || status === BackfillStatus.RUNNING;
}

/** A common.v1.TimeRange from two date-input strings; an empty end is left open, both empty is no range. */
export function buildRange(start: string, end: string) {
  if (!start && !end) return undefined;
  return {
    ...(start ? { start: timestampFromDate(new Date(start)) } : {}),
    ...(end ? { end: timestampFromDate(new Date(end)) } : {}),
  };
}

/** The symbols of a comma-separated field, upper-cased, blanks dropped. */
export function parseSymbols(text: string): string[] {
  return text
    .split(',')
    .map((s) => s.trim().toUpperCase())
    .filter(Boolean);
}

type Stamp = { seconds: bigint } | undefined;
const localDay = (ts: Stamp) =>
  ts?.seconds ? new Date(Number(ts.seconds) * 1000).toLocaleDateString() : '…';

/** The dates a job covers; a job without a range backfills the full available history. */
export function rangeLabel(range: { start?: Stamp; end?: Stamp } | undefined): string {
  if (!range || (!range.start?.seconds && !range.end?.seconds)) return 'full history';
  return `${localDay(range.start)} → ${localDay(range.end)}`;
}

/** A count of bars in thousands or millions from 1,000 on. */
export function compactCount(count: number): string {
  if (count >= 1_000_000) return `${(count / 1_000_000).toFixed(1)}M`;
  if (count >= 1_000) return `${(count / 1_000).toFixed(1)}k`;
  return String(count);
}
