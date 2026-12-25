import type { FormulaOutput } from '@xstockstrat/proto/indicators/v1/indicators_pb';
import type { FormulaOutputInit } from '@/lib/client/useFormulas';

/** A declared output series while it is edited. */
export type OutputDraft = { name: string; description: string };

export function emptyOutput(): OutputDraft {
  return { name: '', description: '' };
}

export function toOutputInit(d: OutputDraft): FormulaOutputInit {
  return { name: d.name, description: d.description };
}

export function outputDraftFromProto(o: FormulaOutput): OutputDraft {
  return { name: o.name, description: o.description };
}
