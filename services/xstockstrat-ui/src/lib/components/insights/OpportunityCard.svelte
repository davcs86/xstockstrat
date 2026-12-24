<script lang="ts" module>
  import type { Opportunity } from '@xstockstrat/proto/analysis/v1/analysis_pb';
  /** A row's source and provenance tags, each once. */
  function chipsOf(o: Opportunity): string[] {
    return Array.from(new Set([o.source, ...o.provenance].filter(Boolean)));
  }

  /** `HH:MM`, local, of a protobuf-es Timestamp; a dash when unset. */
  function expiresLabel(validUntil: { seconds: bigint } | undefined): string {
    if (!validUntil || !validUntil.seconds) return '—';
    return new Date(Number(validUntil.seconds) * 1000).toTimeString().slice(0, 5);
  }
</script>

<script lang="ts">
  import { Badge, Button, Card, Progress, cn } from '@hom3lab/tenant-kit-ui';
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert';
  import type { OhlcData } from '@/lib/client/useOhlcBars';
  import ConditionChip from '@/lib/components/ConditionChip.svelte';
  import EnumBadge from '@/lib/components/EnumBadge.svelte';
  import OhlcBlock from '@/lib/components/OhlcBlock.svelte';
  import { fmtPct, fmtUsd, pnlClass } from '@/lib/money';
  import { FUNDAMENTALS_GAP, OPPORTUNITY_ACTION, blockingCondition } from '@/lib/opportunityShared';
  import {
    EVALUATION_FAILED_CUE,
    EVALUATION_FAILED_PROVENANCE,
    IN_QUEUE_CUE,
    READINESS_BAR,
    READINESS_CUE,
  } from '@/lib/readinessCue';
  import { readinessState } from '@/lib/readinessRollup';
  import { compositeColor, formatComposite } from '@/lib/scoreDisplay';

  // One symbol's card: a row per opportunity. `data-muted` marks a card whose every row is deny-listed.
  let {
    symbol,
    opps,
    ohlc,
    showSymbolScore = false,
    reviewHref,
    onSnooze,
    onDismiss,
    onTake,
  }: {
    symbol: string;
    opps: Opportunity[];
    ohlc: OhlcData | undefined;
    /** Only under the symbol-score sort. */
    showSymbolScore?: boolean;
    reviewHref: (o: Opportunity) => string;
    onSnooze: (o: Opportunity) => void;
    onDismiss: (o: Opportunity) => void;
    onTake: (o: Opportunity) => void;
  } = $props();

  const allMuted = $derived(opps.every((o) => o.muted));
  // The symbol score is the same on every row of a symbol.
  const symbolScore = $derived(opps[0]?.symbolScore);

  const meter = 'flex min-h-6 min-w-0 items-center gap-2';
  const meterLabel =
    'w-20 max-w-1/2 shrink-0 wrap-anywhere text-(length:--font-size-meta-sm) font-semibold text-muted-foreground';
  const meterValue =
    'w-10 shrink-0 text-right font-mono text-(length:--font-size-meta) tabular-nums';
</script>

<Card.Root
  tier="summary"
  data-testid="opportunity-card"
  data-muted={allMuted || undefined}
  class={cn(allMuted && 'border-dashed')}
>
  <Card.Header class="flex-row flex-wrap items-center justify-between gap-2">
    <div class="flex min-w-0 flex-wrap items-center gap-2">
      <Card.Title level={2}>
        <a
          href="/trader/positions/{symbol}"
          class="inline-flex min-h-11 min-w-11 items-center font-mono hover:underline"
        >
          {symbol}
        </a>
      </Card.Title>
      {#if !allMuted}<EnumBadge render={IN_QUEUE_CUE} testId="opportunity-in-queue" />{/if}
    </div>
    <div class="flex items-center gap-3 text-(length:--font-size-meta) text-muted-foreground">
      {#if showSymbolScore}
        <span
          data-testid="symbol-score-{symbol}"
          class="font-mono text-(length:--font-size-secondary) tabular-nums"
          aria-label="Symbol score for {symbol}"
          title="Symbol score (roll-up)"
        >
          {symbolScore != null ? formatComposite(symbolScore) : '—'}
        </span>
      {/if}
      <span>{opps.length} {opps.length === 1 ? 'signal' : 'signals'}</span>
    </div>
  </Card.Header>
  <Card.Content class="flex flex-col divide-y">
    {#each opps as o (o.opportunityKey)}
      {@const conviction = Math.round(o.conviction * 100)}
      {@const held = o.provenance.includes('position')}
      {@const evalFailed = o.provenance.includes(EVALUATION_FAILED_PROVENANCE)}
      {@const blocking = blockingCondition(o.conditions)}
      <div class="flex flex-col gap-2 py-3 first:pt-0 last:pb-0">
        <div class="flex flex-wrap items-center gap-2">
          {#if o.fundamentalsUnavailable}
            <EnumBadge
              render={FUNDAMENTALS_GAP[o.fundamentalsGap]}
              testId="fundamentals-unavailable-{o.symbol}"
            />
          {:else if o.formulaUnreadable && !held}
            <EnumBadge render={READINESS_CUE.unreadable} />
          {:else if evalFailed && !held}
            <EnumBadge render={EVALUATION_FAILED_CUE} />
          {:else if o.muted}
            <Badge data-testid="muted-badge-{o.symbol}">Muted</Badge>
          {:else}
            <EnumBadge render={OPPORTUNITY_ACTION[o.action]} />
          {/if}
          {#if o.formulaUnreadable && held}<EnumBadge render={READINESS_CUE.unreadable} />{/if}
          {#if evalFailed && held}<EnumBadge render={EVALUATION_FAILED_CUE} />{/if}
          {#if o.strategyId}
            <span class="font-mono text-(length:--font-size-meta) text-muted-foreground">
              {o.strategyId}
            </span>
          {/if}
          {#each chipsOf(o) as chip (chip)}<Badge>{chip}</Badge>{/each}
          <span class="ml-auto font-mono text-(length:--font-size-meta) text-muted-foreground">
            expires {expiresLabel(o.validUntil)}
          </span>
        </div>

        <div class="grid min-w-0 gap-x-6 gap-y-1.5 sm:max-w-md sm:grid-cols-2">
          <div class={meter}>
            <span class={meterLabel}>Conviction</span>
            <Progress value={conviction} aria-label="Conviction" class="min-w-0 flex-1" />
            <span class={meterValue}>{conviction}</span>
          </div>
          <div class={meter}>
            <span class={meterLabel}>Readiness</span>
            {#if o.dataUnavailable}
              <span
                class="flex min-w-0 flex-1 items-center gap-1 text-(length:--font-size-meta) wrap-anywhere text-destructive"
                role="status"
                data-testid="opportunity-unavailable-{o.symbol}"
              >
                <TriangleAlert aria-hidden="true" class="size-3" />
                unavailable
              </span>
            {:else if o.formulaUnreadable}
              <span
                class="flex min-w-0 flex-1 flex-wrap items-center"
                role="status"
                data-testid="opportunity-formula-unreadable-{o.symbol}"
                aria-label="Formula not readable for {o.symbol}"
              >
                <EnumBadge render={READINESS_CUE.unreadable} />
              </span>
            {:else if evalFailed}
              <span
                class="flex min-w-0 flex-1 flex-wrap items-center"
                role="status"
                data-testid="opportunity-evaluation-failed-{o.symbol}"
                aria-label="Evaluation failed for {o.symbol}"
              >
                <EnumBadge render={EVALUATION_FAILED_CUE} />
              </span>
            {:else if o.fundamentalsUnavailable}
              <span class="min-w-0 flex-1 text-(length:--font-size-meta) text-muted-foreground">
                —
              </span>
            {:else if o.totalConditions > 0}
              <Progress
                value={Math.round((o.passingConditions / o.totalConditions) * 100)}
                aria-label="Readiness"
                class={cn('min-w-0 flex-1', READINESS_BAR[readinessState(o)])}
              />
              <span class={cn(meterValue, 'text-muted-foreground')}>
                {o.passingConditions}/{o.totalConditions}
              </span>
            {:else}
              <span class="min-w-0 flex-1 text-(length:--font-size-meta) text-muted-foreground">
                no conditions
              </span>
            {/if}
          </div>
          <div class={meter}>
            <span class={meterLabel}>Composite</span>
            <!-- A ranking ordinal: a dash when absent, never 0.000. -->
            <span
              class={cn(
                'min-w-0 flex-1 text-right font-mono text-(length:--font-size-meta) tabular-nums',
                o.compositeScore !== undefined
                  ? compositeColor(o.compositeScore)
                  : 'text-muted-foreground',
              )}
              data-testid="opp-composite-{o.symbol}"
            >
              {o.compositeScore !== undefined ? formatComposite(o.compositeScore) : '—'}
            </span>
          </div>
        </div>

        <!-- Live-market figures: each is left out when its field is unset, never made up. -->
        {#if o.livePrice !== undefined || ohlc !== undefined || blocking}
          <div class="flex flex-wrap items-center gap-x-4 gap-y-1.5">
            {#if o.livePrice !== undefined}
              <div class="flex items-baseline gap-2">
                <span
                  class="font-mono text-(length:--font-size-secondary) tabular-nums"
                  data-testid="opp-live-price-{o.symbol}"
                >
                  {fmtUsd(o.livePrice)}
                </span>
                {#if o.changePct !== undefined}
                  <span
                    class={cn(
                      'font-mono text-(length:--font-size-meta) tabular-nums',
                      pnlClass(o.changePct),
                    )}
                    data-testid="opp-change-{o.symbol}"
                  >
                    {fmtPct(o.changePct)}
                  </span>
                {/if}
              </div>
            {/if}
            <OhlcBlock data={ohlc} testId="opp-ohlc-{o.symbol}" />
            {#if blocking}<ConditionChip c={blocking} testId="opp-condition-{o.symbol}" />{/if}
          </div>
        {/if}

        {#if o.thesis}
          <p class="text-(length:--font-size-secondary) text-muted-foreground">{o.thesis}</p>
        {/if}

        {#if o.muted}
          <div>
            <Button variant="outline" href={reviewHref(o)} data-testid="manage-deny-{o.symbol}">
              Manage deny list
            </Button>
          </div>
        {:else if !o.fundamentalsUnavailable && !((o.formulaUnreadable || evalFailed) && !held)}
          <div class="flex flex-wrap gap-2 *:max-w-full *:whitespace-normal">
            <Button variant="outline" href={reviewHref(o)} onclick={() => onTake(o)}>
              Review &amp; add
            </Button>
            <Button variant="outline" onclick={() => onSnooze(o)} data-testid="snooze-{o.symbol}">
              Snooze
            </Button>
            <Button variant="outline" onclick={() => onDismiss(o)} data-testid="dismiss-{o.symbol}">
              Dismiss
            </Button>
          </div>
        {/if}
      </div>
    {/each}
  </Card.Content>
</Card.Root>
