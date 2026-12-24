import { create } from '@bufbuild/protobuf';
import { describe, expect, it } from 'vitest';
import {
  FormulaParameterSchema,
  ParameterType,
} from '@xstockstrat/proto/indicators/v1/indicators_pb';
import {
  draftFromProto,
  emptyParameter,
  isNumericType,
  paramDefaultNumber,
  paramDefaultRaw,
  parseSignedDecimal,
  toParameterInit,
} from './formulaParameters';

describe('parseSignedDecimal', () => {
  it('reads a sign and a point, and refuses a comma', () => {
    expect(parseSignedDecimal(' 14 ')).toBe(14);
    expect(parseSignedDecimal('-0,5')).toBeNaN();
    expect(parseSignedDecimal('1,000')).toBeNaN();
    expect(parseSignedDecimal('1.')).toBe(1);
    expect(parseSignedDecimal('.5')).toBe(0.5);
  });

  it('is NaN for what is not a number yet', () => {
    for (const text of ['', '-', '.', 'abc', '1e3', '1.2.3']) {
      expect(parseSignedDecimal(text)).toBeNaN();
    }
  });
});

describe('formulaParameters', () => {
  it('knows the numeric types', () => {
    expect(isNumericType(ParameterType.INT)).toBe(true);
    expect(isNumericType(ParameterType.FLOAT)).toBe(true);
    expect(isNumericType(ParameterType.BOOL)).toBe(false);
    expect(isNumericType(ParameterType.STRING)).toBe(false);
  });

  it('coerces a numeric draft, with its bounds', () => {
    const init = toParameterInit({
      ...emptyParameter(),
      name: 'period',
      default: '14',
      min: '2',
      max: '',
    });
    expect(init).toMatchObject({ name: 'period', type: ParameterType.INT, min: 2 });
    expect(init.defaultValue).toEqual({ kind: { case: 'numberValue', value: 14 } });
    expect(init.max).toBeUndefined();
  });

  it('leaves out a blank or unreadable default, and the bounds of a type that has none', () => {
    expect(toParameterInit(emptyParameter()).defaultValue).toBeUndefined();
    expect(toParameterInit({ ...emptyParameter(), default: 'abc' }).defaultValue).toBeUndefined();
    const flag = toParameterInit({
      ...emptyParameter(),
      type: ParameterType.BOOL,
      default: ' true ',
      min: '1',
      max: '2',
    });
    expect(flag.defaultValue).toEqual({ kind: { case: 'boolValue', value: true } });
    expect(flag.min).toBeUndefined();
    expect(flag.max).toBeUndefined();
    expect(
      toParameterInit({ ...emptyParameter(), type: ParameterType.STRING, default: 'close' })
        .defaultValue,
    ).toEqual({ kind: { case: 'stringValue', value: 'close' } });
  });

  it('reads a stored parameter back into a draft', () => {
    const stored = create(FormulaParameterSchema, {
      name: 'period',
      type: ParameterType.INT,
      description: 'lookback',
      required: true,
      defaultValue: { kind: { case: 'numberValue', value: 14 } },
      min: 0,
    });
    expect(draftFromProto(stored)).toEqual({
      name: 'period',
      type: ParameterType.INT,
      default: '14',
      description: 'lookback',
      required: true,
      min: '0',
      max: '',
    });
    expect(paramDefaultNumber(stored)).toBe(14);
    expect(paramDefaultRaw(stored)).toBe('14');
  });

  it('reads a bool default as its word, and no number', () => {
    const stored = create(FormulaParameterSchema, {
      name: 'smooth',
      type: ParameterType.BOOL,
      defaultValue: { kind: { case: 'boolValue', value: false } },
    });
    expect(paramDefaultRaw(stored)).toBe('false');
    expect(paramDefaultNumber(stored)).toBeUndefined();
  });
});
