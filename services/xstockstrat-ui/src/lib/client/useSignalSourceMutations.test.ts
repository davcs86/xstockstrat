import { beforeEach, describe, expect, it, vi } from 'vitest';

const BEARER = 'bearer-secret-value';
const h = vi.hoisted(() => ({
  setConfig: vi.fn().mockResolvedValue({}),
  manageSignalSource: vi.fn().mockResolvedValue({}),
  instantiateTemplate: vi.fn().mockResolvedValue({ slug: 'new-source' }),
  mutationFn: undefined as ((input: never) => Promise<unknown>) | undefined,
}));

vi.mock('@/lib/browserClients/insightsConfigClient', () => ({
  insightsConfigClient: { setConfig: h.setConfig },
}));
vi.mock('@/lib/browserClients/insightsIngestClient', () => ({
  insightsIngestClient: {
    manageSignalSource: h.manageSignalSource,
    instantiateTemplate: h.instantiateTemplate,
  },
}));
vi.mock('./useInvalidatingMutation', () => ({
  useInvalidatingMutation: (mutationFn: (input: never) => Promise<unknown>) => {
    h.mutationFn = mutationFn;
    return {};
  },
}));

import {
  useInstantiateMcpSourceTemplate,
  useRegisterMcpClientSource,
} from './useSignalSourceMutations';

describe('mcp_client source writes', () => {
  beforeEach(() => {
    h.setConfig.mockClear();
    h.manageSignalSource.mockClear();
    h.instantiateTemplate.mockClear();
  });

  function expectSecretStored(): string {
    const [stored] = h.setConfig.mock.calls[0];
    expect(stored).toMatchObject({
      namespace: 'ingest',
      createKey: true,
      value: { value: { case: 'stringVal', value: BEARER }, isSecret: true },
    });
    expect(stored.key).toMatch(/^mcp_credential\.[0-9a-f-]{36}$/);
    return `ingest.${stored.key}`;
  }

  it('store the bearer as a secret first, then register the source with only its reference', async () => {
    useRegisterMcpClientSource();
    await h.mutationFn!({ source: { slug: 'mine' }, bearerToken: BEARER } as never);
    const ref = expectSecretStored();
    expect(h.setConfig.mock.invocationCallOrder[0]).toBeLessThan(
      h.manageSignalSource.mock.invocationCallOrder[0],
    );
    const [registered] = h.manageSignalSource.mock.calls[0];
    expect(registered).toEqual({
      operation: 'register',
      source: { slug: 'mine' },
      credentialsRef: ref,
    });
    expect(JSON.stringify(registered)).not.toContain(BEARER);
  });

  it('do not register a source whose secret could not be stored', async () => {
    h.setConfig.mockRejectedValueOnce(new Error('denied'));
    useRegisterMcpClientSource();
    await expect(
      h.mutationFn!({ source: { slug: 'mine' }, bearerToken: BEARER } as never),
    ).rejects.toThrow('denied');
    expect(h.manageSignalSource).not.toHaveBeenCalled();
  });

  it('instantiate a template with the reference and answer the new slug', async () => {
    useInstantiateMcpSourceTemplate();
    const slug = await h.mutationFn!({ templateId: 't1', bearerToken: BEARER } as never);
    expect(slug).toBe('new-source');
    expect(h.instantiateTemplate).toHaveBeenCalledWith({
      templateId: 't1',
      credentialsRef: expectSecretStored(),
    });
  });
});
