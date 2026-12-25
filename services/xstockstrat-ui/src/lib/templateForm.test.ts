import { create, fromJson } from '@bufbuild/protobuf';
import { describe, expect, it } from 'vitest';
import { TemplateKind, TemplateOperation } from '@xstockstrat/proto/common/v1/common_pb';
import { StrategyTemplateSchema } from '@xstockstrat/proto/analysis/v1/analysis_pb';
import { FormulaTemplateSchema } from '@xstockstrat/proto/indicators/v1/indicators_pb';
import { SourceTemplateSchema } from '@xstockstrat/proto/ingest/v1/ingest_pb';
import type { CatalogTemplate } from '@/lib/client/useTemplates';
import {
  FORMULA_TEMPLATE_ZSCORE,
  SOURCE_TEMPLATE_MEDIATED_WEBSITE,
  STRATEGY_TEMPLATE_MEANREV,
} from '../../e2e/fixtures/templates';
import {
  TemplateFieldError,
  buildTemplateInput,
  emptyTemplateForm,
  formFromTemplate,
  templateEditHref,
  templateFields,
  templateKindFromSlug,
  templateNewHref,
  type TemplateFormState,
} from './templateForm';

const FORMULA: CatalogTemplate = {
  kind: TemplateKind.FORMULA,
  template: fromJson(FormulaTemplateSchema, FORMULA_TEMPLATE_ZSCORE),
};
const STRATEGY: CatalogTemplate = {
  kind: TemplateKind.STRATEGY,
  template: fromJson(StrategyTemplateSchema, STRATEGY_TEMPLATE_MEANREV),
};
const SOURCE: CatalogTemplate = {
  kind: TemplateKind.SIGNAL_SOURCE,
  template: fromJson(SourceTemplateSchema, SOURCE_TEMPLATE_MEDIATED_WEBSITE),
};

function refusal(run: () => unknown): TemplateFieldError {
  try {
    run();
  } catch (error) {
    if (error instanceof TemplateFieldError) return error;
    throw error;
  }
  throw new Error('nothing was refused');
}

describe('template form pages', () => {
  it('names each kind in the address and reads it back', () => {
    expect(templateNewHref(TemplateKind.SIGNAL_SOURCE)).toBe(
      '/config-ui/templates/signal-source/new',
    );
    expect(templateEditHref(TemplateKind.FORMULA, 'tpl/a b')).toBe(
      '/config-ui/templates/formula/tpl%2Fa%20b/edit',
    );
    expect(templateKindFromSlug('strategy')).toBe(TemplateKind.STRATEGY);
    expect(templateKindFromSlug('signal-source')).toBe(TemplateKind.SIGNAL_SOURCE);
    expect(templateKindFromSlug('nope')).toBeUndefined();
  });

  it('starts a new form with every field of its kind empty', () => {
    const form = emptyTemplateForm(TemplateKind.FORMULA);
    expect(Object.keys(form)).toEqual(templateFields(TemplateKind.FORMULA).map((f) => f.key));
    expect(Object.values(form).every((value) => value === '')).toBe(true);
  });
});

describe('formFromTemplate', () => {
  it('reads a formula template', () => {
    expect(formFromTemplate(FORMULA)).toMatchObject({
      templateId: 'tpl-formula-zscore',
      name: 'Z-Score Reversion',
      source: 'result = {"value": 0.0}',
      warmupPeriod: '20',
    });
  });

  it('reads a strategy template with its components as JSON', () => {
    const form = formFromTemplate(STRATEGY);
    expect(form.strategyId).toBe(STRATEGY_TEMPLATE_MEANREV.payload.strategyId);
    expect(Array.isArray(JSON.parse(form.components))).toBe(true);
  });

  it('reads a signal-source template; an unset weight is an empty field', () => {
    const form = formFromTemplate(SOURCE);
    expect(form.sourceType).toBe(SOURCE_TEMPLATE_MEDIATED_WEBSITE.payload.sourceType);
    expect(JSON.parse(form.configJson)).toEqual(
      SOURCE_TEMPLATE_MEDIATED_WEBSITE.payload.configJson,
    );
    const bare: CatalogTemplate = {
      kind: TemplateKind.SIGNAL_SOURCE,
      template: create(SourceTemplateSchema, { meta: { templateId: 't' }, payload: {} }),
    };
    expect(formFromTemplate(bare).reliabilityWeight).toBe('');
  });
});

describe('buildTemplateInput', () => {
  it('refuses a blank template ID', () => {
    const error = refusal(() =>
      buildTemplateInput(
        TemplateKind.FORMULA,
        TemplateOperation.CREATE,
        emptyTemplateForm(TemplateKind.FORMULA),
        null,
      ),
    );
    expect(error.field).toBe('templateId');
  });

  it('builds a formula template and refuses a warm-up that is not a whole number', () => {
    const form: TemplateFormState = { ...formFromTemplate(FORMULA), warmupPeriod: '' };
    const input = buildTemplateInput(TemplateKind.FORMULA, TemplateOperation.UPDATE, form, FORMULA);
    expect(input.template.meta).toMatchObject({ templateId: 'tpl-formula-zscore' });
    expect(input.template.payload).toMatchObject({ warmupPeriod: 0, source: form.source });
    const error = refusal(() =>
      buildTemplateInput(
        TemplateKind.FORMULA,
        TemplateOperation.UPDATE,
        { ...form, warmupPeriod: '1.5' },
        FORMULA,
      ),
    );
    expect(error).toMatchObject({
      field: 'warmupPeriod',
      message: 'Warm-up period must be a non-negative integer',
    });
  });

  it('refuses strategy components that are not a JSON array of components', () => {
    const form = formFromTemplate(STRATEGY);
    const build = (components: string) => () =>
      buildTemplateInput(
        TemplateKind.STRATEGY,
        TemplateOperation.UPDATE,
        { ...form, components },
        STRATEGY,
      );
    expect(refusal(build('{')).message).toBe('Components is not valid JSON');
    expect(refusal(build('{}')).message).toBe('Components must be a JSON array');
    expect(refusal(build('[{"nope": 1}]')).message).toMatch(/^Components: /);
    expect(build('')().template.payload).toMatchObject({ components: [] });
  });

  it('keeps the payload fields the form does not show, and never changes the edited template', () => {
    const form = { ...formFromTemplate(SOURCE), extractionInstructions: 'Read the table.' };
    const input = buildTemplateInput(
      TemplateKind.SIGNAL_SOURCE,
      TemplateOperation.UPDATE,
      form,
      SOURCE,
    );
    expect(input.template.payload).toMatchObject({
      extractionInstructions: 'Read the table.',
      active: SOURCE.template.payload?.active,
    });
    expect(SOURCE.template.payload?.extractionInstructions).toBe('');
  });

  it('refuses a config that is not an object and a weight outside 0 to 1', () => {
    const form = formFromTemplate(SOURCE);
    const build = (over: Record<string, string>) => () =>
      buildTemplateInput(
        TemplateKind.SIGNAL_SOURCE,
        TemplateOperation.UPDATE,
        { ...form, ...over },
        SOURCE,
      );
    expect(refusal(build({ configJson: '[]' }))).toMatchObject({
      field: 'configJson',
      message: 'Config must be a JSON object',
    });
    expect(refusal(build({ configJson: 'x' })).message).toBe('Config is not valid JSON');
    expect(refusal(build({ reliabilityWeight: '1.5' }))).toMatchObject({
      field: 'reliabilityWeight',
      message: 'Reliability weight must be between 0 and 1',
    });
    expect(build({ reliabilityWeight: '' })().template.payload).not.toHaveProperty(
      'reliabilityWeight',
      expect.any(Number),
    );
  });
});
