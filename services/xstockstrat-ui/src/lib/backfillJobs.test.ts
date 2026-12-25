import { describe, expect, it } from 'vitest';
import { BackfillStatus } from '@xstockstrat/proto/ingest/v1/ingest_pb';
import {
  backfillStatusBadge,
  buildRange,
  compactCount,
  isCancelable,
  parseSymbols,
  rangeLabel,
} from './backfillJobs';

describe('backfillJobs', () => {
  it('names every status, and tones the ones that need a look', () => {
    expect(backfillStatusBadge(BackfillStatus.COMPLETED)).toEqual({
      label: 'completed',
      tone: 'tone-buy',
    });
    expect(backfillStatusBadge(BackfillStatus.FAILED).tone).toBe('tone-destructive');
    expect(backfillStatusBadge(BackfillStatus.PARTIAL).tone).toBe('tone-warning');
    expect(backfillStatusBadge(BackfillStatus.QUEUED)).toEqual({ label: 'queued' });
    expect(backfillStatusBadge(BackfillStatus.UNSPECIFIED)).toEqual({ label: 'unknown' });
  });

  it('lets only a queued or a running job be canceled', () => {
    expect(isCancelable(BackfillStatus.QUEUED)).toBe(true);
    expect(isCancelable(BackfillStatus.RUNNING)).toBe(true);
    expect(isCancelable(BackfillStatus.COMPLETED)).toBe(false);
    expect(isCancelable(BackfillStatus.CANCELED)).toBe(false);
  });

  it('builds no range from two empty dates, and leaves an empty end open', () => {
    expect(buildRange('', '')).toBeUndefined();
    const open = buildRange('2024-01-01', '');
    expect(open?.start?.seconds).toBe(BigInt(Date.UTC(2024, 0, 1) / 1000));
    expect(open && 'end' in open).toBe(false);
    expect(buildRange('', '2024-02-01')?.end?.seconds).toBe(BigInt(Date.UTC(2024, 1, 1) / 1000));
  });

  it('reads symbols from a comma-separated field', () => {
    expect(parseSymbols(' aapl, tsla ,, ')).toEqual(['AAPL', 'TSLA']);
    expect(parseSymbols('  ')).toEqual([]);
  });

  it('says full history for a job without a range', () => {
    expect(rangeLabel(undefined)).toBe('full history');
    expect(rangeLabel({})).toBe('full history');
    expect(rangeLabel({ start: { seconds: 1704067200n } })).toMatch(/ → …$/);
  });

  it('writes a large count compactly', () => {
    expect(compactCount(999)).toBe('999');
    expect(compactCount(1500)).toBe('1.5k');
    expect(compactCount(2_340_000)).toBe('2.3M');
  });
});
