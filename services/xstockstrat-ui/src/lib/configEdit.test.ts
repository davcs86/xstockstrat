import { describe, expect, it } from 'vitest';
import { ValueType } from '@xstockstrat/proto/config/v1/config_pb';
import { configValueProblems, editGate, scalarBounds, scopeLabel } from './configEdit';

const key = (over: Record<string, unknown> = {}) =>
  ({ key: 'log_level', isSecret: false, ...over }) as Parameters<typeof configValueProblems>[0];
const DECAY = {
  key: 'scoring.signal_decay_half_life_hours',
  validation: { valueType: ValueType.FLOAT_SCALAR, minValue: 0, maxValue: 8760 },
};
const form = (over: Record<string, string> = {}) => ({
  namespace: 'platform',
  user: '',
  value: 'x',
  reason: '',
  ...over,
});

describe('editGate', () => {
  it('waits for the session read', () => {
    expect(editGate({ pending: true, userId: null, isAdmin: false })).toBe('loading');
  });

  it('is read-only for a settled non-admin', () => {
    expect(editGate({ pending: false, userId: 'u-1', isAdmin: false })).toBe('readonly');
  });

  it('lets an admin edit', () => {
    expect(editGate({ pending: false, userId: 'u-1', isAdmin: true })).toBe('edit');
  });

  it('fails open when the session read gave no user id', () => {
    expect(editGate({ pending: false, userId: null, isAdmin: false })).toBe('edit');
  });
});

describe('scalarBounds', () => {
  it('reads the bounds of a scalar-float key only', () => {
    expect(scalarBounds(key(DECAY))).toEqual({ min: 0, max: 8760 });
    expect(scalarBounds(key())).toBeUndefined();
    expect(scalarBounds(undefined)).toBeUndefined();
  });
});

describe('scopeLabel', () => {
  it('names the environment and the scope', () => {
    expect(scopeLabel('production', '')).toBe('Production · global');
    expect(scopeLabel('staging', 'u-1')).toBe('Staging · user u-1');
  });
});

describe('configValueProblems', () => {
  it('accepts a plain key with no reason', () => {
    expect(configValueProblems(key(), form())).toEqual({});
  });

  it('refuses a secret in a per-user scope', () => {
    expect(configValueProblems(key({ isSecret: true }), form({ user: 'u-1' })).value).toMatch(
      /global-scope only/,
    );
    expect(configValueProblems(key({ isSecret: true }), form())).toEqual({});
  });

  it('refuses a scalar outside its bounds, blank or not a number', () => {
    const message = 'Value must be a number in [0, 8760]';
    for (const value of ['', ' ', 'abc', '-1', '8761']) {
      expect(configValueProblems(key(DECAY), form({ value })).value).toBe(message);
    }
    expect(configValueProblems(key(DECAY), form({ value: '0' }))).toEqual({});
    expect(configValueProblems(key(DECAY), form({ value: '8760' }))).toEqual({});
  });

  it('requires a reason for platform.trading_state, in either spelling of the key', () => {
    const message = 'A reason is required when changing platform.trading_state';
    expect(configValueProblems(key({ key: 'trading_state' }), form({ reason: ' ' })).reason).toBe(
      message,
    );
    expect(
      configValueProblems(key({ key: 'platform.trading_state' }), form({ reason: '' })).reason,
    ).toBe(message);
    expect(configValueProblems(key({ key: 'trading_state' }), form({ reason: 'halt' }))).toEqual(
      {},
    );
    expect(
      configValueProblems(key({ key: 'trading_state' }), form({ namespace: 'trading' })),
    ).toEqual({});
  });
});
