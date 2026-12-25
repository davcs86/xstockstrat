<script lang="ts">
  import { Alert, Button, Card } from '@hom3lab/tenant-kit-ui';
  import { useQueryClient } from '@tanstack/svelte-query';
  import { BackfillStatus } from '@xstockstrat/proto/ingest/v1/ingest_pb';
  import { TIMEFRAME_ENUM } from '@/lib/chart';
  import { useBackfillJobs, useTriggerBackfill } from '@/lib/client/useBackfills';
  import { useIsAdmin } from '@/lib/client/useLiveStrategies';

  // The span of the symbol's ingested bars, from its completed jobs. Starting a backfill is an admin's: the
  // button is a cue only, the BFF and ingest decide.
  let { symbol }: { symbol: string } = $props();

  const queryClient = useQueryClient();
  const jobsQuery = useBackfillJobs(() => ({ symbol }));
  const admin = useIsAdmin();
  const trigger = useTriggerBackfill();

  const jobs = $derived(jobsQuery.data?.jobs ?? []);
  const completed = $derived(
    jobs.filter((j) => j.status === BackfillStatus.COMPLETED && j.range?.start && j.range?.end),
  );
  // A job under way: a second one is not offered.
  const inFlight = $derived(
    jobs.some((j) => j.status === BackfillStatus.QUEUED || j.status === BackfillStatus.RUNNING),
  );
  const day = (seconds: number) => new Date(seconds * 1000).toISOString().slice(0, 10);
  const coverStart = $derived(Math.min(...completed.map((j) => Number(j.range!.start!.seconds))));
  const coverEnd = $derived(Math.max(...completed.map((j) => Number(j.range!.end!.seconds))));

  // No range means the whole daily history, the only interval that is served.
  function start() {
    trigger.mutate(
      {
        symbols: [symbol],
        timeframeEnum: TIMEFRAME_ENUM['1Day'],
        range: undefined,
        overwrite: false,
      },
      {
        onSuccess: () => queryClient.invalidateQueries({ queryKey: ['insights-backfill-jobs'] }),
      },
    );
  }

  const MUTED = 'text-(length:--font-size-secondary) text-muted-foreground';
</script>

<div class="flex flex-col gap-2">
  <div class="flex flex-wrap items-center justify-between gap-2">
    <Card.Title level={3}>Backfill coverage</Card.Title>
    {#if admin.data}
      <Button
        variant="outline"
        class="max-w-full text-center whitespace-normal"
        data-testid="trigger-backfill"
        disabled={trigger.isPending || inFlight}
        onclick={start}
      >
        {trigger.isPending ? 'Starting…' : inFlight ? 'Backfill running…' : 'Start backfill'}
      </Button>
    {/if}
  </div>
  {#if jobsQuery.isPending}
    <p class={MUTED}>Loading ingested coverage…</p>
  {:else if jobs.length === 0}
    <p class={MUTED} data-testid="no-backfill">No ingested coverage for {symbol} yet.</p>
  {:else if completed.length > 0}
    <p class="text-(length:--font-size-secondary)" data-testid="backfill-coverage">
      Ingested <span class="font-mono tabular-nums">{day(coverStart)} → {day(coverEnd)}</span>
      across {completed.length} completed job{completed.length > 1 ? 's' : ''}.
    </p>
  {:else}
    <p class={MUTED} data-testid="backfill-pending">
      {jobs.length} backfill job{jobs.length > 1 ? 's' : ''} for {symbol} — none completed with a recorded
      range yet.
    </p>
  {/if}
  {#if admin.data && completed.length === 0 && !inFlight}
    <p class="text-(length:--font-size-meta) text-muted-foreground">
      Ingests full daily history for {symbol}.
    </p>
  {/if}
  {#if trigger.error}
    <Alert.Root variant="destructive" data-testid="trigger-backfill-error">
      <Alert.Description>{trigger.error.message}</Alert.Description>
    </Alert.Root>
  {/if}
</div>
