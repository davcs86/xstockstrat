import { describe, expect, it } from 'vitest';
import { accountListStatus } from './accountListStatus';

describe('accountListStatus (@AC-63, @AC-87)', () => {
  it('is loading before any answer', () => {
    expect(accountListStatus(false, 0)).toBe('loading');
  });

  it('is failed when no list was ever read and a read failed', () => {
    expect(accountListStatus(false, 1)).toBe('failed');
  });

  it('stays failed across a second failure', () => {
    expect(accountListStatus(false, 2)).toBe('failed');
  });

  it('is ready once a list was read, even if a later poll fails', () => {
    expect(accountListStatus(true, 0)).toBe('ready');
    expect(accountListStatus(true, 3)).toBe('ready');
  });
});
