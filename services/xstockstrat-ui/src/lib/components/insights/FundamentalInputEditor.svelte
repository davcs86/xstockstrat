<script lang="ts">
  import { Button, NativeSelect } from '@hom3lab/tenant-kit-ui';
  import X from '@lucide/svelte/icons/x';
  import { FundamentalMetric } from '@xstockstrat/proto/indicators/v1/indicators_pb';
  import { listEditor } from '@/lib/client/listEditor.svelte';
  import { useFundamentalMetrics } from '@/lib/client/useFormulas';
  import RepeatableRowList from '@/lib/components/RepeatableRowList.svelte';

  // The fundamental metrics a formula reads, each as `data["<data_key>"]`; any one makes the formula
  // fundamentals-only. A row left unchosen (UNSPECIFIED) is dropped by the workspace on save.
  let {
    value,
    onChange,
  }: { value: FundamentalMetric[]; onChange: (next: FundamentalMetric[]) => void } = $props();

  type MetricRow = { metric: FundamentalMetric };
  const catalog = useFundamentalMetrics();
  const rows = $derived<MetricRow[]>(value.map((metric) => ({ metric })));
  const list = listEditor<MetricRow>(
    () => rows,
    (next) => onChange(next.map((row) => row.metric)),
    () => ({ metric: FundamentalMetric.UNSPECIFIED }),
  );
  const note = 'text-(length:--font-size-meta) text-muted-foreground';
</script>

<div class="flex flex-col gap-3">
  <p class={note}>
    Declare the fundamental metrics this formula reads. A non-empty list marks the formula
    fundamentals-only; each metric is available in the sandbox as
    <code class="text-foreground">data["pe_ratio"]</code> (its snake_case key).
  </p>
  {#if value.length === 0}
    <p class={note}>
      No fundamental inputs. Add metrics the formula reads via
      <code class="text-foreground">data["pe_ratio"]</code>.
    </p>
  {/if}
  <RepeatableRowList
    items={rows}
    onAdd={list.add}
    addLabel="Add fundamental input"
    onUpdate={list.update}
    onRemove={list.remove}
  >
    {#snippet row(metricRow, i, ctx)}
      <div class="flex items-center gap-2">
        <div class="min-w-0 flex-1">
          <NativeSelect
            aria-label="fundamental input {i}"
            value={metricRow.metric ? String(metricRow.metric) : ''}
            onchange={(event) =>
              ctx.update({ metric: Number(event.currentTarget.value) as FundamentalMetric })}
          >
            <option value="" disabled>Select a metric…</option>
            {#each catalog.data?.metrics ?? [] as metric (metric.dataKey)}
              <option value={String(metric.metric)}>{metric.meaning}</option>
            {/each}
          </NativeSelect>
        </div>
        <Button
          type="button"
          variant="ghost"
          size="icon"
          aria-label="remove fundamental input {i}"
          title="Remove"
          onclick={ctx.remove}
        >
          <X aria-hidden="true" />
        </Button>
      </div>
    {/snippet}
  </RepeatableRowList>
</div>
