<script lang="ts">
  import { Badge } from '@hom3lab/tenant-kit-ui';
  import type { ExecuteFormulaResponse } from '@xstockstrat/proto/indicators/v1/indicators_pb';
  import { EXIT_REASON } from './formulaReference';
  import IndexChart from './IndexChart.svelte';

  // The outcome of one run of a formula: how it ended, each entry of `result`, and what it printed. A
  // numeric series is drawn against its index.
  let { result }: { result: ExecuteFormulaResponse } = $props();

  const exit = $derived(EXIT_REASON[result.exitReason] ?? EXIT_REASON[0]);
  const outputs = $derived(Object.entries(result.output ?? {}));
  const asSeries = (value: unknown): number[] | null =>
    Array.isArray(value) && value.length > 0 && value.every((x) => typeof x === 'number')
      ? (value as number[])
      : null;
  const eyebrow = 'text-(length:--font-size-meta-sm) font-semibold text-muted-foreground';
  const block =
    'max-h-40 overflow-auto rounded-(--radius-compact) bg-muted p-2 text-(length:--font-size-meta) whitespace-pre-wrap';
</script>

<div
  class="flex flex-col gap-3 rounded-(--radius-card-item) border p-3"
  data-testid="formula-run-result"
>
  <p class="flex flex-wrap items-center gap-2 text-(length:--font-size-meta)">
    <Badge class={result.success ? 'tone-buy' : 'tone-destructive'}>
      {result.success ? 'Passed' : 'Failed'}
    </Badge>
    <Badge class="tone-{exit.tone}">{exit.label}</Badge>
    <span class="text-muted-foreground tabular-nums">{String(result.executionMs)} ms</span>
  </p>
  {#if result.error}
    <p class="text-(length:--font-size-secondary) font-semibold text-destructive">{result.error}</p>
  {/if}
  {#if outputs.length > 0}
    <div class="flex flex-col gap-2">
      <p class={eyebrow}>result</p>
      {#each outputs as [name, value] (name)}
        {@const series = asSeries(value)}
        <div class="flex flex-col gap-1 border-t pt-2" data-testid="formula-output-{name}">
          <p class="font-mono text-(length:--font-size-secondary)">{name}</p>
          {#if series}
            <IndexChart
              label="Output {name}"
              summary="{series.length} pts · last {series[series.length - 1]}"
              series={[{ name, values: series }]}
              height={96}
              empty="One point is no line; its value is in the Chart data."
            />
          {:else}
            <pre class={block}>{JSON.stringify(value)}</pre>
          {/if}
        </div>
      {/each}
    </div>
  {/if}
  {#if result.stdout}
    <div>
      <p class={eyebrow}>stdout</p>
      <pre class={block}>{result.stdout}</pre>
    </div>
  {/if}
  {#if result.stderr}
    <div>
      <p class={eyebrow}>stderr</p>
      <pre class="{block} text-destructive">{result.stderr}</pre>
    </div>
  {/if}
</div>
