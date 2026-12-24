<script lang="ts">
  import { Alert, Badge, Button, Card } from '@hom3lab/tenant-kit-ui';
  import type { StrategyDefinition } from '@xstockstrat/proto/analysis/v1/analysis_pb';
  import {
    useIsAdmin,
    useLiveStrategyDefinitions,
    useSetStrategyLive,
    useStrategyAlerts,
  } from '@/lib/client/useLiveStrategies';
  import DataTable, { type Column } from '@/lib/components/DataTable.svelte';

  // The strategies that may trade live. A strategy's name opens its recent alerts under the table; only an
  // admin sees the live switch (the BFF decides on every call).
  const admin = useIsAdmin();
  const definitions = useLiveStrategyDefinitions();
  const setLive = useSetStrategyLive();
  let selectedId = $state('');
  const alerts = useStrategyAlerts(() => selectedId);
  const strategies = $derived(definitions.data?.definitions ?? []);

  const columns = $derived<Column<StrategyDefinition>[]>([
    {
      key: 'strategy',
      header: 'Strategy',
      sort: (a, b) => (a.displayName || a.strategyId).localeCompare(b.displayName || b.strategyId),
    },
    { key: 'status', header: 'Status' },
    { key: 'live', header: 'Live' },
    ...(admin.data ? [{ key: 'action', header: 'Action' }] : []),
  ]);
</script>

<Card.Root class="col-span-full">
  <Card.Header><Card.Title level={2}>Live Strategies</Card.Title></Card.Header>
  <Card.Content class="flex flex-col gap-3">
    {#if setLive.isError}
      <Alert.Root variant="destructive">
        <Alert.Description>Could not update live status — admin scope required.</Alert.Description>
      </Alert.Root>
    {/if}
    {#if definitions.isLoading}
      <p class="text-muted-foreground">Loading strategies…</p>
    {:else if strategies.length === 0}
      <p class="text-muted-foreground">No strategies defined.</p>
    {:else}
      <DataTable label="Live Strategies" {columns} rows={strategies} key={(s) => s.strategyId}>
        {#snippet cell(strategy, column)}
          {#if column.key === 'strategy'}
            <button
              type="button"
              class="inline-flex min-h-11 min-w-11 items-center text-left font-semibold text-primary-ink hover:underline"
              aria-expanded={selectedId === strategy.strategyId}
              onclick={() =>
                (selectedId = selectedId === strategy.strategyId ? '' : strategy.strategyId)}
            >
              {strategy.displayName || strategy.strategyId}
            </button>
          {:else if column.key === 'status'}
            <Badge>{strategy.active ? 'active' : 'inactive'}</Badge>
          {:else if column.key === 'live'}
            <Badge>{strategy.liveEnabled ? 'on' : 'off'}</Badge>
          {:else if column.key === 'action'}
            <Button
              variant={strategy.liveEnabled ? 'outline' : 'default'}
              disabled={setLive.isPending}
              onclick={() =>
                setLive.mutate({
                  strategyId: strategy.strategyId,
                  liveEnabled: !strategy.liveEnabled,
                })}
            >
              {strategy.liveEnabled ? 'Disable' : 'Enable'}
            </Button>
          {/if}
        {/snippet}
      </DataTable>
    {/if}
    {#if selectedId}
      <section class="flex flex-col gap-2">
        <h3 class="font-semibold">Recent strategy alerts — {selectedId}</h3>
        {#each alerts.data ?? [] as alert (alert.alertId)}
          <p class="flex justify-between gap-2 text-(length:--font-size-secondary)">
            <span>{alert.title}</span>
            <span class="text-muted-foreground">
              {alert.createdAt
                ? new Date(Number(alert.createdAt.seconds) * 1000).toLocaleString()
                : ''}
            </span>
          </p>
        {:else}
          <p class="text-muted-foreground">No recent strategy alerts.</p>
        {/each}
      </section>
    {/if}
  </Card.Content>
</Card.Root>
