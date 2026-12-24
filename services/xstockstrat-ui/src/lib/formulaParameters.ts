import type { Value } from '@bufbuild/protobuf/wkt';
import {
  ParameterType,
  type FormulaParameter,
} from '@xstockstrat/proto/indicators/v1/indicators_pb';
import type { FormulaParameterInit } from '@/lib/client/useFormulas';

/** A parameter definition while it is edited: raw strings, coerced to the proto types on submit. */
export type ParameterDraft = {
  name: string;
  type: ParameterType;
  default: string;
  description: string;
  required: boolean;
  min: string;
  max: string;
};

export const PARAMETER_TYPE_OPTIONS: { value: ParameterType; label: string }[] = [
  { value: ParameterType.INT, label: 'int' },
  { value: ParameterType.FLOAT, label: 'float' },
  { value: ParameterType.BOOL, label: 'bool' },
  { value: ParameterType.STRING, label: 'string' },
];

/** A number a person typed, with a comma or a point and an optional sign; NaN when it is not one. */
export function parseSignedDecimal(text: string): number {
  const cleaned = text.trim().replace(',', '.');
  return /^-?(\d+\.?\d*|\.\d+)$/.test(cleaned) ? Number(cleaned) : Number.NaN;
}

export function isNumericType(t: ParameterType): boolean {
  return t === ParameterType.INT || t === ParameterType.FLOAT;
}

export function emptyParameter(): ParameterDraft {
  return {
    name: '',
    type: ParameterType.INT,
    default: '',
    description: '',
    required: false,
    min: '',
    max: '',
  };
}

function defaultValueToRaw(v?: Value): string {
  if (!v) return '';
  switch (v.kind.case) {
    case 'numberValue':
      return String(v.kind.value);
    case 'stringValue':
      return v.kind.value;
    case 'boolValue':
      return v.kind.value ? 'true' : 'false';
    default:
      return '';
  }
}

/** A parameter's declared default as a display string. */
export function paramDefaultRaw(p: FormulaParameter): string {
  return defaultValueToRaw(p.defaultValue);
}

/** A numeric parameter's declared default, or undefined. */
export function paramDefaultNumber(p: FormulaParameter): number | undefined {
  if (p.defaultValue?.kind.case === 'numberValue') return p.defaultValue.kind.value;
  return undefined;
}

function defaultValueInit(type: ParameterType, raw: string): FormulaParameterInit['defaultValue'] {
  if (raw.trim() === '') return undefined;
  if (type === ParameterType.BOOL) {
    return { kind: { case: 'boolValue', value: raw.trim() === 'true' } };
  }
  if (type === ParameterType.STRING) {
    return { kind: { case: 'stringValue', value: raw } };
  }
  const n = Number(raw);
  if (!Number.isFinite(n)) return undefined;
  return { kind: { case: 'numberValue', value: n } };
}

/** A draft as the init shape the indicators client takes. Only a numeric type carries min and max. */
export function toParameterInit(d: ParameterDraft): FormulaParameterInit {
  const init: FormulaParameterInit = {
    name: d.name,
    type: d.type,
    description: d.description,
    required: d.required,
  };
  const dv = defaultValueInit(d.type, d.default);
  if (dv) init.defaultValue = dv;
  if (isNumericType(d.type)) {
    if (d.min.trim() !== '' && Number.isFinite(Number(d.min))) init.min = Number(d.min);
    if (d.max.trim() !== '' && Number.isFinite(Number(d.max))) init.max = Number(d.max);
  }
  return init;
}

/** A stored parameter as an editable draft. */
export function draftFromProto(p: FormulaParameter): ParameterDraft {
  return {
    name: p.name,
    type: p.type,
    default: defaultValueToRaw(p.defaultValue),
    description: p.description,
    required: p.required,
    min: p.min !== undefined ? String(p.min) : '',
    max: p.max !== undefined ? String(p.max) : '',
  };
}
