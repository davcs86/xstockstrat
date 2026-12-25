<script lang="ts">
  import { Card, cn } from '@hom3lab/tenant-kit-ui';
  import type { Opportunity } from '@xstockstrat/proto/analysis/v1/analysis_pb';
  import { useStrategyAnalytics } from '@/lib/client/useOpportunities';
  import EnumBadge from '@/lib/components/EnumBadge.svelte';
  import { FUNDAMENTALS_GAP, OPPORTUNITY_ACTION } from '@/lib/opportunityShared';
  import {
    EVALUATION_FAILED_CUE,
    EVALUATION_FAILED_PROVENANCE,
    READINESS_CUE,
  } from '@/lib/readinessCue';
  import { compositeColor, formatComposite } from '@/lib/scoreDisplay';

  // One live-strategy opportunity of the symbol. Conviction is an ordinal, shown as a number beside the
  // authoritative "N/M conditions", never as a percentage of confidence.
  let { opportunity }: { opportunity: Opportunity } = $props();

  const analytics = useStrategyAnalytics(() => opportunity.strategyId || undefined);
  const held = $derived(opportunity.provenance.includes('position'));
  const evalFailed = $derived(opportunity.provenance.includes(EVALUATION_FAILED_PROVENANCE));
  const validUntil = $derived(
    opportunity.validUntil?.seconds
      ? new Date(Number(opportunity.validUntil.seconds) * 1000).toTimeString().slice(0, 5)
      : null,
  );
  const meta = $derived(
    [
      opportunity.strategyId,
      opportunity.source,
      validUntil ? `valid until ${validUntil}` : '',
    ].filter(Boolean),
  );
  const EYEBROW = 'text-(length:--font-size-meta-sm) font-semibold text-muted-foreground';
</script>

<div class="flex flex-col gap-2">
  <div class="flex flex-wrap items-center justify-between gap-3">
    <Card.Title level={3}>Opportunity</Card.Title>
    <!-- A row that cannot be acted on shows why in place of its action; a held one keeps its action. -->
    {#if opportunity.fundamentalsUnavailable}
      <EnumBadge
        render={FUNDAMENTALS_GAP[opportunity.fundamentalsGap]}
        testId="detail-fundamentals-unavailable"
      />
    {:else}
      <div class="flex flex-wrap items-center gap-2">
        {#if held || (!opportunity.formulaUnreadable && !evalFailed)}
          <EnumBadge render={OPPORTUNITY_ACTION[opportunity.action]} />
        {/if}
        {#if opportunity.formulaUnreadable}
          <EnumBadge render={READINESS_CUE.unreadable} testId="detail-formula-unreadable" />
        {/if}
        {#if evalFailed && (held || !opportunity.formulaUnreadable)}
          <EnumBadge render={EVALUATION_FAILED_CUE} testId="detail-evaluation-failed" />
        {/if}
      </div>
    {/if}
  </div>
  <div class="flex flex-wrap items-center gap-3">
    <div>
      <div class={EYEBROW}>Conviction</div>
      <span class="font-mono text-2xl text-buy tabular-nums">
        {Math.round(opportunity.conviction * 100)}
      </span>
    </div>
    <span class="text-(length:--font-size-secondary) text-muted-foreground">
      {opportunity.passingConditions}/{opportunity.totalConditions} conditions
    </span>
    <div>
      <div class={EYEBROW}>Composite</div>
      <span
        class={cn(
          'font-mono text-2xl tabular-nums',
          opportunity.compositeScore !== undefined
            ? compositeColor(opportunity.compositeScore)
            : 'text-muted-foreground',
        )}
        data-testid="opp-composite"
      >
        {opportunity.compositeScore !== undefined
          ? formatComposite(opportunity.compositeScore)
          : '—'}
      </span>
    </div>
    {#if analytics.data}
      <div class="ml-auto text-right">
        <div class={EYEBROW}>Edge (BT)</div>
        <span
          class={cn(
            'font-mono text-xl tabular-nums',
            analytics.data.expectancy >= 0 ? 'text-buy' : 'text-destructive',
          )}
        >
          {analytics.data.expectancy >= 0 ? '+' : ''}{analytics.data.expectancy.toFixed(2)}
        </span>
      </div>
    {/if}
  </div>
  {#if opportunity.thesis}
    <p class="text-(length:--font-size-secondary) text-muted-foreground">{opportunity.thesis}</p>
  {/if}
  {#if meta.length > 0}
    <p class="font-mono text-(length:--font-size-meta) wrap-anywhere text-muted-foreground">
      {meta.join(' · ')}
    </p>
  {/if}
</div>
