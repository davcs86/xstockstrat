<script lang="ts">
  import { Alert, Badge, Card, Progress, cn } from '@hom3lab/tenant-kit-ui';
  import { ReadinessRule } from '@xstockstrat/proto/analysis/v1/analysis_pb';
  import {
    useOpportunities,
    useReadiness,
    useStrategyAnalytics,
  } from '@/lib/client/useOpportunities';
  import EnumBadge from '@/lib/components/EnumBadge.svelte';
  import { CONDITION_STATE } from '@/lib/opportunityShared';
  import { EVALUATION_FAILED_PROVENANCE, READINESS_CUE } from '@/lib/readinessCue';
  import { readinessState } from '@/lib/readinessRollup';
  import StrategyPicker from './StrategyPicker.svelte';

  // A strategy's traced conditions for one symbol. The strategy is the page's explicit choice: with none
  // chosen the panel asks for one, and never makes up a signal→strategy binding.
  let {
    symbol,
    strategyId,
    onStrategyChange,
  }: { symbol: string; strategyId: string; onStrategyChange: (id: string) => void } = $props();

  const opportunities = useOpportunities(() => ({ symbol }));
  const pairRow = $derived(
    (opportunities.data?.pages.flatMap((p) => p.opportunities) ?? []).find(
      (o) => o.symbol === symbol && o.strategyId === strategyId,
    ),
  );
  // A held pair (provenance "position") is traced against the EXIT rule, any other against ENTRY.
  const isHeld = $derived(pairRow?.provenance.includes('position') ?? false);
  const evalFailed = $derived(pairRow?.provenance.includes(EVALUATION_FAILED_PROVENANCE) ?? false);
  const ruleWord = $derived(isHeld ? 'exit' : 'entry');

  const readinessQuery = useReadiness(() => ({
    strategyId,
    symbols: symbol ? [symbol] : [],
    rule: isHeld ? ReadinessRule.EXIT : ReadinessRule.ENTRY,
  }));
  const readiness = $derived(readinessQuery.query.data?.readiness[0]);
  const noConditions = $derived(!readiness || readiness.conditions.length === 0);
  const analytics = useStrategyAnalytics(() => strategyId || undefined);

  const MUTED = 'text-(length:--font-size-secondary) text-muted-foreground';
</script>

{#snippet metric(label: string, value: string, valueClass = '')}
  <div class="flex flex-col">
    <dt class="text-(length:--font-size-meta) text-muted-foreground">{label}</dt>
    <dd class={cn('font-mono tabular-nums', valueClass)}>{value}</dd>
  </div>
{/snippet}

<Card.Root data-testid="signal-readiness">
  <Card.Header class="flex-row flex-wrap items-center justify-between gap-3">
    <Card.Title level={2}>Why this fired</Card.Title>
    <StrategyPicker
      value={strategyId}
      onChange={onStrategyChange}
      ariaLabel="Strategy for Why this fired"
    />
  </Card.Header>
  <Card.Content class="flex flex-col gap-3">
    {#if pairRow?.fundamentalsUnavailable}
      <Alert.Root data-testid="readiness-fundamentals-unavailable">
        <Alert.Description>
          This strategy requires fundamentals and {symbol} has none — entry is not evaluated.
        </Alert.Description>
      </Alert.Root>
    {/if}
    {#if !strategyId}
      <p class={MUTED}>Select a strategy to evaluate its conditions against {symbol}.</p>
    {:else if readinessQuery.query.isPending}
      <p class={MUTED}>Evaluating conditions…</p>
    {:else if readinessQuery.isNotFound}
      <p class={MUTED}>This strategy no longer exists — pick another.</p>
    {:else if readinessQuery.query.error}
      <Alert.Root variant="destructive">
        <Alert.Description>Failed to evaluate readiness.</Alert.Description>
      </Alert.Root>
    {:else if readiness?.formulaUnreadable}
      <Alert.Root data-testid="readiness-formula-unreadable">
        <Alert.Description>
          A formula in this strategy isn't readable by your account (missing, private to another
          user, or its author record needs repair), so readiness can't be shown here.
        </Alert.Description>
      </Alert.Root>
    {:else if evalFailed && noConditions}
      <Alert.Root data-testid="readiness-evaluation-failed">
        <Alert.Description>Evaluation failed for {symbol}.</Alert.Description>
      </Alert.Root>
    {:else if !readiness || noConditions}
      <p class={MUTED}>This strategy has no {ruleWord} conditions to evaluate.</p>
    {:else}
      <div class="flex flex-wrap items-center gap-3">
        <Progress
          class="w-40"
          aria-label="Conditions passing"
          value={Math.round(readiness.conviction * 100)}
        />
        <span class="font-mono text-(length:--font-size-secondary) tabular-nums">
          {readiness.passingConditions}/{readiness.totalConditions} conditions
        </span>
        {#if readinessState(readiness) === 'firing'}
          <EnumBadge render={READINESS_CUE.firing} testId="readiness-cue-firing" />
        {/if}
        {#if isHeld}<Badge data-testid="readiness-exit-rule">exit rule</Badge>{/if}
      </div>
      <ul class="divide-y rounded-(--radius-input) border">
        {#each readiness.conditions as condition, i (i)}
          <li
            class="flex flex-wrap items-center gap-x-3 gap-y-1 px-3 py-2 text-(length:--font-size-secondary)"
          >
            <EnumBadge render={CONDITION_STATE[condition.state]} />
            <span class="font-mono wrap-anywhere">
              {condition.refName}
              {condition.fn}
              <span class="tabular-nums">{condition.threshold.toFixed(2)}</span>
            </span>
            <span class="ml-auto font-mono text-muted-foreground tabular-nums">
              {condition.lhsValue.toFixed(2)}
            </span>
            <span
              class={cn(
                'w-16 text-right font-mono text-(length:--font-size-meta) tabular-nums',
                condition.distanceToThreshold >= 0 ? 'text-buy' : 'text-sell',
              )}
            >
              {condition.distanceToThreshold >= 0 ? '+' : ''}{(
                condition.distanceToThreshold * 100
              ).toFixed(1)}%
            </span>
          </li>
        {/each}
      </ul>
    {/if}

    {#if strategyId && analytics.data}
      <div class="border-t pt-3" data-testid="strategy-track-record">
        <p class="mb-2 text-(length:--font-size-meta-sm) font-semibold text-muted-foreground">
          Strategy track record
        </p>
        <dl
          class="grid grid-cols-2 gap-x-6 gap-y-1.5 text-(length:--font-size-secondary) sm:grid-cols-4"
        >
          {@render metric('Signals 30d', String(analytics.data.signals30d))}
          {@render metric('Taken', String(analytics.data.taken))}
          {@render metric('Hit rate', `${(analytics.data.blendedHitRate * 100).toFixed(0)}%`)}
          {@render metric(
            'Expectancy',
            analytics.data.expectancy.toFixed(2),
            analytics.data.expectancy >= 0 ? 'text-buy' : 'text-destructive',
          )}
        </dl>
      </div>
    {/if}
  </Card.Content>
</Card.Root>
