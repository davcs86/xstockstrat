<script lang="ts">
  import { goto } from '$app/navigation';
  import { page } from '$app/state';
  import { Badge, Card, Page, PageHeader } from '@hom3lab/tenant-kit-ui';
  import { APP_NAME } from '@/lib/app';
  import { useStrategies } from '@/lib/client/useStrategies';
  import { useStrategyDefinitions } from '@/lib/client/useStrategyDefinitions';
  import AccountPortfolioSelector from '@/lib/components/insights/AccountPortfolioSelector.svelte';
  import IndexChart from '@/lib/components/insights/IndexChart.svelte';
  import { ratingVariant, scoreColor } from '@/lib/scoreDisplay';

  const accountId = $derived(page.url.searchParams.get('account_id') ?? '');
  function chooseAccount(id: string) {
    const kept = [...page.url.searchParams].filter(([key]) => key !== 'account_id');
    const query = (id ? [...kept, ['account_id', id]] : kept)
      .map(([key, value]) => `${encodeURIComponent(key)}=${encodeURIComponent(value)}`)
      .join('&');
    void goto(`/insights?${query}`, { replace: true, reset: false });
  }

  // Every active definition, with its score where it has one: a strategy shows as soon as it is registered.
  const scores = useStrategies();
  const definitions = useStrategyDefinitions();
  const scored = $derived(scores.data?.strategies ?? []);
  const scoreById = $derived(new Map(scored.map((s) => [s.strategyId, s])));
  const top = $derived(scored[0]);
  const link =
    'inline-flex min-h-11 items-center text-(length:--font-size-secondary) font-semibold text-primary-ink hover:underline';
</script>

<svelte:head><title>Insights · {APP_NAME}</title></svelte:head>

<Page.Root width="fluid">
  <PageHeader title="Insights" />
  <Page.Grid>
    <AccountPortfolioSelector {accountId} onAccountChange={chooseAccount} />
    <Card.Root>
      <Card.Header class="flex flex-row flex-wrap items-center justify-between gap-2">
        <Card.Title level={2}>Strategy Scores</Card.Title>
        <a href="/insights/strategies" class={link}>View all →</a>
      </Card.Header>
      <Card.Content>
        {#if !definitions.data}
          <p class="text-(length:--font-size-secondary) text-muted-foreground">Loading…</p>
        {:else if definitions.data.definitions.length === 0}
          <p class="text-(length:--font-size-secondary) text-muted-foreground">
            No strategies yet.
            <a href="/insights/strategies" class={link}>Run a backtest</a>
          </p>
        {:else}
          <ul class="flex flex-col">
            {#each definitions.data.definitions as definition (definition.strategyId)}
              {@const score = scoreById.get(definition.strategyId)}
              <li>
                <a
                  href="/insights/strategies/{definition.strategyId}"
                  class="flex min-h-11 items-center justify-between gap-2 text-(length:--font-size-secondary) hover:underline"
                >
                  <span class="min-w-0 font-mono wrap-anywhere">
                    {definition.displayName || definition.strategyId}
                  </span>
                  <span class="flex shrink-0 items-center gap-2">
                    {#if score?.provisional}<Badge>Provisional</Badge>{/if}
                    {#if score?.rating}
                      <Badge class="tone-{ratingVariant(score.rating)}">{score.rating}</Badge>
                    {/if}
                    {#if score}
                      <span class="font-bold tabular-nums {scoreColor(score.overallScore)}">
                        {(score.overallScore * 100).toFixed(0)}%
                      </span>
                    {:else}
                      <span class="text-muted-foreground">Not scored</span>
                    {/if}
                  </span>
                </a>
              </li>
            {/each}
          </ul>
        {/if}
      </Card.Content>
    </Card.Root>
    <Card.Root class="col-span-full">
      <Card.Header class="flex flex-row flex-wrap items-center justify-between gap-2">
        <Card.Title level={2}>
          {top ? `${top.strategyId} — Score Trend` : 'Equity Curve'}
        </Card.Title>
        {#if top}
          <a href="/insights/strategies/{top.strategyId}" class={link}>Run backtest →</a>
        {/if}
      </Card.Header>
      <Card.Content>
        <IndexChart
          label="Strategy scores"
          summary={scored.length === 0
            ? 'Strategy scores will appear here once backtests are run'
            : `The overall score of each scored strategy, in percent (${scored.length}).`}
          series={[
            { name: 'Score', values: scored.map((s) => Math.round((s.overallScore ?? 0) * 100)) },
          ]}
          positions={scored.map((s) => s.strategyId)}
          positionHeader="Strategy"
          format={(value) => `${Math.round(value)}%`}
          empty="A line needs two scored strategies; the scores are in the Chart data."
        />
      </Card.Content>
    </Card.Root>
  </Page.Grid>
</Page.Root>
