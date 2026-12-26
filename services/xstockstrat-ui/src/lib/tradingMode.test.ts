import { describe, it, expect } from 'vitest';
import { BrokerType, TradingMode as PbTradingMode } from '@xstockstrat/proto/common/v1/common_pb';
import {
  CHECKING_LIVE_REASON,
  LIVE_OFF_REASON,
  ROLE_REASON,
  accountMode,
  defaultResultsMode,
  liveBlockedReason,
  orderIsOffline,
  orderMode,
  switchBlockedReason,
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

describe('accountMode (@AC-12)', () => {
  it('reads the mode from the account, never from the deployment', () => {
    expect(accountMode({ isPaper: true })).toBe('paper');
    expect(accountMode({ isPaper: false })).toBe('live');
  });

  it('is unknown without an account', () => {
    expect(accountMode(undefined)).toBeNull();
  });
});

describe('defaultResultsMode (@AC-47)', () => {
  const paper = { isPaper: true, isActive: true };
  const live = { isPaper: false, isActive: true };

  it('is live when any active account is live', () => {
    expect(defaultResultsMode([paper, live])).toBe('live');
  });

  it('is paper with no account, paper accounts only, or a live account that is not active', () => {
    expect(defaultResultsMode([])).toBe('paper');
    expect(defaultResultsMode([paper])).toBe('paper');
    expect(defaultResultsMode([paper, { ...live, isActive: false }])).toBe('paper');
  });
});

describe('orderMode (@AC-123)', () => {
  it('reads PAPER and LIVE and nothing else', () => {
    expect(orderMode(PbTradingMode.PAPER)).toBe('paper');
    expect(orderMode(PbTradingMode.LIVE)).toBe('live');
    expect(orderMode(PbTradingMode.UNSPECIFIED)).toBeNull();
  });
});

describe('orderIsOffline (@AC-125)', () => {
  const offline = { brokerType: BrokerType.OFFLINE };
  const alpaca = { brokerType: BrokerType.ALPACA };
  const unstated = { brokerType: BrokerType.UNSPECIFIED };

  it('believes the order before its account', () => {
    expect(orderIsOffline(offline, alpaca)).toBe(true);
    expect(orderIsOffline(alpaca, offline)).toBe(false);
  });

  it('asks the account when the order states none, and is not offline when nobody says so', () => {
    expect(orderIsOffline(unstated, offline)).toBe(true);
    expect(orderIsOffline(unstated, undefined)).toBe(false);
  });
});

describe('switchBlockedReason (@AC-93, @AC-94)', () => {
  it('blocks while the switch is off or its read failed', () => {
    expect(switchBlockedReason(false)).toBe(LIVE_OFF_REASON);
  });

  it('says it is checking while the switch is unanswered', () => {
    expect(switchBlockedReason(undefined)).toBe(CHECKING_LIVE_REASON);
  });

  it('is clear when the switch is on, whatever the session read says', () => {
    expect(switchBlockedReason(true)).toBeNull();
  });
});

describe('liveBlockedReason (@AC-93, @AC-119)', () => {
  it('puts the switch before the role', () => {
    expect(liveBlockedReason(false, false)).toBe(LIVE_OFF_REASON);
    expect(liveBlockedReason(false, undefined)).toBe(LIVE_OFF_REASON);
  });

  it('names the role when the session may not trade or its read failed', () => {
    expect(liveBlockedReason(true, false)).toBe(ROLE_REASON);
  });

  it('says it is checking while either read is unanswered', () => {
    expect(liveBlockedReason(undefined, undefined)).toBe(CHECKING_LIVE_REASON);
    expect(liveBlockedReason(true, undefined)).toBe(CHECKING_LIVE_REASON);
    expect(liveBlockedReason(undefined, true)).toBe(CHECKING_LIVE_REASON);
    expect(liveBlockedReason(undefined, false)).toBe(CHECKING_LIVE_REASON);
  });

  it('is clear only when the switch is on and the session may trade', () => {
    expect(liveBlockedReason(true, true)).toBeNull();
  });

  it('uses the sentences the server and the design fixed', () => {
    expect(LIVE_OFF_REASON).toBe('Live trading is not enabled on this deployment');
    expect(ROLE_REASON).toBe('Your role cannot trade live accounts');
  });
});
