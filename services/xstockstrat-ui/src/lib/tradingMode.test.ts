import { describe, it, expect } from 'vitest';
import { TradingMode as PbTradingMode } from '@xstockstrat/proto/common/v1/common_pb';
import {
  LIVE_OFF_REASON,
  LIVE_ROLE_REASON,
  accountMode,
  liveBlockedReason,
  modeFromPb,
  toPbTradingMode,
} from './tradingMode';

describe('toPbTradingMode', () => {
  it('maps live to LIVE', () => {
    expect(toPbTradingMode('live')).toBe(PbTradingMode.LIVE);
  });

  it('maps paper to PAPER (@feature-095)', () => {
    expect(toPbTradingMode('paper')).toBe(PbTradingMode.PAPER);
  });

  it('maps an unknown mode (null) to UNSPECIFIED, never PAPER (AC-3)', () => {
    expect(toPbTradingMode(null)).toBe(PbTradingMode.UNSPECIFIED);
  });
});

describe('accountMode (feature 390)', () => {
  it("reads the account's own mode (@AC-12, @AC-62)", () => {
    expect(accountMode({ isPaper: true })).toBe('paper');
    expect(accountMode({ isPaper: false })).toBe('live');
  });

  it('is unknown when no account is resolved, never paper (@AC-63)', () => {
    expect(accountMode(undefined)).toBeNull();
    expect(accountMode(null)).toBeNull();
  });
});

describe('modeFromPb (feature 390)', () => {
  it("reads an order's or portfolio's stored mode (@AC-123)", () => {
    expect(modeFromPb(PbTradingMode.LIVE)).toBe('live');
    expect(modeFromPb(PbTradingMode.PAPER)).toBe('paper');
  });

  it('is unknown for UNSPECIFIED or a missing mode, never paper (@AC-111)', () => {
    expect(modeFromPb(PbTradingMode.UNSPECIFIED)).toBeNull();
    expect(modeFromPb(undefined)).toBeNull();
  });
});

describe('liveBlockedReason (feature 390)', () => {
  it('names the deployment when the switch is off, whatever the role (@AC-93)', () => {
    expect(liveBlockedReason(false, true)).toBe(LIVE_OFF_REASON);
    expect(liveBlockedReason(false, false)).toBe(LIVE_OFF_REASON);
    expect(LIVE_OFF_REASON).toBe('Live trading is not enabled on this deployment');
  });

  it('treats an unknown switch as off (@AC-94)', () => {
    expect(liveBlockedReason(null, true)).toBe(LIVE_OFF_REASON);
  });

  it('names the role when the switch is on and the user may not trade (@AC-119)', () => {
    expect(liveBlockedReason(true, false)).toBe(LIVE_ROLE_REASON);
    expect(LIVE_ROLE_REASON).toBe('Your role cannot trade live accounts');
  });

  it('is empty when the switch is on and the user may trade', () => {
    expect(liveBlockedReason(true, true)).toBeNull();
  });
});
