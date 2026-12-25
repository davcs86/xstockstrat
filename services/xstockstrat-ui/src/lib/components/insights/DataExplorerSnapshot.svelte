<script lang="ts">
  import { Alert, Badge, Button, Card } from '@hom3lab/tenant-kit-ui';
  import {
    FUNDAMENTAL_METRICS,
    downloadCsv,
    metricValue,
    snapshotToCsv,
    useSnapshotFundamentals,
  } from '@/lib/client/useDataExplorer';
  import { timestampToMillis } from '@/lib/protoTime';
  import { fmtMetric, fmtRefreshed, needsUsdMark } from './dataExplorerFormat';

  // A symbol's latest fundamentals, with their reporting currency and source.
  let { symbol }: { symbol: string } = $props();

  const query = useSnapshotFundamentals(() => symbol);
  const fundamentals = $derived(query.data?.fundamentals);
  const muted = 'text-(length:--font-size-secondary) text-muted-foreground';
</script>

<Card.Root>
  <Card.Header class="flex flex-row flex-wrap items-center justify-between gap-2">
    <Card.Title level={2}>Snapshot</Card.Title>
    <span
      class="text-(length:--font-size-meta) text-muted-foreground"
      data-testid="de-fund-refreshed"
    >
      Last refreshed: {fmtRefreshed(timestampToMillis(fundamentals?.asOf))}
    </span>
    {#if fundamentals?.stale}
      <Badge class="tone-warning" data-testid="de-fund-stale">Stale</Badge>
    {/if}
    <Button
      variant="outline"
      data-testid="de-fund-csv"
      disabled={!fundamentals}
      onclick={() =>
        fundamentals &&
        downloadCsv(`${symbol}_fundamentals_snapshot.csv`, snapshotToCsv(fundamentals))}
    >
      Download CSV
    </Button>
  </Card.Header>
  <Card.Content class="flex flex-col gap-3">
    {#if query.isLoading}
      <p class={muted}>Loading fundamentals…</p>
    {:else if query.error}
      <Alert.Root variant="destructive">
        <Alert.Description>Fundamentals unavailable</Alert.Description>
      </Alert.Root>
    {:else if !fundamentals}
      <p class={muted}>No fundamentals found for this symbol</p>
    {:else}
      <p
        class="flex flex-wrap gap-x-6 gap-y-1 text-(length:--font-size-meta) text-muted-foreground"
        data-testid="de-fund-provenance"
      >
        <span>
          Reporting currency:
          <span class="font-semibold text-foreground" data-testid="de-fund-currency">
            {fundamentals.currency || '—'}
          </span>
        </span>
        <span>
          Source:
          <span class="font-semibold text-foreground" data-testid="de-fund-source">
            {fundamentals.source || '—'}
          </span>
        </span>
      </p>
      <dl
        class="grid grid-cols-[repeat(auto-fill,minmax(min(100%,11rem),1fr))] gap-x-6 gap-y-2"
        data-testid="de-fund-snapshot"
      >
        {#each FUNDAMENTAL_METRICS as metric (metric.key)}
          <div class="flex items-center justify-between gap-2 border-b py-1">
            <dt class="text-(length:--font-size-meta) text-muted-foreground">{metric.label}</dt>
            <dd class="text-(length:--font-size-secondary) font-semibold" data-metric={metric.name}>
              {fmtMetric(metricValue(fundamentals, metric))}
              {#if needsUsdMark(metric.name, fundamentals.currency)}
                <span class="text-(length:--font-size-meta) font-normal text-muted-foreground">
                  USD
                </span>
              {/if}
            </dd>
          </div>
        {/each}
      </dl>
    {/if}
  </Card.Content>
</Card.Root>
