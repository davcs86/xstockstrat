<script lang="ts">
  import { Badge, Card, cn } from '@hom3lab/tenant-kit-ui';
  import type { Position } from '@xstockstrat/proto/portfolio/v1/portfolio_pb';
  import MarkBadge from '@/lib/components/MarkBadge.svelte';
  import StatTile from '@/lib/components/StatTile.svelte';
  import { fmtPct, fmtSignedUsd, fmtUsd, pnlClass } from '@/lib/money';
  import { PNL_UNAVAILABLE_LABEL } from '@/lib/portfolioTotals';
  import { fmtR, openR, sideLabel } from '@/lib/positionRisk';

  // A held position's figures. `owningStrategy` is derived from the symbol's orders: shown, never acted on.
  let {
    position,
    equity,
    owningStrategy,
  }: { position: Position; equity: number; owningStrategy: string } = $props();

  const r = $derived(openR(position));
  const weightPct = $derived(
    equity > 0 ? Math.abs(Number(position.marketValue ?? 0)) / equity : null,
  );
  const gainOrLoss = (n: number | undefined) => (Number(n ?? 0) >= 0 ? 'gain' : 'loss');
  const EYEBROW = 'text-(length:--font-size-meta-sm) font-semibold text-muted-foreground';
</script>

<div class="flex flex-col gap-4">
  <Card.Title level={3}>Position</Card.Title>
  <div class="flex flex-wrap items-start justify-between gap-4 border-b pb-4">
    <div class="flex min-w-0 flex-col gap-1.5">
      <div class="flex flex-wrap items-center gap-2">
        <span class="font-mono text-2xl font-semibold">{position.symbol}</span>
        <Badge class="font-mono">{sideLabel(position.qty).toUpperCase()} {position.qty}</Badge>
        <span class="font-mono tabular-nums">{fmtUsd(position.currentPrice)}</span>
        <MarkBadge {position} />
        {#if position.offlineStateUnavailable}
          <span class="font-mono text-(length:--font-size-secondary) text-muted-foreground">
            {PNL_UNAVAILABLE_LABEL}
          </span>
        {:else}
          <span
            class={cn(
              'font-mono text-(length:--font-size-secondary) tabular-nums',
              pnlClass(position.dayPnl),
            )}
          >
            {fmtSignedUsd(position.dayPnl)} ({fmtPct(position.dayPnlPct)})
          </span>
        {/if}
        {#if weightPct !== null}
          <Badge class="font-mono">{(weightPct * 100).toFixed(1)}% of equity</Badge>
        {/if}
      </div>
      <p class="text-(length:--font-size-meta) wrap-anywhere text-muted-foreground">
        {position.accountId ? `${position.accountId} · ` : ''}{position.exitRule
          ? `exit rule ${position.exitRule}`
          : 'no exit rule set'}{owningStrategy ? ` · owned by ${owningStrategy}` : ''}
      </p>
    </div>
    <div class="flex flex-wrap items-start gap-x-6 gap-y-2">
      <div class="text-right">
        <div class={EYEBROW}>Unrealized</div>
        <div class={cn('font-mono text-2xl tabular-nums', pnlClass(position.unrealizedPnl))}>
          {fmtSignedUsd(position.unrealizedPnl)}
        </div>
        <div
          class={cn(
            'font-mono text-(length:--font-size-meta) tabular-nums',
            pnlClass(position.unrealizedPnl),
          )}
        >
          {fmtPct(position.unrealizedPnlPct)}
        </div>
      </div>
      <div class="text-right">
        <div class={EYEBROW}>Open R</div>
        <div class={cn('font-mono text-2xl tabular-nums', r !== null && pnlClass(r))}>
          {fmtR(r)}
        </div>
      </div>
    </div>
  </div>
  <div class="grid grid-cols-2 overflow-hidden rounded-(--radius-input) border sm:grid-cols-3">
    <StatTile size="md" label="Avg cost" value={fmtUsd(position.avgEntryPrice)} />
    <StatTile size="md" label="Last" value={fmtUsd(position.currentPrice)} />
    <StatTile size="md" label="Cost basis" value={fmtUsd(position.costBasis)} />
    <StatTile size="md" label="Market value" value={fmtUsd(position.marketValue)} />
    <StatTile
      size="md"
      label="Unrealized"
      value={fmtSignedUsd(position.unrealizedPnl)}
      tone={gainOrLoss(position.unrealizedPnl)}
    />
    <StatTile
      size="md"
      label="Day P&L"
      value={position.offlineStateUnavailable
        ? PNL_UNAVAILABLE_LABEL
        : fmtSignedUsd(position.dayPnl)}
      tone={position.offlineStateUnavailable ? undefined : gainOrLoss(position.dayPnl)}
    />
  </div>
</div>
