<script lang="ts">
  import { Card } from '@hom3lab/tenant-kit-ui';
  import ConnectorUrlField from '@/lib/components/ConnectorUrlField.svelte';

  type ClientIds = {
    claude: string;
    claudeReadonly: string;
    claudeCode: string;
    claudeCodeReadonly: string;
  };

  // In auth.mode oidc the sign-in provider owns the connected apps: where to manage them, and what to paste.
  let {
    issuerUrl,
    clientIds,
    agentUrl,
  }: { issuerUrl: string | null; clientIds: ClientIds; agentUrl: string } = $props();

  const CLIENT_ID_ROWS: { key: keyof ClientIds; label: string }[] = [
    { key: 'claude', label: 'Claude.ai (full access)' },
    { key: 'claudeReadonly', label: 'Claude.ai (read-only)' },
    { key: 'claudeCode', label: 'Claude Code (full access)' },
    { key: 'claudeCodeReadonly', label: 'Claude Code (read-only)' },
  ];
  const rows = $derived(CLIENT_ID_ROWS.filter((row) => clientIds[row.key] !== ''));
</script>

<Card.Root>
  <Card.Header>
    <Card.Title>Connected apps are managed at your sign-in provider</Card.Title>
    <Card.Description>
      Apps such as Claude.ai connect to the xstockstrat MCP agent through your single sign-on
      provider. Review or remove their access there.
    </Card.Description>
  </Card.Header>
  <Card.Content class="flex flex-col gap-3.5">
    {#if issuerUrl}
      <a
        href={issuerUrl}
        target="_blank"
        rel="noopener noreferrer"
        class="flex min-h-11 items-center self-start font-semibold text-primary-ink hover:underline"
      >
        Open your sign-in provider
      </a>
    {/if}
    <ConnectorUrlField {agentUrl} />
    {#if rows.length > 0}
      <p class="text-(length:--font-size-secondary) text-muted-foreground">
        Paste the client ID for your app into the connector’s OAuth settings.
      </p>
      <dl class="flex flex-col gap-1 text-(length:--font-size-secondary)">
        {#each rows as row (row.key)}
          <div class="flex flex-wrap items-center gap-x-2">
            <dt class="text-muted-foreground">{row.label}</dt>
            <dd class="font-mono wrap-anywhere">{clientIds[row.key]}</dd>
          </div>
        {/each}
      </dl>
    {/if}
  </Card.Content>
</Card.Root>
