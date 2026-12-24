<script lang="ts">
  import { goto } from '$app/navigation';
  import { Alert, Badge, Button, Card, Page, PageHeader } from '@hom3lab/tenant-kit-ui';
  import Plus from '@lucide/svelte/icons/plus';
  import {
    StrategyOperation,
    type StrategyDefinition,
  } from '@xstockstrat/proto/analysis/v1/analysis_pb';
  import { APP_NAME } from '@/lib/app';
  import { useIsAdmin } from '@/lib/client/useLiveStrategies';
  import { useStrategies } from '@/lib/client/useStrategies';
  import { useManageStrategy, useStrategyDefinitions } from '@/lib/client/useStrategyDefinitions';
  import DataTable, { type Column } from '@/lib/components/DataTable.svelte';
  import RowMenu from '@/lib/components/RowMenu.svelte';
  import StatTile from '@/lib/components/StatTile.svelte';
  import StrategyAnalyticsCell from '@/lib/components/insights/StrategyAnalyticsCell.svelte';
  import { scoreColor } from '@/lib/scoreDisplay';

  // The registered definitions are the list: a strategy shows as soon as it is registered, scored or not.
  // An admin also sees the deactivated ones.
  const admin = useIsAdmin();
  const definitionsQuery = useStrategyDefinitions(() => admin.data);
  const scores = useStrategies();
  const manage = useManageStrategy();

  const definitions = $derived(definitionsQuery.data?.definitions ?? []);
  const scoreById = $derived(
    new Map((scores.data?.strategies ?? []).map((s) => [s.strategyId, s])),
  );
  // Active, Paused and Off, never Live or Paper: those are the account's trading mode.
  const stateOf = (d: StrategyDefinition) =>
    !d.active ? 'Off' : d.liveEnabled ? 'Active' : 'Paused';
  const activeCount = $derived(definitions.filter((d) => stateOf(d) === 'Active').length);
  const pausedCount = $derived(definitions.filter((d) => stateOf(d) === 'Paused').length);
  const scored = $derived(definitions.filter((d) => scoreById.has(d.strategyId)));
  const averageScore = $derived(
    scored.length
      ? scored.reduce((sum, d) => sum + Number(scoreById.get(d.strategyId)?.overallScore ?? 0), 0) /
          scored.length
      : null,
  );
  const scoreOf = (d: StrategyDefinition) => scoreById.get(d.strategyId)?.overallScore ?? -1;
  const nameOf = (d: StrategyDefinition) => d.displayName || d.strategyId;

  const ANALYTICS = ['signals30d', 'taken', 'hitRate', 'expectancy', 'maxDrawdown'] as const;
  const columns: Column<StrategyDefinition>[] = [
    { key: 'strategy', header: 'Strategy', sort: (a, b) => nameOf(a).localeCompare(nameOf(b)) },
    { key: 'state', header: 'State', sort: (a, b) => stateOf(a).localeCompare(stateOf(b)) },
    { key: 'signals30d', header: 'Signals 30d', numeric: true },
    { key: 'taken', header: 'Taken', numeric: true },
    { key: 'hitRate', header: 'Hit rate', numeric: true },
    { key: 'expectancy', header: 'Expectancy', numeric: true },
    { key: 'maxDrawdown', header: 'Max DD', numeric: true },
    { key: 'score', header: 'Score', numeric: true, sort: (a, b) => scoreOf(a) - scoreOf(b) },
    { key: 'actions', header: 'Actions' },
  ];
  const cellLink = 'inline-flex min-h-11 min-w-11 items-center text-primary-ink hover:underline';
</script>

<svelte:head><title>Strategies · {APP_NAME}</title></svelte:head>

<Page.Root>
  <PageHeader
    title="Strategies"
    description="{activeCount} active · these are what put signals in your queue."
  >
    {#snippet actions()}
      {#if admin.data}
        <Button href="/insights/strategies/new">
          <Plus aria-hidden="true" />
          New Strategy
        </Button>
      {/if}
    {/snippet}
  </PageHeader>

  {#if definitionsQuery.isLoading}
    <p class="text-(length:--font-size-secondary) text-muted-foreground">Loading strategies…</p>
  {:else if definitionsQuery.error}
    <Alert.Root variant="destructive">
      <Alert.Description>Failed to load strategies</Alert.Description>
    </Alert.Root>
  {:else if definitionsQuery.data && definitions.length === 0}
    <p class="text-(length:--font-size-secondary) text-muted-foreground">
      No strategies registered yet. Create one with “New Strategy”, or run a backtest.
    </p>
  {:else if definitionsQuery.data}
    <Card.Root>
      <Card.Content class="grid grid-cols-2 sm:grid-cols-4">
        <StatTile
          label="Active strategies"
          value={activeCount}
          tone="gain"
          sub={pausedCount > 0 ? `${pausedCount} paused` : undefined}
        />
        <StatTile label="Registered" value={definitions.length} sub="incl. inactive" />
        <StatTile
          label="Scored"
          value={scored.length}
          tone="accent"
          sub="of {definitions.length}"
        />
        <StatTile
          label="Blended score"
          value={averageScore === null ? '—' : `${(averageScore * 100).toFixed(0)}%`}
          sub="mean overall"
        />
      </Card.Content>
    </Card.Root>
    <Card.Root>
      <Card.Content>
        <DataTable label="Strategies" {columns} rows={definitions} key={(d) => d.strategyId}>
          {#snippet cell(definition, column)}
            {@const id = definition.strategyId}
            {#if column.key === 'strategy'}
              <a href="/insights/strategies/{id}" class="{cellLink} font-mono font-semibold">
                {nameOf(definition)}
              </a>
            {:else if column.key === 'state'}
              {@const state = stateOf(definition)}
              <Badge
                class={state === 'Active'
                  ? 'tone-buy'
                  : state === 'Paused'
                    ? 'tone-warning'
                    : undefined}
              >
                {state}
              </Badge>
            {:else if column.key === 'score'}
              {@const score = scoreById.get(id)}
              <span class="font-semibold {score ? scoreColor(score.overallScore) : ''}">
                {score ? `${(score.overallScore * 100).toFixed(0)}%` : '—'}
              </span>
            {:else if column.key === 'actions'}
              {#if admin.data}
                <RowMenu
                  label="Actions for {id}"
                  testId="actions-{id}"
                  actions={[
                    {
                      label: 'Edit',
                      onSelect: () => void goto(`/insights/strategies/${id}/edit`),
                    },
                    ...(definition.active
                      ? [
                          {
                            label: 'Deactivate',
                            destructive: true,
                            disabled: manage.isPending,
                            onSelect: () =>
                              manage.mutate({
                                operation: StrategyOperation.DEACTIVATE,
                                definition: { strategyId: id },
                              }),
                            confirm: {
                              title: 'Deactivate strategy',
                              description: `Deactivate strategy "${id}"? It will no longer appear in the active list.`,
                            },
                          },
                        ]
                      : []),
                  ]}
                />
              {:else}
                <a href="/insights/strategies/{id}" class={cellLink}>
                  Open<span class="sr-only"> {id}</span> →
                </a>
              {/if}
            {:else}
              <StrategyAnalyticsCell
                strategyId={id}
                field={ANALYTICS.find((f) => f === column.key) ?? 'signals30d'}
              />
            {/if}
          {/snippet}
        </DataTable>
      </Card.Content>
    </Card.Root>
  {/if}
</Page.Root>
