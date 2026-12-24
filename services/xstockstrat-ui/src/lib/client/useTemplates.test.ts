import { describe, expect, it, vi } from 'vitest';
import { TemplateKind } from '@xstockstrat/proto/common/v1/common_pb';

vi.mock('@/lib/browserClients/indicatorsClient', () => ({ indicatorsClient: {} }));
vi.mock('@/lib/browserClients/analysisClient', () => ({ analysisClient: {} }));
vi.mock('@/lib/browserClients/insightsIngestClient', () => ({ insightsIngestClient: {} }));
vi.mock('@/lib/browserClients/configUiIndicatorsClient', () => ({ configUiIndicatorsClient: {} }));
vi.mock('@/lib/browserClients/configUiAnalysisClient', () => ({ configUiAnalysisClient: {} }));
vi.mock('@/lib/browserClients/ingestClient', () => ({ ingestClient: {} }));

import { instanceHref, needsBearer, type CatalogTemplate } from './useTemplates';

const source = (sourceType: string) =>
  ({ kind: TemplateKind.SIGNAL_SOURCE, template: { payload: { sourceType } } }) as CatalogTemplate;

describe('needsBearer', () => {
  it('is true only for an mcp_client source template', () => {
    expect(needsBearer(source('mcp_client'))).toBe(true);
    expect(needsBearer(source('rss'))).toBe(false);
    expect(needsBearer({ kind: TemplateKind.FORMULA, template: {} } as CatalogTemplate)).toBe(
      false,
    );
  });
});

describe('instanceHref', () => {
  it('leads to the new object, with its id escaped', () => {
    expect(instanceHref(TemplateKind.FORMULA, 'a/b')).toBe('/insights/formulas/a%2Fb');
    expect(instanceHref(TemplateKind.STRATEGY, 'rsi_dip')).toBe('/insights/strategies/rsi_dip');
    expect(instanceHref(TemplateKind.SIGNAL_SOURCE, 'any')).toBe('/insights/signal-sources');
  });
});
