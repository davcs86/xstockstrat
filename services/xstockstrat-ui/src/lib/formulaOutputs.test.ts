import { create } from '@bufbuild/protobuf';
import { describe, expect, it } from 'vitest';
import { FormulaOutputSchema } from '@xstockstrat/proto/indicators/v1/indicators_pb';
import { emptyOutput, outputDraftFromProto, toOutputInit } from './formulaOutputs';

describe('formulaOutputs', () => {
  it('starts blank', () => {
    expect(emptyOutput()).toEqual({ name: '', description: '' });
  });

  it('goes to the init shape and back', () => {
    const draft = { name: 'upper', description: 'upper band' };
    expect(toOutputInit(draft)).toEqual(draft);
    expect(outputDraftFromProto(create(FormulaOutputSchema, draft))).toEqual(draft);
  });
});
