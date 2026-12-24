import { describe, expect, it } from 'vitest';
import { ComponentKind } from '@xstockstrat/proto/analysis/v1/analysis_pb';
import { emptyComponent, parseDays, serializeRule, stepForError } from './strategyDraft';

describe('emptyComponent', () => {
  it('starts as a built-in indicator with nothing chosen', () => {
    expect(emptyComponent()).toEqual({
      refName: '',
      kind: ComponentKind.BUILTIN_INDICATOR,
      indicator: '',
      formulaId: '',
      params: {},
      fundamentalMetric: '',
    });
  });
});

describe('parseDays', () => {
  it('keeps blank apart from an explicit 0', () => {
    expect(parseDays('', 'cooldown days')).toEqual({ valid: true, value: undefined });
    expect(parseDays('  ', 'cooldown days')).toEqual({ valid: true, value: undefined });
    expect(parseDays('0', 'cooldown days')).toEqual({ valid: true, value: 0 });
    expect(parseDays('14', 'cooldown days')).toEqual({ valid: true, value: 14 });
  });

  it("refuses a negative or a fraction in the field's own words", () => {
    expect(parseDays('-5', 'cooldown days')).toEqual({
      valid: false,
      error: 'cooldown days must be a non-negative integer',
    });
    expect(parseDays('1.5', 'exit cooldown days')).toEqual({
      valid: false,
      error: 'exit cooldown days must be a non-negative integer',
    });
  });
});

describe('stepForError', () => {
  it('routes a refusal to the step that owns the field', () => {
    expect(stepForError('entry rule is invalid')).toEqual({ step: 3 });
    expect(stepForError('unknown ref_name "x"')).toEqual({ step: 2 });
    expect(stepForError('strategy_id taken')).toEqual({ step: 1, identitySubStep: 1 });
    expect(stepForError('display name required')).toEqual({ step: 1, identitySubStep: 2 });
    expect(stepForError('exit cooldown too long')).toEqual({ step: 1, identitySubStep: 4 });
    expect(stepForError('cooldown too long')).toEqual({ step: 1, identitySubStep: 3 });
    expect(stepForError('internal')).toEqual({ step: 4 });
  });
});

describe('serializeRule', () => {
  it('sends a number as a threshold and a ref as a series', () => {
    const json = serializeRule(
      {
        op: 'AND',
        conditions: [
          { lhs: 'rsi', fn: '<', rhs: '30' },
          { lhs: 'fast', fn: 'crosses_above', rhs: 'slow' },
        ],
      },
      ['rsi', 'fast', 'slow'],
    );
    expect(JSON.parse(json)).toEqual({
      op: 'AND',
      conditions: [
        { fn: '<', lhs: 'rsi', rhs: 30 },
        { fn: 'crosses_above', lhs: 'fast', rhs: 'slow' },
      ],
    });
  });

  it('keeps a ref whose name is a number a series, and a blank a string', () => {
    const json = serializeRule(
      {
        op: 'OR',
        conditions: [
          { lhs: 'a', fn: '>', rhs: '200' },
          { lhs: 'a', fn: '>', rhs: '' },
        ],
      },
      ['a', '200'],
    );
    expect(JSON.parse(json).conditions.map((c: { rhs: unknown }) => c.rhs)).toEqual(['200', '']);
  });
});
