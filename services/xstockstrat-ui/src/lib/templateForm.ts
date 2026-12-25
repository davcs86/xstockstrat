import {
  clone,
  create,
  fromJson,
  toJson,
  type DescMessage,
  type JsonObject,
  type JsonValue,
  type MessageShape,
} from '@bufbuild/protobuf';
import { TemplateKind, type TemplateOperation } from '@xstockstrat/proto/common/v1/common_pb';
import {
  StrategyComponentSchema,
  StrategyDefinitionSchema,
} from '@xstockstrat/proto/analysis/v1/analysis_pb';
import { RegisterFormulaRequestSchema } from '@xstockstrat/proto/indicators/v1/indicators_pb';
import { SignalSourceSchema } from '@xstockstrat/proto/ingest/v1/ingest_pb';
import type { CatalogKind, CatalogTemplate, ManageTemplateInput } from '@/lib/client/useTemplates';

// The admin template form of /config-ui/templates: its fields per kind, and the message it sends.

export interface TemplateField {
  key: string;
  label: string;
  multiline?: boolean;
  placeholder?: string;
}

export type TemplateFormState = Record<string, string>;

/** A field whose text does not parse; `field` is its key. */
export class TemplateFieldError extends Error {
  constructor(
    readonly field: string,
    message: string,
  ) {
    super(message);
  }
}

/** The path segment of each kind's form pages. */
const KIND_SLUG: Record<CatalogKind, string> = {
  [TemplateKind.FORMULA]: 'formula',
  [TemplateKind.STRATEGY]: 'strategy',
  [TemplateKind.SIGNAL_SOURCE]: 'signal-source',
};

export const templateNewHref = (kind: CatalogKind) => `/config-ui/templates/${KIND_SLUG[kind]}/new`;

export const templateEditHref = (kind: CatalogKind, templateId: string) =>
  `/config-ui/templates/${KIND_SLUG[kind]}/${encodeURIComponent(templateId)}/edit`;

export function templateKindFromSlug(slug: string): CatalogKind | undefined {
  const found = Object.entries(KIND_SLUG).find(([, value]) => value === slug);
  return found ? (Number(found[0]) as CatalogKind) : undefined;
}

const META_FIELDS: TemplateField[] = [
  { key: 'templateId', label: 'Template ID', placeholder: 'e.g. tpl-zscore' },
  { key: 'name', label: 'Name' },
  { key: 'description', label: 'Description' },
];

// The payload is edited as these fields per kind; one not shown here is kept on edit.
const PAYLOAD_FIELDS: Record<CatalogKind, TemplateField[]> = {
  [TemplateKind.FORMULA]: [
    { key: 'source', label: 'Formula source', multiline: true },
    { key: 'warmupPeriod', label: 'Warm-up period (bars)', placeholder: '0' },
  ],
  [TemplateKind.STRATEGY]: [
    { key: 'strategyId', label: 'Strategy ID', placeholder: 'e.g. mean_reversion' },
    { key: 'displayName', label: 'Display name' },
    {
      key: 'components',
      label: 'Components (JSON array; formulaId holds a formula template ID)',
      multiline: true,
      placeholder: '[{"refName": "z", "formulaId": "tpl-zscore"}]',
    },
    { key: 'entryRule', label: 'Entry rule' },
    { key: 'exitRule', label: 'Exit rule' },
  ],
  [TemplateKind.SIGNAL_SOURCE]: [
    { key: 'slug', label: 'Default slug' },
    { key: 'displayName', label: 'Display name' },
    { key: 'sourceType', label: 'Source type', placeholder: 'e.g. simple_website' },
    { key: 'extractorModule', label: 'Extractor module' },
    { key: 'extractionInstructions', label: 'Extraction instructions', multiline: true },
    { key: 'reliabilityWeight', label: 'Reliability weight (0–1)', placeholder: '1' },
    { key: 'configJson', label: 'Config (JSON object)', multiline: true, placeholder: '{}' },
  ],
};

export const templateFields = (kind: CatalogKind): TemplateField[] => [
  ...META_FIELDS,
  ...PAYLOAD_FIELDS[kind],
];

export function emptyTemplateForm(kind: CatalogKind): TemplateFormState {
  return Object.fromEntries(templateFields(kind).map((f) => [f.key, '']));
}

export function formFromTemplate(row: CatalogTemplate): TemplateFormState {
  const meta = row.template.meta;
  const base = {
    templateId: meta?.templateId ?? '',
    name: meta?.name ?? '',
    description: meta?.description ?? '',
  };
  switch (row.kind) {
    case TemplateKind.FORMULA: {
      const p = row.template.payload;
      return { ...base, source: p?.source ?? '', warmupPeriod: String(p?.warmupPeriod ?? 0) };
    }
    case TemplateKind.STRATEGY: {
      const p = row.template.payload;
      const components = (p?.components ?? []).map((c) => toJson(StrategyComponentSchema, c));
      return {
        ...base,
        strategyId: p?.strategyId ?? '',
        displayName: p?.displayName ?? '',
        components: JSON.stringify(components, null, 2),
        entryRule: p?.entryRule ?? '',
        exitRule: p?.exitRule ?? '',
      };
    }
    case TemplateKind.SIGNAL_SOURCE: {
      const p = row.template.payload;
      return {
        ...base,
        slug: p?.slug ?? '',
        displayName: p?.displayName ?? '',
        sourceType: p?.sourceType ?? '',
        extractorModule: p?.extractorModule ?? '',
        extractionInstructions: p?.extractionInstructions ?? '',
        reliabilityWeight: p?.reliabilityWeight !== undefined ? String(p.reliabilityWeight) : '',
        configJson: JSON.stringify(p?.configJson ?? {}, null, 2),
      };
    }
  }
}

function parseJson(raw: string, field: string, label: string, fallback: JsonValue): JsonValue {
  if (raw.trim() === '') return fallback;
  try {
    return JSON.parse(raw) as JsonValue;
  } catch {
    throw new TemplateFieldError(field, `${label} is not valid JSON`);
  }
}

/** A fresh payload seeded from the edited template's, so fields not shown survive; never mutates it. */
function payloadFrom<D extends DescMessage>(
  schema: D,
  prior: MessageShape<D> | undefined,
  fields: Partial<MessageShape<D>>,
): MessageShape<D> {
  return Object.assign(prior ? clone(schema, prior) : create(schema), fields);
}

/** The ManageTemplate message of a form; throws a `TemplateFieldError` for a field that does not parse. */
export function buildTemplateInput(
  kind: CatalogKind,
  operation: TemplateOperation,
  form: TemplateFormState,
  existing: CatalogTemplate | null,
): ManageTemplateInput {
  const templateId = form.templateId.trim();
  if (templateId === '') throw new TemplateFieldError('templateId', 'Enter a template ID');
  const meta = { templateId, kind, name: form.name, description: form.description };
  switch (kind) {
    case TemplateKind.FORMULA: {
      const prior = existing?.kind === kind ? existing.template.payload : undefined;
      const warmup = Number(form.warmupPeriod || '0');
      if (!Number.isInteger(warmup) || warmup < 0) {
        throw new TemplateFieldError(
          'warmupPeriod',
          'Warm-up period must be a non-negative integer',
        );
      }
      return {
        kind,
        operation,
        template: {
          meta,
          payload: payloadFrom(RegisterFormulaRequestSchema, prior, {
            name: form.name,
            description: form.description,
            source: form.source,
            warmupPeriod: warmup,
          }),
        },
      };
    }
    case TemplateKind.STRATEGY: {
      const prior = existing?.kind === kind ? existing.template.payload : undefined;
      const raw = parseJson(form.components, 'components', 'Components', []);
      if (!Array.isArray(raw)) {
        throw new TemplateFieldError('components', 'Components must be a JSON array');
      }
      let components;
      try {
        components = raw.map((c) => fromJson(StrategyComponentSchema, c));
      } catch (e) {
        throw new TemplateFieldError(
          'components',
          `Components: ${e instanceof Error ? e.message : 'invalid component'}`,
        );
      }
      return {
        kind,
        operation,
        template: {
          meta,
          payload: payloadFrom(StrategyDefinitionSchema, prior, {
            strategyId: form.strategyId.trim(),
            displayName: form.displayName,
            components,
            entryRule: form.entryRule,
            exitRule: form.exitRule,
          }),
        },
      };
    }
    case TemplateKind.SIGNAL_SOURCE: {
      const prior = existing?.kind === kind ? existing.template.payload : undefined;
      const config = parseJson(form.configJson, 'configJson', 'Config', {});
      if (config === null || typeof config !== 'object' || Array.isArray(config)) {
        throw new TemplateFieldError('configJson', 'Config must be a JSON object');
      }
      const weightRaw = form.reliabilityWeight.trim();
      const weight = weightRaw === '' ? undefined : Number(weightRaw);
      if (weight !== undefined && (Number.isNaN(weight) || weight < 0 || weight > 1)) {
        throw new TemplateFieldError(
          'reliabilityWeight',
          'Reliability weight must be between 0 and 1',
        );
      }
      return {
        kind,
        operation,
        template: {
          meta,
          payload: payloadFrom(SignalSourceSchema, prior, {
            slug: form.slug.trim(),
            displayName: form.displayName,
            sourceType: form.sourceType.trim(),
            extractorModule: form.extractorModule,
            extractionInstructions: form.extractionInstructions,
            configJson: config as JsonObject,
            reliabilityWeight: weight,
          }),
        },
      };
    }
  }
}
