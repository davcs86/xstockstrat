import { ComponentKind } from '@xstockstrat/proto/analysis/v1/analysis_pb';
import type { RuleTree } from './ruleSummary';

/** A strategy component while it is edited; its field names are StrategyComponent's, so it is sent as it is. */
export type StrategyComponentDraft = {
  refName: string;
  kind: ComponentKind;
  indicator: string;
  formulaId: string;
  params: Record<string, number>;
  fundamentalMetric: string;
};

export function emptyComponent(): StrategyComponentDraft {
  return {
    refName: '',
    kind: ComponentKind.BUILTIN_INDICATOR,
    indicator: '',
    formulaId: '',
    params: {},
    fundamentalMetric: '',
  };
}

export const STRATEGY_ID_RE = /^[a-z0-9_]+$/;

export type DaysParse =
  { valid: true; value: number | undefined } | { valid: false; error: string };

/**
 * A count of days as typed. Blank is "not set" (the key is left out and the server's default holds), "0" is
 * an explicit 0: blank never becomes 0. `what` names the field in the refusal.
 */
export function parseDays(raw: string, what: string): DaysParse {
  if (raw.trim() === '') return { valid: true, value: undefined };
  const n = Number(raw);
  if (!Number.isInteger(n) || n < 0) {
    return { valid: false, error: `${what} must be a non-negative integer` };
  }
  return { valid: true, value: n };
}

/** Where the wizard's "Go to Step" leads for a refusal; step 1 names its sub-screen. */
export type ErrorTarget = { step: number; identitySubStep?: 1 | 2 | 3 | 4 };

/** The step that owns the field a server refusal names, by the refusal's words. */
export function stepForError(message: string): ErrorTarget {
  const m = message.toLowerCase();
  if (m.includes('rule')) return { step: 3 };
  if (m.includes('indicator') || m.includes('component') || m.includes('ref')) return { step: 2 };
  if (m.includes('strategy_id')) return { step: 1, identitySubStep: 1 };
  if (m.includes('display')) return { step: 1, identitySubStep: 2 };
  if (m.includes('exit') && m.includes('cooldown')) return { step: 1, identitySubStep: 4 };
  if (m.includes('cooldown')) return { step: 1, identitySubStep: 3 };
  return { step: 4 };
}

/**
 * A rule tree as the JSON the evaluator reads. A right operand that is a number and not a declared ref is
 * sent as a number (a threshold); any other stays a string (a series).
 */
export function serializeRule(tree: RuleTree, refNames: readonly string[]): string {
  return JSON.stringify({
    op: tree.op,
    conditions: tree.conditions.map((c) => {
      const trimmed = c.rhs.trim();
      const numeric =
        trimmed !== '' && !refNames.includes(trimmed) && Number.isFinite(Number(trimmed));
      return { fn: c.fn, lhs: c.lhs, rhs: numeric ? Number(trimmed) : c.rhs };
    }),
  });
}
