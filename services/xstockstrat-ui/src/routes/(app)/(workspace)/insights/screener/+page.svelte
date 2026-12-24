<script lang="ts">
  import { onMount, untrack } from 'svelte';
  import {
    Alert,
    Badge,
    Button,
    Card,
    Field,
    Input,
    NativeSelect,
    Page,
    PageHeader,
    ToggleGroup,
    cn,
  } from '@hom3lab/tenant-kit-ui';
  import Play from '@lucide/svelte/icons/play';
  import Plus from '@lucide/svelte/icons/plus';
  import Trash2 from '@lucide/svelte/icons/trash-2';
  import {
    ScreenKind,
    ScreenResultStatus,
    type Comparator,
  } from '@xstockstrat/proto/analysis/v1/analysis_pb';
  import type { RefusedSymbol } from '@xstockstrat/proto/portfolio/v1/portfolio_pb';
  import { APP_NAME } from '@/lib/app';
  import { criteriaList } from '@/lib/client/criteriaList.svelte';
  import {
    MAX_POLL_ATTEMPTS,
    useScreenSymbols,
    useScreenSymbolsPoll,
    type ScreenSymbolsInput,
    type ScreenSymbolsResult,
  } from '@/lib/client/useScreenSymbols';
  import {
    useAddWatchlistSymbols,
    useCreateWatchlist,
    useWatchlists,
  } from '@/lib/client/useWatchlists';
  import DataTable, { type Column } from '@/lib/components/DataTable.svelte';
  import RangeInput from '@/lib/components/RangeInput.svelte';
  import Skeleton from '@/lib/components/Skeleton.svelte';
  import RefusedSymbolsNotice from '@/lib/components/insights/RefusedSymbolsNotice.svelte';
  import { errMessage } from '@/lib/errMessage';
  import { formatLastRun } from '@/lib/formatLastRun';
  import { parseDecimal } from '@/lib/orderShared';
  import { scoreColor } from '@/lib/scoreDisplay';
  import {
    COMPARATOR_LABELS,
    KIND_OPTIONS,
    buildScreenCriterion,
    comparatorGlyph,
    type CriterionRow,
  } from '@/lib/screenCriteria';
  import { SCREEN_PRESETS } from '@/lib/screenPresets';
  import { normalizeWeights } from '@/lib/screenWeights';
  import {
    BUILTIN_INDICATORS,
    DEFAULT_FUNDAMENTAL_METRIC,
    FUNDAMENTAL_METRICS,
  } from '@/lib/strategyCatalog';

  type Result = ScreenSymbolsResult['results'][number];

  // A display constant, not a config key.
  const TOP_N = 5;

  const screen = useScreenSymbols();
  const watchlists = useWatchlists();
  const createWatchlist = useCreateWatchlist();
  const addSymbols = useAddWatchlistSymbols();
  const list = criteriaList();

  // The criteria are drawn in the browser only: a choice made in the server's markup, before the page's
  // scripts run, would be shown and never heard.
  let ready = $state(false);
  onMount(() => {
    ready = true;
  });

  let symbolsText = $state('AAPL MSFT GOOG');
  let preset = $state('');
  let lastRun = $state<{ at: Date; count: number } | null>(null);
  let saveName = $state('');
  let refused = $state.raw<RefusedSymbol[]>([]);
  let targetListId = $state('');
  let results = $state.raw<Result[]>([]);
  // Grows with every scan, so a poll of a scan that was replaced lands in its own cache entry.
  let scanGeneration = $state(0);
  let lastScanReq = $state.raw<ScreenSymbolsInput | null>(null);
  let pollingEnabled = $state(true);
  let pollAttempts = $state(0);

  const shares = $derived(normalizeWeights(list.criteria.map((c) => c.weight)));
  const errorMessage = $derived(screen.error ? errMessage(screen.error) : null);
  // INSUFFICIENT_DATA has two causes: too few bars (it carries a `gap`) or no fundamentals source (none).
  const pendingRows = $derived(
    results.filter((r) => r.status === ScreenResultStatus.INSUFFICIENT_DATA),
  );
  const pendingFundamentals = $derived(pendingRows.filter((r) => !r.gap));
  // Saving takes what passed when a hard filter is on, else every result.
  const saveSymbols = $derived(
    (list.criteria.some((c) => c.hardFilter) ? results.filter((r) => r.passed) : results).map(
      (r) => r.symbol,
    ),
  );
  const topSymbols = $derived(results.slice(0, TOP_N).map((r) => r.symbol));
  const rank = $derived(new Map(results.map((r, i) => [r.symbol, i + 1])));

  const poll = useScreenSymbolsPoll(() => ({
    req: lastScanReq,
    generation: scanGeneration,
    enabled: pollingEnabled && lastScanReq !== null && pendingRows.length > 0,
  }));

  // Follows the update times, not the data: an identical answer keeps its reference and would count once.
  // Derived, so the effect runs once an answer, not at every other change of the query's state.
  const answered = $derived(`${poll.dataUpdatedAt}:${poll.errorUpdatedAt}`);
  $effect(() => {
    if (answered === '0:0') return;
    untrack(() => {
      const incoming = poll.data?.results;
      if (incoming) {
        // Every answer is the whole result set of the same scan, so rows are replaced by symbol, in place.
        const bySymbol = new Map(incoming.map((r) => [r.symbol, r]));
        results = results.map((r) => bySymbol.get(r.symbol) ?? r);
      }
      pollAttempts += 1;
    });
  });

  function runScan() {
    const symbols = symbolsText.split(/[\s,]+/).filter(Boolean);
    if (symbols.length === 0) return;
    const req: ScreenSymbolsInput = { symbols, criteria: list.criteria.map(buildScreenCriterion) };
    scanGeneration += 1;
    lastScanReq = null;
    pollAttempts = 0;
    pollingEnabled = true;
    screen.mutate(req, {
      onSuccess: (data) => {
        lastRun = { at: new Date(), count: symbols.length };
        results = data.results;
        lastScanReq = req;
      },
    });
  }

  function loadPreset(id: string) {
    const found = SCREEN_PRESETS.find((p) => p.id === id);
    if (found) list.setCriteria(found.criteria.map((c) => ({ ...c })));
    preset = '';
  }

  // A threshold may be below zero; a text that is not a number changes nothing.
  function typed(text: string): number | undefined {
    const t = text.trim();
    const n = t.startsWith('-') ? -parseDecimal(t.slice(1)) : parseDecimal(t);
    return Number.isNaN(n) ? undefined : n;
  }

  function saveAsWatchlist() {
    const name = saveName.trim();
    if (!name || saveSymbols.length === 0) return;
    refused = [];
    createWatchlist.mutate(
      { name, symbols: saveSymbols },
      {
        onSuccess: (res) => {
          saveName = '';
          refused = res.refusedSymbols;
        },
      },
    );
  }

  function addTop() {
    if (!targetListId || topSymbols.length === 0) return;
    refused = [];
    addSymbols.mutate(
      { watchlistId: targetListId, symbols: topSymbols },
      { onSuccess: (res) => (refused = res.refusedSymbols) },
    );
  }

  // Every column but the rank sorts; a row keeps the rank the scan gave it.
  const byNumber = (pick: (r: Result) => number) => (a: Result, b: Result) => pick(a) - pick(b);
  const columns: Column<Result>[] = [
    { key: 'rank', header: 'Rank', numeric: true, value: (r) => String(rank.get(r.symbol) ?? '') },
    { key: 'symbol', header: 'Symbol', sort: (a, b) => a.symbol.localeCompare(b.symbol) },
    { key: 'score', header: 'Score', numeric: true, sort: byNumber((r) => r.score) },
    {
      key: 'pe',
      header: 'P/E',
      numeric: true,
      value: (r) => (r.pe ? r.pe.toFixed(1) : '—'),
      sort: byNumber((r) => r.pe),
    },
    {
      key: 'rsi',
      header: 'RSI',
      numeric: true,
      value: (r) => (r.rsi ? r.rsi.toFixed(0) : '—'),
      sort: byNumber((r) => r.rsi),
    },
    {
      key: 'atr',
      header: 'ATR',
      numeric: true,
      value: (r) => (r.atr ? r.atr.toFixed(2) : '—'),
      sort: byNumber((r) => r.atr),
    },
    {
      key: 'revGrowth',
      header: 'Rev growth',
      numeric: true,
      value: (r) => (r.revGrowth ? `${(r.revGrowth * 100).toFixed(1)}%` : '—'),
      sort: byNumber((r) => r.revGrowth),
    },
    { key: 'held', header: 'Held', sort: byNumber((r) => Number(r.held)) },
    {
      key: 'passed',
      header: 'Passed',
      value: (r) => (r.passed ? '✓' : '—'),
      sort: byNumber((r) => Number(r.passed)),
    },
    { key: 'status', header: 'Status', sort: byNumber((r) => r.status) },
  ];
</script>

<svelte:head><title>Screener · {APP_NAME}</title></svelte:head>

<Page.Root width="fluid">
  <PageHeader
    title="Screener"
    description="Find candidates worth watching — rank a symbol universe against weighted criteria."
  />
  <Page.Grid>
    <Card.Root class="col-span-full">
      <Card.Header class="flex-row flex-wrap items-baseline justify-between gap-2">
        <Card.Title level={2}>Criteria</Card.Title>
        <Card.Description>weights normalize to 1.0</Card.Description>
      </Card.Header>
      <Card.Content class="flex flex-col gap-3">
        {#if !ready}
          <Skeleton class="h-64 w-full" />
        {:else}
          <Field label="Symbols (space or comma separated)">
            {#snippet children(control)}
              <Input
                {...control}
                data-testid="screen-symbols"
                placeholder="AAPL MSFT GOOG"
                autocomplete="off"
                bind:value={symbolsText}
              />
            {/snippet}
          </Field>

          <NativeSelect
            aria-label="Load preset"
            data-testid="preset-selector"
            bind:value={preset}
            onchange={(event) => loadPreset(event.currentTarget.value)}
          >
            <option value="">Load preset…</option>
            {#each SCREEN_PRESETS as p (p.id)}
              <option value={p.id} data-testid="preset-{p.id}">{p.name} — {p.description}</option>
            {/each}
          </NativeSelect>

          {#each list.criteria as c, i (i)}
            <div
              class="flex flex-col gap-2 rounded-(--radius-control) border p-3"
              data-testid="criterion-row"
            >
              <!-- The kind says whether the metric is a fundamentals field or is computed from bars. -->
              <div class="flex flex-wrap items-center gap-2 *:max-w-full">
                <NativeSelect
                  aria-label="kind"
                  value={String(c.kind)}
                  onchange={(event) => {
                    const kind = Number(event.currentTarget.value) as CriterionRow['kind'];
                    // The metric starts again at one the new kind has: a fundamentals name is no indicator.
                    list.update(i, {
                      kind,
                      metricName:
                        kind === ScreenKind.TECHNICAL_INDICATOR
                          ? BUILTIN_INDICATORS[0].name
                          : DEFAULT_FUNDAMENTAL_METRIC,
                    });
                  }}
                >
                  {#each KIND_OPTIONS as o (o.value)}
                    <option value={String(o.value)}>{o.label}</option>
                  {/each}
                </NativeSelect>
                <NativeSelect
                  aria-label="metric"
                  class="font-mono"
                  value={c.metricName}
                  onchange={(event) => list.update(i, { metricName: event.currentTarget.value })}
                >
                  {#if c.kind === ScreenKind.TECHNICAL_INDICATOR}
                    {#each BUILTIN_INDICATORS as indicator (indicator.name)}
                      <option value={indicator.name}>{indicator.name}</option>
                    {/each}
                  {:else}
                    {#each FUNDAMENTAL_METRICS as m (m.name)}
                      <option value={m.name}>{m.name} — {m.description}</option>
                    {/each}
                  {/if}
                </NativeSelect>
                <NativeSelect
                  aria-label="comparator"
                  value={String(c.op)}
                  onchange={(event) =>
                    list.update(i, { op: Number(event.currentTarget.value) as Comparator })}
                >
                  {#each COMPARATOR_LABELS as o (o.value)}
                    <option value={String(o.value)}>{o.label}</option>
                  {/each}
                </NativeSelect>
                <Input
                  aria-label="threshold"
                  class="w-28"
                  inputmode="decimal"
                  autocomplete="off"
                  value={String(c.threshold)}
                  oninput={(event) => {
                    const threshold = typed(event.currentTarget.value);
                    if (threshold !== undefined) list.update(i, { threshold });
                  }}
                />
                <ToggleGroup.Root
                  type="single"
                  bind:value={
                    () => (c.hardFilter ? 'hard' : 'rank'),
                    (v) => v && list.update(i, { hardFilter: v === 'hard' })
                  }
                >
                  <ToggleGroup.Item value="hard">
                    hard<span class="sr-only"> filter</span>
                  </ToggleGroup.Item>
                  <ToggleGroup.Item value="rank">
                    rank<span class="sr-only"> only</span>
                  </ToggleGroup.Item>
                </ToggleGroup.Root>
                <Button
                  variant="outline"
                  size="icon"
                  aria-label="remove criterion"
                  title="Remove criterion"
                  onclick={() => list.remove(i)}
                >
                  <Trash2 aria-hidden="true" />
                </Button>
              </div>

              <div
                class="flex flex-wrap items-center gap-x-3 gap-y-1 text-(length:--font-size-secondary) text-muted-foreground"
              >
                <span class="font-mono text-foreground">
                  {c.metricName}
                  {comparatorGlyph(c.op)}
                  {c.threshold}
                </span>
                <RangeInput
                  label="weight"
                  name="weight slider"
                  class="max-w-full basis-56"
                  min={0}
                  max={1}
                  step={0.05}
                  format={(v) => v.toFixed(2)}
                  bind:value={() => c.weight, (weight) => list.update(i, { weight })}
                />
                <Input
                  aria-label="weight"
                  class="w-20"
                  inputmode="decimal"
                  autocomplete="off"
                  value={String(c.weight)}
                  oninput={(event) => {
                    const weight = typed(event.currentTarget.value);
                    if (weight !== undefined) list.update(i, { weight });
                  }}
                />
                <span data-testid="weight-share" class="tabular-nums">
                  {(shares[i] * 100).toFixed(0)}% of weight
                </span>
              </div>
            </div>
          {/each}

          <div class="flex flex-wrap gap-2">
            <Button variant="outline" onclick={list.add}>
              <Plus aria-hidden="true" />
              Add criterion
            </Button>
            <Button data-testid="run-screen" disabled={screen.isPending} onclick={runScan}>
              <Play aria-hidden="true" />
              Run scan
            </Button>
          </div>

          {#if screen.isPending}
            <p
              data-testid="screen-loading"
              class="text-(length:--font-size-secondary) text-muted-foreground"
            >
              Scanning…
            </p>
          {/if}
          {#if errorMessage}
            <Alert.Root variant="destructive" data-testid="screen-error">
              <Alert.Description>{errorMessage}</Alert.Description>
            </Alert.Root>
          {/if}
        {/if}
      </Card.Content>
    </Card.Root>

    {#if !screen.isPending && results.length > 0}
      <Card.Root class="col-span-full">
        <Card.Header>
          <Card.Title level={2}>Candidates</Card.Title>
          <Card.Description data-testid="candidates-summary">
            {results.filter((r) => r.passed).length} of {results.length} passed the hard filters
            {#if lastRun}
              <span data-testid="last-run">
                · {formatLastRun(lastRun.at, Date.now())} · {lastRun.count} symbols
              </span>
            {/if}
          </Card.Description>
        </Card.Header>
        <Card.Content class="flex flex-col gap-3">
          <div class="flex flex-wrap items-center gap-2 *:max-w-full">
            <Input
              aria-label="new watchlist name"
              class="w-48"
              placeholder="New list name"
              autocomplete="off"
              bind:value={saveName}
            />
            <Button
              variant="outline"
              data-testid="save-as-watchlist"
              disabled={createWatchlist.isPending || !saveName.trim() || saveSymbols.length === 0}
              onclick={saveAsWatchlist}
            >
              Save {saveSymbols.length} as watchlist
            </Button>
            <NativeSelect aria-label="Target watchlist" bind:value={targetListId}>
              <option value="">Add top {TOP_N} to…</option>
              {#each watchlists.data?.watchlists ?? [] as wl (wl.watchlistId)}
                <option value={wl.watchlistId}>{wl.name}</option>
              {/each}
            </NativeSelect>
            <Button
              variant="outline"
              data-testid="add-top-n"
              disabled={addSymbols.isPending || !targetListId || topSymbols.length === 0}
              onclick={addTop}
            >
              Add top {topSymbols.length}
            </Button>
          </div>
          {#if createWatchlist.error}
            <Alert.Root variant="destructive">
              <Alert.Description>{createWatchlist.error.message}</Alert.Description>
            </Alert.Root>
          {/if}
          <RefusedSymbolsNotice {refused} />
          {#if pendingFundamentals.length > 0}
            <Alert.Root data-testid="fundamentals-pending-banner">
              <Alert.Description>
                Fundamentals data isn't available right now for
                {pendingFundamentals.length === results.length
                  ? 'any symbol'
                  : `${pendingFundamentals.length} of ${results.length} symbols`}
                — re-run this scan later once it is.
              </Alert.Description>
            </Alert.Root>
          {/if}
          {#if pendingRows.length > 0 && pollingEnabled}
            {#if pollAttempts < MAX_POLL_ATTEMPTS}
              <div
                data-testid="screener-checking"
                class="flex flex-wrap items-center gap-2 text-(length:--font-size-secondary) text-muted-foreground"
              >
                <span>
                  Checking for updated data… (attempt
                  {Math.min(pollAttempts + 1, MAX_POLL_ATTEMPTS)} of {MAX_POLL_ATTEMPTS})
                </span>
                <Button
                  variant="outline"
                  data-testid="stop-polling"
                  onclick={() => (pollingEnabled = false)}
                >
                  Stop checking
                </Button>
              </div>
            {:else}
              <p
                data-testid="screener-polling-gave-up"
                class="text-(length:--font-size-secondary) text-muted-foreground"
              >
                Gave up checking — {pendingRows.length} of {results.length} symbols are still not available.
                Run the scan again later to retry.
              </p>
            {/if}
          {/if}

          <div data-testid="screen-results">
            <DataTable
              label="Screen results"
              {columns}
              rows={results}
              key={(r) => r.symbol}
              rowAttrs={() => ({ 'data-testid': 'result-row' })}
            >
              {#snippet cell(r, column)}
                {#if column.key === 'symbol'}
                  <span class="font-mono font-semibold">{r.symbol}</span>
                {:else if column.key === 'score'}
                  <!-- A score that is unavailable is a placeholder inside the service, never a result. -->
                  {#if r.scoreUnavailable}
                    <span class="text-muted-foreground">—</span>
                  {:else}
                    <span
                      class={cn(
                        'inline-flex items-center gap-1.5 font-semibold',
                        scoreColor(r.score),
                      )}
                    >
                      <span aria-hidden="true" class="size-2 rounded-full bg-current"></span>
                      {r.score.toFixed(3)}
                    </span>
                  {/if}
                {:else if column.key === 'held'}
                  {#if r.held}<Badge class="tone-paper">Held</Badge>{:else}—{/if}
                {:else if column.key === 'status'}
                  {#if r.status === ScreenResultStatus.INSUFFICIENT_DATA}
                    {#if r.gap}
                      <Badge class="tone-warning" data-testid="insufficient-data">
                        Insufficient data
                      </Badge>
                    {:else}
                      <Badge
                        class="tone-warning"
                        data-testid="fundamentals-pending"
                        title="The fundamentals data source is currently unavailable — this candidate will be re-scored on a later scan once it's back."
                      >
                        Fundamentals pending
                      </Badge>
                    {/if}
                  {:else if r.scoreUnavailable}
                    <!-- Evaluated, but no criterion had data: it may stay so (an ETF has no P/E). -->
                    <Badge
                      class="tone-warning"
                      data-testid="no-criteria-data"
                      title="No criteria data could be used for this candidate (missing data or an evaluation fault) — its score is not a real result."
                    >
                      No criteria data
                    </Badge>
                  {:else}
                    <Badge class="tone-info">OK</Badge>
                  {/if}
                {:else}
                  {column.value?.(r)}
                {/if}
              {/snippet}
            </DataTable>
          </div>
          <p class="text-(length:--font-size-meta) text-muted-foreground">
            ATR is a close-only approximation (not exact).
          </p>
        </Card.Content>
      </Card.Root>
    {/if}
  </Page.Grid>
</Page.Root>
