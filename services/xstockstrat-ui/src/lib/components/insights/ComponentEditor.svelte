<script lang="ts">
  import { Button, Field, Input, NativeSelect } from '@hom3lab/tenant-kit-ui';
  import { ComponentKind } from '@xstockstrat/proto/analysis/v1/analysis_pb';
  import { ParameterType } from '@xstockstrat/proto/indicators/v1/indicators_pb';
  import { useFormulas } from '@/lib/client/useFormulas';
  import SuggestInput from '@/lib/components/SuggestInput.svelte';
  import { isNumericType, paramDefaultNumber, paramDefaultRaw } from '@/lib/formulaParameters';
  import {
    BUILTIN_INDICATORS,
    FUNDAMENTAL_METRICS,
    defaultParamsFor,
    findIndicator,
  } from '@/lib/strategyCatalog';
  import type { StrategyComponentDraft } from '@/lib/strategyDraft';
  import NumberInput from './NumberInput.svelte';

  // One component of a strategy: a built-in indicator, a custom formula or a fundamental metric. Parameters
  // are only ever the chosen indicator's or formula's own: nobody invents a key.
  let {
    value,
    onChange,
    onRemove,
  }: {
    value: StrategyComponentDraft;
    onChange: (next: StrategyComponentDraft) => void;
    onRemove: () => void;
  } = $props();

  const formulasQuery = useFormulas(() => ({ pageSize: 50 }));
  const formulas = $derived(formulasQuery.data?.formulas ?? []);
  const indicator = $derived(findIndicator(value.indicator));
  const selectedFormula = $derived(formulas.find((f) => f.formulaId === value.formulaId));

  // What is typed in the formula field until it names a formula; then the field shows that formula's name.
  let typedFormula = $state<string | undefined>();

  function selectFormula(formulaId: string) {
    const formula = formulas.find((f) => f.formulaId === formulaId);
    const params: Record<string, number> = {};
    for (const p of formula?.parameters ?? []) {
      if (isNumericType(p.type)) params[p.name] = paramDefaultNumber(p) ?? 0;
    }
    onChange({ ...value, formulaId, params });
  }

  function typeFormula(text: string) {
    const hit = formulas.find((f) => f.name === text || f.formulaId === text);
    typedFormula = hit ? undefined : text;
    if (hit) selectFormula(hit.formulaId);
    else if (text === '') selectFormula('');
  }

  const setParam = (key: string, next: number) =>
    onChange({ ...value, params: { ...value.params, [key]: next } });
  const grid = 'grid grid-cols-2 gap-2 sm:grid-cols-3';
  const note = 'text-(length:--font-size-meta) text-muted-foreground';
</script>

<div class="flex flex-col gap-3 rounded-(--radius-card-item) border p-3" data-testid="component">
  <div class="flex flex-wrap items-end gap-2">
    <Field label="Ref name" class="min-w-0 flex-1 basis-40">
      {#snippet children(control)}
        <Input
          {...control}
          placeholder="ref_name (e.g. sma_fast)"
          autocomplete="off"
          value={value.refName}
          oninput={(event) => onChange({ ...value, refName: event.currentTarget.value })}
        />
      {/snippet}
    </Field>
    <Field label="Component kind">
      {#snippet children(control)}
        <NativeSelect
          {...control}
          value={String(
            value.kind === ComponentKind.UNSPECIFIED ? ComponentKind.BUILTIN_INDICATOR : value.kind,
          )}
          onchange={(event) =>
            onChange({ ...value, kind: Number(event.currentTarget.value) as ComponentKind })}
        >
          <option value={String(ComponentKind.BUILTIN_INDICATOR)}>Builtin indicator</option>
          <option value={String(ComponentKind.CUSTOM_FORMULA)}>Custom formula</option>
          <option value={String(ComponentKind.FUNDAMENTAL)}>Fundamental metric</option>
        </NativeSelect>
      {/snippet}
    </Field>
    <Button type="button" variant="outline" onclick={onRemove}>Remove</Button>
  </div>

  {#if value.kind === ComponentKind.FUNDAMENTAL}
    <Field
      label="Fundamental metric"
      hint="Point-in-time as-of each bar (no look-ahead). Requires a fundamentals backfill and the analysis fundamentals gate enabled."
    >
      {#snippet children(control)}
        <NativeSelect
          {...control}
          value={value.fundamentalMetric || ''}
          onchange={(event) => onChange({ ...value, fundamentalMetric: event.currentTarget.value })}
        >
          <option value="" disabled>Select a metric…</option>
          {#each FUNDAMENTAL_METRICS as metric (metric.name)}
            <option value={metric.name}>{metric.name} — {metric.description}</option>
          {/each}
        </NativeSelect>
      {/snippet}
    </Field>
  {:else if value.kind === ComponentKind.CUSTOM_FORMULA}
    <Field
      label="Formula"
      hint={selectedFormula ? `Formula ID: ${selectedFormula.formulaId}` : undefined}
    >
      {#snippet children(control)}
        <SuggestInput
          {...control}
          placeholder="Select a formula…"
          options={formulas.map((f) => f.name)}
          bind:value={() => typedFormula ?? selectedFormula?.name ?? value.formulaId, typeFormula}
        />
      {/snippet}
    </Field>
    {#if selectedFormula && selectedFormula.fundamentalInputs.length > 0}
      <p class={note}>
        Fundamentals input — requires the fundamentals gate ON; use <code>.composite</code> for the headline.
      </p>
    {/if}
    {#if selectedFormula && selectedFormula.parameters.length > 0}
      <p class="text-(length:--font-size-meta) font-semibold text-muted-foreground">Parameters</p>
      <div class={grid}>
        {#each selectedFormula.parameters as p (p.name)}
          {#if isNumericType(p.type)}
            <Field label={p.name}>
              {#snippet children(control)}
                <NumberInput
                  {...control}
                  aria-label="param {p.name}"
                  value={value.params[p.name] ?? paramDefaultNumber(p) ?? 0}
                  fallback={0}
                  onChange={(next) => setParam(p.name, next)}
                />
              {/snippet}
            </Field>
          {:else}
            <Field
              label={p.name}
              hint="{p.type === ParameterType.BOOL
                ? 'bool'
                : 'string'} — not settable per strategy component"
            >
              {#snippet children(control)}
                <Input
                  {...control}
                  aria-label="param {p.name} (read-only)"
                  disabled
                  value={paramDefaultRaw(p)}
                />
              {/snippet}
            </Field>
          {/if}
        {/each}
      </div>
    {/if}
  {:else}
    <Field label="Indicator name">
      {#snippet children(control)}
        <NativeSelect
          {...control}
          value={indicator?.name ?? ''}
          onchange={(event) => {
            const name = event.currentTarget.value;
            onChange({ ...value, indicator: name, params: defaultParamsFor(name) });
          }}
        >
          <option value="" disabled>Select an indicator…</option>
          {#each BUILTIN_INDICATORS as builtin (builtin.name)}
            <option value={builtin.name}>{builtin.name} — {builtin.description}</option>
          {/each}
        </NativeSelect>
      {/snippet}
    </Field>
    {#if indicator}
      <p class="text-(length:--font-size-meta) font-semibold text-muted-foreground">Params</p>
      {#if indicator.params.length === 0}
        <p class={note}>{indicator.name} takes no parameters.</p>
      {:else}
        <div class={grid}>
          {#each indicator.params as p (p.key)}
            <Field label={p.label}>
              {#snippet children(control)}
                <NumberInput
                  {...control}
                  aria-label="param {p.label}"
                  value={value.params[p.key] ?? p.default}
                  fallback={0}
                  onChange={(next) => setParam(p.key, next)}
                />
              {/snippet}
            </Field>
          {/each}
        </div>
      {/if}
    {/if}
  {/if}
</div>
