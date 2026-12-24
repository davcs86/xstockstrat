<script lang="ts">
  import type { Snippet } from 'svelte';
  import { Card, Tabs } from '@hom3lab/tenant-kit-ui';

  // One card of a symbol-page section: its panels as tabs. Every panel stays MOUNTED (a hidden tab is hidden,
  // not removed), so a running backtest or a query in flight survives a change of tab.
  let {
    title,
    label,
    panels,
    panel,
    actions,
    ...rest
  }: {
    title: string;
    /** Names the tab list. */
    label: string;
    panels: { id: string; label: string }[];
    /** Draws the panel of an id. */
    panel: Snippet<[string]>;
    /** Beside the title. */
    actions?: Snippet;
    id?: string;
    class?: string;
  } = $props();

  let picked = $state('');
  // The first panel until one is chosen, and again when the chosen one is gone.
  const shown = $derived(panels.some((p) => p.id === picked) ? picked : (panels[0]?.id ?? ''));
</script>

{#if panels.length > 0}
  <Card.Root {...rest}>
    <Card.Header class="flex-row flex-wrap items-center justify-between gap-2">
      <Card.Title level={2}>{title}</Card.Title>
      {@render actions?.()}
    </Card.Header>
    <Card.Content>
      {#if panels.length === 1}
        {@render panel(panels[0].id)}
      {:else}
        <Tabs.Root bind:value={() => shown, (value) => (picked = value)}>
          <Tabs.List aria-label={label}>
            {#each panels as tab (tab.id)}
              <Tabs.Trigger value={tab.id} class="wrap-anywhere">{tab.label}</Tabs.Trigger>
            {/each}
          </Tabs.List>
          {#each panels as tab (tab.id)}
            <Tabs.Content value={tab.id} class="mt-3">{@render panel(tab.id)}</Tabs.Content>
          {/each}
        </Tabs.Root>
      {/if}
    </Card.Content>
  </Card.Root>
{/if}
