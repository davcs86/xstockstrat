<script lang="ts">
  import {
    Alert,
    AlertDialog,
    Badge,
    Button,
    Card,
    Field,
    Input,
    NativeSelect,
    Page,
    PageHeader,
    RowList,
    Tabs,
  } from '@hom3lab/tenant-kit-ui';
  import Plus from '@lucide/svelte/icons/plus';
  import { Timeframe } from '@xstockstrat/proto/common/v1/common_pb';
  import { BackfillStatus, type BackfillJob } from '@xstockstrat/proto/ingest/v1/ingest_pb';
  import { APP_NAME } from '@/lib/app';
  import {
    backfillStatusBadge,
    buildRange,
    compactCount,
    isCancelable,
    rangeLabel,
  } from '@/lib/backfillJobs';
  import {
    useBackfillJobs,
    useCancelBackfill,
    useDeleteBackfilledData,
  } from '@/lib/client/useBackfills';
  import { useIsAdmin } from '@/lib/client/useLiveStrategies';
  import FilterToolbar from '@/lib/components/FilterToolbar.svelte';
  import StatTile from '@/lib/components/StatTile.svelte';

  // A new backfill is daily only, but a delete may be scoped to 15-minute or hourly bars stored before.
  const TIMEFRAMES = [
    { label: 'All timeframes', value: Timeframe.TIMEFRAME_UNSPECIFIED },
    { label: '1 day', value: Timeframe.TIMEFRAME_1DAY },
    { label: '1 hour', value: Timeframe.TIMEFRAME_1HOUR },
    { label: '15 min', value: Timeframe.TIMEFRAME_15MIN },
  ];
  const STATUS_FILTERS = [
    { label: 'All statuses', value: BackfillStatus.UNSPECIFIED },
    { label: 'Queued', value: BackfillStatus.QUEUED },
    { label: 'Running', value: BackfillStatus.RUNNING },
    { label: 'Completed', value: BackfillStatus.COMPLETED },
    { label: 'Partial', value: BackfillStatus.PARTIAL },
    { label: 'Failed', value: BackfillStatus.FAILED },
    { label: 'Canceled', value: BackfillStatus.CANCELED },
  ].map((s) => ({ label: s.label, value: String(s.value) }));

  const admin = useIsAdmin();
  let tab = $state('history');
  let statusFilter = $state(String(BackfillStatus.UNSPECIFIED));
  let symbolFilter = $state('');

  const jobsQuery = useBackfillJobs(() => ({
    statusFilter: Number(statusFilter) as BackfillStatus,
    symbol: symbolFilter.trim(),
  }));
  const jobs = $derived(jobsQuery.data?.jobs ?? []);
  const count = (status: BackfillStatus) => jobs.filter((j) => j.status === status).length;
  const attention = $derived(count(BackfillStatus.PARTIAL) + count(BackfillStatus.FAILED));

  const cancel = useCancelBackfill();
  let canceling = $state.raw<BackfillJob | null>(null);
  function confirmCancel() {
    const job = canceling;
    canceling = null;
    if (job) cancel.mutate({ jobId: job.jobId });
  }

  let delSymbol = $state('');
  let delTimeframe = $state(String(Timeframe.TIMEFRAME_UNSPECIFIED));
  let delStart = $state('');
  let delEnd = $state('');
  let delConfirm = $state('');
  let delWholeConfirm = $state('');
  const remove = useDeleteBackfilledData();
  const delRange = $derived(buildRange(delStart, delEnd));
  const wanted = $derived(delSymbol.trim().toUpperCase());
  // The symbol is typed twice; without a range every bar of it goes, which asks for a second phrase.
  const deleteEnabled = $derived(
    wanted.length > 0 &&
      delConfirm.trim().toUpperCase() === wanted &&
      (delRange !== undefined || delWholeConfirm.trim().toUpperCase() === 'DELETE ALL'),
  );

  function deleteData(event: SubmitEvent) {
    event.preventDefault();
    if (!deleteEnabled) return;
    remove.mutate(
      { symbol: wanted, range: delRange, timeframe: Number(delTimeframe) as Timeframe },
      {
        onSuccess: () => {
          delConfirm = '';
          delWholeConfirm = '';
        },
      },
    );
  }
  const WHOLE_PHRASE_PLACEHOLDER = 'Whole-symbol delete — type "DELETE ALL"';
  const muted = 'text-(length:--font-size-secondary) text-muted-foreground';
</script>

<svelte:head><title>Backfills · {APP_NAME}</title></svelte:head>

<Page.Root width="fluid">
  <PageHeader
    title="Backfills"
    description="Create, monitor, cancel and delete historical OHLCV backfills that feed the engine."
  >
    {#snippet actions()}
      {#if admin.data}
        <div class="flex flex-wrap items-center gap-2">
          <Badge class="tone-info">Admin only</Badge>
          <Button href="/insights/backfills/new" data-drawer="New backfill">
            <Plus aria-hidden="true" />
            New backfill
          </Button>
        </div>
      {/if}
    {/snippet}
  </PageHeader>

  {#if jobs.length > 0}
    {@const queued = count(BackfillStatus.QUEUED)}
    <Card.Root>
      <Card.Content class="grid grid-cols-2 sm:grid-cols-5">
        <StatTile
          label="Jobs running"
          value={count(BackfillStatus.RUNNING)}
          tone="accent"
          sub={queued > 0 ? `${queued} queued behind` : undefined}
        />
        <StatTile
          label="Completed"
          value={count(BackfillStatus.COMPLETED)}
          tone="gain"
          sub="of {jobs.length} shown"
        />
        <StatTile
          label="Symbols covered"
          value={new Set(jobs.flatMap((j) => j.symbols)).size}
          sub="across feeds"
        />
        <StatTile
          label="Bars stored"
          value={compactCount(jobs.reduce((sum, j) => sum + Number(j.barsProcessed), 0))}
          sub="processed"
        />
        <StatTile
          label="Needs attention"
          value={attention}
          tone={attention > 0 ? 'loss' : undefined}
          sub="{count(BackfillStatus.PARTIAL)} partial · {count(BackfillStatus.FAILED)} failed"
        />
      </Card.Content>
    </Card.Root>
  {/if}

  <!-- Someone who is no admin sees the history alone: no tabs, no delete. -->
  <Tabs.Root bind:value={tab}>
    {#if admin.data}
      <Tabs.List aria-label="Backfills">
        <Tabs.Trigger value="history">History</Tabs.Trigger>
        <Tabs.Trigger value="delete">Delete</Tabs.Trigger>
      </Tabs.List>
    {/if}
    <Tabs.Content value="history" class="flex flex-col gap-4">
      <FilterToolbar
        search={{
          value: symbolFilter,
          onChange: (value) => (symbolFilter = value),
          label: 'Filter by symbol',
        }}
        filters={[
          {
            value: statusFilter,
            onValueChange: (value) => (statusFilter = value),
            options: STATUS_FILTERS,
            ariaLabel: 'Filter by status',
          },
        ]}
      />
      {#if jobsQuery.isLoading}
        <p class={muted}>Loading jobs…</p>
      {:else if jobsQuery.error}
        <Alert.Root variant="destructive">
          <Alert.Description>Failed to load backfill jobs</Alert.Description>
        </Alert.Root>
      {:else if jobs.length === 0}
        <p class={muted}>No backfill jobs match the filter.</p>
      {:else}
        <RowList.Root aria-label="Backfill jobs">
          {#each jobs as job (job.jobId)}
            {@const badge = backfillStatusBadge(job.status)}
            <RowList.Row title={job.symbols.join(', ')} data-testid="backfill-job-{job.jobId}">
              {#snippet detail()}
                <Badge class={badge.tone}>{badge.label}</Badge>
                <span class="tabular-nums">
                  bars {job.barsProcessed.toString()} / {job.barsTotal.toString()}
                </span>
                <span class="tabular-nums">chunks {job.chunksCompleted} / {job.chunksTotal}</span>
                {#if job.failedSymbols.length > 0}
                  <span class="font-semibold text-destructive">
                    failed: {job.failedSymbols.join(', ')}
                  </span>
                {/if}
                <span class="tabular-nums">range {rangeLabel(job.range)}</span>
                {#if job.error}
                  <span class="font-semibold text-destructive">{job.error}</span>
                {/if}
                <span class="font-mono">{job.jobId}</span>
              {/snippet}
              {#if admin.data && isCancelable(job.status)}
                <Button
                  variant="outline"
                  disabled={cancel.isPending}
                  onclick={() => (canceling = job)}
                >
                  Cancel<span class="sr-only"> backfill {job.jobId}</span>
                </Button>
              {/if}
            </RowList.Row>
          {/each}
        </RowList.Root>
      {/if}
    </Tabs.Content>

    {#if admin.data}
      <Tabs.Content value="delete">
        <Card.Root>
          <Card.Header>
            <Card.Title level={2}>Delete backfilled data</Card.Title>
            <Card.Description>
              Permanently removes stored bars for a symbol. Scope it with a date range and/or
              timeframe — an empty range deletes <strong>all</strong> bars for the symbol.
            </Card.Description>
          </Card.Header>
          <Card.Content>
            <form
              method="POST"
              novalidate
              class="grid grid-cols-1 items-end gap-3 sm:grid-cols-4"
              onsubmit={deleteData}
            >
              <Field label="Symbol">
                {#snippet children(control)}
                  <Input
                    {...control}
                    autocomplete="off"
                    placeholder="Symbol"
                    bind:value={delSymbol}
                  />
                {/snippet}
              </Field>
              <Field label="Timeframe">
                {#snippet children(control)}
                  <NativeSelect {...control} bind:value={delTimeframe}>
                    {#each TIMEFRAMES as timeframe (timeframe.value)}
                      <option value={String(timeframe.value)}>{timeframe.label}</option>
                    {/each}
                  </NativeSelect>
                {/snippet}
              </Field>
              <Field label="From">
                {#snippet children(control)}
                  <Input {...control} type="date" bind:value={delStart} />
                {/snippet}
              </Field>
              <Field label="To">
                {#snippet children(control)}
                  <Input {...control} type="date" bind:value={delEnd} />
                {/snippet}
              </Field>
              <Field label="Confirm the symbol" class="sm:col-span-2">
                {#snippet children(control)}
                  <Input
                    {...control}
                    autocomplete="off"
                    placeholder={`Type "${wanted || 'SYMBOL'}" to confirm`}
                    bind:value={delConfirm}
                  />
                {/snippet}
              </Field>
              {#if delRange === undefined}
                <Field label="Confirm the whole-symbol delete" class="sm:col-span-2">
                  {#snippet children(control)}
                    <Input
                      {...control}
                      autocomplete="off"
                      placeholder={WHOLE_PHRASE_PLACEHOLDER}
                      bind:value={delWholeConfirm}
                    />
                  {/snippet}
                </Field>
              {/if}
              <Button
                type="submit"
                variant="destructive"
                disabled={!deleteEnabled || remove.isPending}
                aria-busy={remove.isPending}
              >
                Delete data
              </Button>
            </form>
            {#if remove.error}
              <Alert.Root variant="destructive" class="mt-3">
                <Alert.Description>{remove.error.message}</Alert.Description>
              </Alert.Root>
            {/if}
            {#if remove.data}
              <p class="mt-3 text-(length:--font-size-secondary) font-semibold text-buy">
                Deleted {remove.data.rowsDeleted.toString()} rows.
              </p>
            {/if}
          </Card.Content>
        </Card.Root>
      </Tabs.Content>
    {/if}
  </Tabs.Root>
</Page.Root>

<AlertDialog.Root
  open={canceling !== null}
  onOpenChange={(open) => {
    if (!open) canceling = null;
  }}
>
  {#if canceling}
    {@const job = canceling}
    <AlertDialog.Content>
      <AlertDialog.Header>
        <AlertDialog.Title>Cancel backfill</AlertDialog.Title>
        <AlertDialog.Description>
          Cancel backfill {job.jobId}? Completed-chunk bars are kept.
        </AlertDialog.Description>
      </AlertDialog.Header>
      <AlertDialog.Footer>
        <AlertDialog.Action
          variant="destructive"
          disabled={cancel.isPending}
          onclick={confirmCancel}
        >
          Confirm
        </AlertDialog.Action>
        <AlertDialog.Cancel>Dismiss</AlertDialog.Cancel>
      </AlertDialog.Footer>
    </AlertDialog.Content>
  {/if}
</AlertDialog.Root>
