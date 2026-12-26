<script lang="ts">
  import type { JsonObject } from '@bufbuild/protobuf';
  import { Button, Sheet } from '@hom3lab/tenant-kit-ui';
  import { MarkSource, type Position } from '@xstockstrat/proto/portfolio/v1/portfolio_pb';
  import { useAccountState } from '@/lib/client/accountState.svelte';
  import { usePositionLineage } from '@/lib/client/usePositionLineage';
  import DataTable, { type Column } from '@/lib/components/DataTable.svelte';
  import EnumBadge from '@/lib/components/EnumBadge.svelte';
  import MarkBadge from '@/lib/components/MarkBadge.svelte';
  import StatTile from '@/lib/components/StatTile.svelte';
  import { fmtPct, fmtSignedUsd, fmtUsd, pnlClass } from '@/lib/money';
  import { POSITION_RISK_FLAG } from '@/lib/opportunityShared';
  import { PNL_UNAVAILABLE_LABEL } from '@/lib/portfolioTotals';
  import { fmtR, openR, sideLabel } from '@/lib/positionRisk';
  import AccountNotice from './AccountNotice.svelte';

  // One position's risk, the broker's figures and its fills, read-only, over the exposure list. The broker
  // owns the P&L: nothing here writes.
  let {
    position,
    weight,
    onClose,
  }: {
    position: Position | null;
    /** Its share of the loaded page's gross market value, 0 to 1. */
    weight: number;
    onClose: () => void;
  } = $props();

  const accounts = useAccountState();
  const lineage = usePositionLineage(() => ({
    symbol: position?.symbol ?? null,
    accountId: position?.accountId ?? accounts.selectedAccountId,
    mode: accounts.selectedMode,
  }));
  type Fill = NonNullable<typeof lineage.data>['events'][number];
  const fills = $derived(lineage.data?.events ?? []);
  const payload = (fill: Fill) => (fill.payload ?? {}) as JsonObject;
  const fillColumns: Column<Fill>[] = [
    { key: 'order', header: 'Order', value: (f) => String(payload(f).order_id ?? '—') },
    { key: 'qty', header: 'Qty', numeric: true, value: (f) => String(payload(f).qty ?? '—') },
    {
      key: 'fillPrice',
      header: 'Fill price',
      numeric: true,
      value: (f) => fmtUsd(Number(payload(f).fill_price ?? 0)),
    },
  ];

  const DASH = '—';
  const LABEL = 'text-(length:--font-size-meta-sm) font-semibold text-muted-foreground';
</script>

<Sheet.Root open={position !== null} onOpenChange={(open) => !open && onClose()}>
  <Sheet.Content>
    {#if position}
      {@const unpriced = position.markSource === MarkSource.NONE}
      {@const r = openR(position)}
      <Sheet.Header>
        <Sheet.Title class="font-mono">{position.symbol}</Sheet.Title>
        <Sheet.Description class="flex flex-wrap items-center gap-2">
          {sideLabel(position.qty)}{position.factor ? ` · ${position.factor}` : ''}
          {#if position.flag}<EnumBadge render={POSITION_RISK_FLAG[position.flag]} />{/if}
        </Sheet.Description>
      </Sheet.Header>
      <Button variant="outline" href="/trader/positions/{encodeURIComponent(position.symbol)}">
        Open full view →
      </Button>
      <div class="grid grid-cols-2 rounded-lg border">
        <StatTile
          size="md"
          label="Open R"
          value={fmtR(r)}
          tone={r === null ? undefined : r >= 0 ? 'gain' : 'loss'}
          sub="P&L in units of risk"
        />
        <StatTile
          size="md"
          label="Risk at stop"
          value={position.riskAtStop ? `-${fmtUsd(position.riskAtStop)}` : DASH}
          tone={position.riskAtStop ? 'loss' : undefined}
          sub="if the stop filled"
        />
        <StatTile
          size="md"
          label="Stop distance"
          value={position.stopPrice ? fmtPct(position.stopDistancePct) : DASH}
          tone={position.stopPrice ? 'paper' : undefined}
          sub={position.stopPrice ? `stop ${fmtUsd(position.stopPrice)}` : 'no stop set'}
        />
        <StatTile
          size="md"
          label="Weight"
          value="{(weight * 100).toFixed(1)}%"
          sub="of loaded gross MV"
        />
      </div>

      <section class="flex flex-col gap-2">
        <h3 class={LABEL}>Position risk</h3>
        <dl class="grid grid-cols-2 gap-x-4 gap-y-2 text-(length:--font-size-secondary)">
          <dt class="text-muted-foreground">Factor</dt>
          <dd class="text-right">{position.factor || 'Unclassified'}</dd>
          <dt class="text-muted-foreground">Exit rule</dt>
          <dd class="text-right font-mono wrap-anywhere">{position.exitRule || DASH}</dd>
          <dt class="text-muted-foreground">Flag</dt>
          <dd class="text-right">
            {position.flag ? POSITION_RISK_FLAG[position.flag].label : DASH}
          </dd>
        </dl>
      </section>

      <section class="flex flex-col gap-2">
        <h3 class={LABEL}>Reported by broker</h3>
        <dl
          class="grid grid-cols-2 gap-x-4 gap-y-2 text-(length:--font-size-secondary) tabular-nums"
        >
          <dt class="text-muted-foreground">Qty</dt>
          <dd class="text-right">{position.qty}</dd>
          <dt class="text-muted-foreground">Avg entry</dt>
          <dd class="text-right">{fmtUsd(position.avgEntryPrice)}</dd>
          <dt class="text-muted-foreground">Current price</dt>
          <dd class="flex flex-wrap items-center justify-end gap-1.5">
            {unpriced ? DASH : fmtUsd(position.currentPrice)}
            <MarkBadge {position} />
          </dd>
          <dt class="text-muted-foreground">Market value</dt>
          <dd class="text-right">{unpriced ? DASH : fmtUsd(position.marketValue)}</dd>
          <dt class="text-muted-foreground">Today's P/L</dt>
          <dd class="text-right {pnlClass(position.dayPnl)}">
            {unpriced
              ? DASH
              : position.offlineStateUnavailable
                ? PNL_UNAVAILABLE_LABEL
                : `${fmtSignedUsd(position.dayPnl)} (${fmtPct(position.dayPnlPct)})`}
          </dd>
          <dt class="text-muted-foreground">Total P/L</dt>
          <dd class="text-right {pnlClass(position.unrealizedPnl)}">
            {unpriced
              ? DASH
              : `${fmtSignedUsd(position.unrealizedPnl)} (${fmtPct(position.unrealizedPnlPct)})`}
          </dd>
          <dt class="text-muted-foreground">Cost basis</dt>
          <dd class="text-right">{fmtUsd(position.costBasis)}</dd>
          <dt class="text-muted-foreground">Account</dt>
          <dd class="text-right font-mono wrap-anywhere">{position.accountId || DASH}</dd>
        </dl>
      </section>

      <section class="flex flex-col gap-2">
        <h3 class="font-semibold">Fill lineage</h3>
        {#if !accounts.selectedMode}
          <AccountNotice what="fills" />
        {:else if lineage.isLoading}
          <p class="text-muted-foreground">Loading fills…</p>
        {:else if fills.length === 0}
          <p class="text-muted-foreground">No order.filled events for this position.</p>
        {/if}
        {#if lineage.data?.truncated}
          <p class="text-muted-foreground">Showing fills for the latest 50 orders only.</p>
        {/if}
        {#if fills.length > 0}
          <DataTable
            label="Fill lineage"
            columns={fillColumns}
            rows={fills}
            key={(f) => `${f.streamKey}:${f.sequence}:${f.eventId}`}
          />
        {/if}
      </section>
    {/if}
  </Sheet.Content>
</Sheet.Root>
