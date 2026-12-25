<script lang="ts">
  import { Button, Field, Input } from '@hom3lab/tenant-kit-ui';

  // The MCP connector URL (AGENT_PUBLIC_URL) with its copy action, which needs JavaScript.
  let { agentUrl }: { agentUrl: string } = $props();

  let copied = $state(false);

  async function copy() {
    try {
      await navigator.clipboard.writeText(agentUrl);
      copied = true;
    } catch {
      // No clipboard: the value stays in the field to copy by hand.
    }
  }
</script>

<Field label="MCP connector URL">
  {#snippet children(control)}
    <div class="flex flex-wrap gap-2">
      <Input {...control} readonly value={agentUrl} class="flex-[1_1_7rem] font-mono" />
      <Button variant="outline" class="noscript:hidden" disabled={!agentUrl} onclick={copy}>
        Copy
      </Button>
    </div>
  {/snippet}
</Field>
<p aria-live="polite" class="text-(length:--font-size-secondary-sm) empty:hidden">
  {copied ? 'Copied' : ''}
</p>
