<script lang="ts">
  import type { Snippet } from 'svelte';
  import { Card, Progress } from '@hom3lab/tenant-kit-ui';
  import type { Position } from '@xstockstrat/proto/portfolio/v1/portfolio_pb';
  import EnumBadge from '@/lib/components/EnumBadge.svelte';
  import StatTile from '@/lib/components/StatTile.svelte';
  import { fmtPct, fmtSignedUsd, fmtUsd } from '@/lib/money';
  import { POSITION_RISK_FLAG } from '@/lib/opportunityShared';
  import { PNL_UNAVAILABLE_LABEL } from '@/lib/portfolioTotals';

  let { position }: { position: Position } = $props();

  const hasStop = $derived(Number(position.stopPrice ?? 0) > 0);
  // The meter fills toward the stop: at the stop it is full, further away it empties.
  const stopMeterPct = $derived(
    hasStop
      ? Math.max(4, Math.min(100, 100 - Number(position.stopDistancePct ?? 0) * 100 * 10))
      : 0,
  );
</script>

{#snippet row(label: string, value: Snippet | string, mono = false)}
  <div class="flex items-center justify-between gap-3">
    <dt class="text-muted-foreground">{label}</dt>
    <dd class={['text-right wrap-anywhere', mono && 'font-mono text-(length:--font-size-meta)']}>
      {#if typeof value === 'string'}{value}{:else}{@render value()}{/if}
    </dd>
  </div>
{/snippet}

{#snippet flag()}
  {#if position.flag}<EnumBadge render={POSITION_RISK_FLAG[position.flag]} />{:else}—{/if}
{/snippet}

<div class="flex flex-col gap-4">
  <Card.Title level={3}>Risk &amp; exit</Card.Title>
  <div class="flex flex-col gap-1.5">
    <div class="flex justify-between text-(length:--font-size-meta) text-muted-foreground">
      <span>{hasStop ? `stop ${fmtUsd(position.stopPrice)}` : 'no stop set'}</span>
      <span>{hasStop ? `${fmtPct(position.stopDistancePct)} away` : '—'}</span>
    </div>
    <Progress
      aria-label="Distance to stop"
      class="[--progress-indicator:var(--destructive)]"
      value={stopMeterPct}
    />
  </div>
  <div class="grid grid-cols-2 overflow-hidden rounded-(--radius-input) border sm:grid-cols-3">
    <StatTile
      size="md"
      label="Risk at stop"
      value={position.riskAtStop ? `-${fmtUsd(position.riskAtStop)}` : '—'}
      tone={position.riskAtStop ? 'loss' : undefined}
    />
    <StatTile
      size="md"
      label="Stop distance"
      value={hasStop ? fmtPct(position.stopDistancePct) : '—'}
    />
    <StatTile
      size="md"
      label="Day P&L"
      value={position.offlineStateUnavailable
        ? PNL_UNAVAILABLE_LABEL
        : fmtSignedUsd(position.dayPnl)}
      tone={position.offlineStateUnavailable
        ? undefined
        : Number(position.dayPnl ?? 0) >= 0
          ? 'gain'
          : 'loss'}
    />
  </div>
  <dl class="flex flex-col gap-1.5 text-(length:--font-size-secondary)">
    {@render row('Exit rule', position.exitRule || '—', true)}
    {@render row('Stop order', position.stopOrderId || '—', true)}
    {@render row('Take-profit order', position.takeProfitOrderId || '—', true)}
    {@render row('Factor bucket', position.factor || 'Unclassified')}
    {@render row('Flag', flag)}
  </dl>
</div>
