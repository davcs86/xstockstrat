<script lang="ts">
  import { Alert, Badge, Button, Card, Input, NativeSelect } from '@hom3lab/tenant-kit-ui';
  import Play from '@lucide/svelte/icons/play';
  import Plus from '@lucide/svelte/icons/plus';
  import Trash2 from '@lucide/svelte/icons/trash-2';
  import {
    ScreenKind,
    ScreenResultStatus,
    type Comparator,
  } from '@xstockstrat/proto/analysis/v1/analysis_pb';
  import { criteriaList } from '@/lib/client/criteriaList.svelte';
  import { useScreenSymbols } from '@/lib/client/useScreenSymbols';
  import DataTable, { type Column } from '@/lib/components/DataTable.svelte';
  import { errMessage } from '@/lib/errMessage';
  import { parseDecimal } from '@/lib/orderShared';
  import {
    COMPARATOR_LABELS,
    KIND_OPTIONS,
    buildScreenCriterion,
    comparatorGlyph,
    type CriterionRow,
  } from '@/lib/screenCriteria';
  import {
    BUILTIN_INDICATORS,
    DEFAULT_FUNDAMENTAL_METRIC,
    FUNDAMENTAL_METRICS,
  } from '@/lib/strategyCatalog';

  // One symbol against ad hoc criteria (ScreenSymbols). On one symbol the rank fields collapse to 0.5, so
  // only each criterion's raw reading and verdict are shown, never a score.
  let { symbol }: { symbol: string } = $props();

  const screen = useScreenSymbols();
  const list = criteriaList();
  // The criteria of the run, so the rows show what was screened and not a later edit.
  let ranCriteria = $state.raw<CriterionRow[]>([]);

  function runScan() {
    if (list.criteria.length === 0) return;
    const snapshot = list.criteria;
    screen.mutate(
      { symbols: [symbol], criteria: snapshot.map(buildScreenCriterion) },
      { onSuccess: () => (ranCriteria = snapshot) },
    );
  }

  const result = $derived(screen.data?.results[0]);
  // A criterion that was skipped is in neither map of the result.
  const evaluated = (row: CriterionRow) => !!result && row.refName in result.criterionRawValues;

  function setThreshold(i: number, input: HTMLInputElement) {
    const text = input.value.trim();
    const value = text.startsWith('-') ? -parseDecimal(text.slice(1)) : parseDecimal(text);
    if (Number.isNaN(value)) input.value = String(list.criteria[i].threshold);
    else list.update(i, { threshold: value });
  }

  // At 200 % text a label wraps in its button.
  const WRAP = 'max-w-full text-center whitespace-normal';
  const columns: Column<CriterionRow>[] = [
    {
      key: 'criterion',
      header: 'Criterion',
      value: (row) => `${row.metricName} ${comparatorGlyph(row.op)} ${row.threshold}`,
    },
    {
      key: 'raw',
      header: 'Raw',
      numeric: true,
      value: (row) =>
        evaluated(row) ? (result?.criterionRawValues[row.refName]?.toFixed(2) ?? '—') : '—',
    },
    { key: 'threshold', header: 'Threshold', numeric: true, value: (row) => String(row.threshold) },
    { key: 'pass', header: 'Pass' },
  ];
</script>

<Card.Root data-testid="symbol-screening">
  <Card.Header>
    <Card.Title level={2}>Screening</Card.Title>
    <Card.Description>
      {symbol} isn't on a watchlist — test it against ad hoc criteria.
    </Card.Description>
  </Card.Header>
  <Card.Content class="flex flex-col gap-3">
    {#each list.criteria as criterion, i (i)}
      <div
        class="flex flex-wrap items-center gap-2 rounded-(--radius-input) border p-3"
        data-testid="symbol-criterion-row"
      >
        <div class="min-w-0 flex-1 basis-40">
          <NativeSelect
            aria-label="kind"
            value={String(criterion.kind)}
            onchange={(event) => {
              const kind = Number(event.currentTarget.value) as CriterionRow['kind'];
              list.update(i, {
                kind,
                metricName:
                  kind === ScreenKind.TECHNICAL_INDICATOR
                    ? BUILTIN_INDICATORS[0].name
                    : DEFAULT_FUNDAMENTAL_METRIC,
              });
            }}
          >
            {#each KIND_OPTIONS as option (option.value)}
              <option value={String(option.value)}>{option.label}</option>
            {/each}
          </NativeSelect>
        </div>
        <div class="min-w-0 flex-1 basis-40">
          <NativeSelect
            aria-label="metric"
            class="font-mono"
            value={criterion.metricName}
            onchange={(event) => list.update(i, { metricName: event.currentTarget.value })}
          >
            {#each criterion.kind === ScreenKind.TECHNICAL_INDICATOR ? BUILTIN_INDICATORS : FUNDAMENTAL_METRICS as metric (metric.name)}
              <option value={metric.name}>{metric.name} — {metric.description}</option>
            {/each}
          </NativeSelect>
        </div>
        <div class="w-20">
          <NativeSelect
            aria-label="comparator"
            value={String(criterion.op)}
            onchange={(event) =>
              list.update(i, { op: Number(event.currentTarget.value) as Comparator })}
          >
            {#each COMPARATOR_LABELS as option (option.value)}
              <option value={String(option.value)}>{option.label}</option>
            {/each}
          </NativeSelect>
        </div>
        <Input
          aria-label="threshold"
          class="w-28"
          autocomplete="off"
          value={String(criterion.threshold)}
          onchange={(event) => setThreshold(i, event.currentTarget)}
        />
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
    {/each}
    <div class="flex flex-wrap gap-2">
      <Button variant="outline" class={WRAP} onclick={list.add}>
        <Plus aria-hidden="true" /> Add criterion
      </Button>
      <Button
        class={WRAP}
        data-testid="run-symbol-screen"
        disabled={screen.isPending || list.criteria.length === 0}
        onclick={runScan}
      >
        <Play aria-hidden="true" /> Run screen
      </Button>
    </div>

    {#if screen.isPending}
      <p
        data-testid="symbol-screen-loading"
        class="text-(length:--font-size-secondary) text-muted-foreground"
      >
        Screening…
      </p>
    {/if}
    {#if screen.error}
      <Alert.Root variant="destructive" data-testid="symbol-screen-error">
        <Alert.Description>{errMessage(screen.error)}</Alert.Description>
      </Alert.Root>
    {/if}

    {#if result && !screen.isPending}
      {#if result.status === ScreenResultStatus.INSUFFICIENT_DATA}
        <div
          data-testid="symbol-screen-insufficient"
          class="flex flex-wrap items-center gap-2 text-(length:--font-size-secondary) text-muted-foreground"
        >
          <Badge class="tone-warning">Insufficient data</Badge>
          <span>
            Not enough data to screen {symbol}{result.gap
              ? ` — needs ${result.gap.barsNeed} bars, has ${result.gap.barsHave}.`
              : '.'}
          </span>
        </div>
      {:else if result.scoreUnavailable}
        <div data-testid="symbol-screen-unevaluated" class="flex flex-col gap-1">
          <p class="font-semibold">Not evaluated</p>
          <p class="text-(length:--font-size-secondary) text-muted-foreground">
            No screening criteria could be evaluated for {symbol} — this is not a pass or a fail.
          </p>
        </div>
      {:else}
        <div data-testid="symbol-screen-results">
          <DataTable
            label="Screening results"
            {columns}
            rows={ranCriteria}
            key={(row) => row.refName}
            rowAttrs={() => ({ 'data-testid': 'symbol-screen-row' })}
          >
            {#snippet cell(row, column)}
              {#if column.key !== 'pass'}
                {column.value?.(row)}
              {:else if !evaluated(row)}
                —
              {:else if result.criterionPassed[row.refName]}
                <Badge class="tone-buy">Pass</Badge>
              {:else}
                <Badge class="tone-sell">Fail</Badge>
              {/if}
            {/snippet}
          </DataTable>
        </div>
      {/if}
    {/if}
  </Card.Content>
</Card.Root>
