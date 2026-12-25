import { insightsConfigClient } from '@/lib/browserClients/insightsConfigClient';
import { insightsIngestClient } from '@/lib/browserClients/insightsIngestClient';
import { useInvalidatingMutation } from './useInvalidatingMutation';

type ManageSignalSourceInput = Parameters<typeof insightsIngestClient.manageSignalSource>[0];

const SOURCE_KEYS = [['signal-sources'], ['insights-signal-sources']];

/** A person's own source, written through the insights BFF: the backend refuses a system or foreign row. */
export function useManageSignalSource() {
  return useInvalidatingMutation(
    (req: ManageSignalSourceInput) => insightsIngestClient.manageSignalSource(req),
    SOURCE_KEYS,
    { meta: { errorHandled: true } },
  );
}

/** Stores a bearer as the caller's own encrypted secret under an opaque key; answers its `credentials_ref`. */
async function writeOwnBearerSecret(bearerToken: string, reason: string): Promise<string> {
  const key = `mcp_credential.${crypto.randomUUID()}`;
  await insightsConfigClient.setConfig({
    namespace: 'ingest',
    key,
    value: { value: { case: 'stringVal', value: bearerToken }, isSecret: true },
    reason,
    createKey: true,
  });
  return `ingest.${key}`;
}

/**
 * Registers a `mcp_client` source secret first: the bearer is stored, then the source names it by
 * `credentials_ref`, never in `config_json`. A failed register leaves a redacted orphan for the operator sweep.
 */
export function useRegisterMcpClientSource() {
  return useInvalidatingMutation(
    async ({
      source,
      bearerToken,
    }: {
      source: ManageSignalSourceInput['source'];
      bearerToken: string;
    }) =>
      insightsIngestClient.manageSignalSource({
        operation: 'register',
        source,
        credentialsRef: await writeOwnBearerSecret(
          bearerToken,
          `bearer for mcp_client source ${source?.slug ?? ''}`,
        ),
      }),
    SOURCE_KEYS,
    // Its form tells the failure itself.
    { meta: { errorHandled: true } },
  );
}

/** Instantiates a `mcp_client` source template with the caller's own bearer; resolves to the new slug. */
export function useInstantiateMcpSourceTemplate() {
  return useInvalidatingMutation(
    async ({ templateId, bearerToken }: { templateId: string; bearerToken: string }) => {
      const credentialsRef = await writeOwnBearerSecret(
        bearerToken,
        `bearer for mcp_client template ${templateId}`,
      );
      return (await insightsIngestClient.instantiateTemplate({ templateId, credentialsRef })).slug;
    },
    SOURCE_KEYS,
    // Its form tells the failure itself.
    { meta: { errorHandled: true } },
  );
}
