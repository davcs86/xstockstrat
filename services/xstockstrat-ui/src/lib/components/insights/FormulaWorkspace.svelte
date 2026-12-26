<script lang="ts" module>
  import type { FundamentalMetric as Metric } from '@xstockstrat/proto/indicators/v1/indicators_pb';
  import type { FormulaOutputInit, FormulaParameterInit } from '@/lib/client/useFormulas';

  /**
   * The author of a built-in formula (the indicators service's SYSTEM_AUTHOR). Such a formula is read-only
   * here, and the service refuses every update and delete of it.
   */
  export const SYSTEM_FORMULA_AUTHOR = 'system';

  export type FormulaValues = {
    name: string;
    description: string;
    source: string;
    parameters: FormulaParameterInit[];
    outputs: FormulaOutputInit[];
    warmupPeriod: number;
    fundamentalInputs: Metric[];
  };
</script>

<script lang="ts">
  import { onMount, untrack } from 'svelte';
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
    Textarea,
  } from '@hom3lab/tenant-kit-ui';
  import BookOpen from '@lucide/svelte/icons/book-open';
  import Play from '@lucide/svelte/icons/play';
  import Sparkles from '@lucide/svelte/icons/sparkles';
  import {
    FundamentalMetric,
    ParameterType,
    type FormulaDefinition,
  } from '@xstockstrat/proto/indicators/v1/indicators_pb';
  import { insightsMarketDataClient } from '@/lib/browserClients/insightsMarketDataClient';
  import { useExecuteFormula, useFundamentalMetrics } from '@/lib/client/useFormulas';
  import { outputDraftFromProto, toOutputInit, type OutputDraft } from '@/lib/formulaOutputs';
  import {
    draftFromProto,
    parseSignedDecimal,
    toParameterInit,
    type ParameterDraft,
  } from '@/lib/formulaParameters';
  import { fundamentalsToInputData } from '@/lib/fundamentalMetrics';
  import FormulaEditor from './FormulaEditor.svelte';
  import FormulaReferencePanel from './FormulaReferencePanel.svelte';
  import FormulaRunResult from './FormulaRunResult.svelte';
  import FundamentalInputEditor from './FundamentalInputEditor.svelte';
  import OutputEditor from './OutputEditor.svelte';
  import ParameterEditor from './ParameterEditor.svelte';
  import {
    BLANK_TEMPLATE,
    SAMPLE_INPUT_JSON,
    SAMPLE_OHLCV,
    type FormulaTemplate,
  } from './formulaReference';

  // The formula's notebook, for a new formula and a stored one: its description, its parameters, outputs
  // and fundamental inputs, its code, and a run of the code as it stands in the editor, saved or not.
  let {
    mode,
    formula,
    saving,
    saveError,
    onSave,
    onDelete,
    deleting = false,
  }: {
    mode: 'create' | 'edit';
    /** The stored formula of the edit page; read once, so the page keys this component by its id. */
    formula?: FormulaDefinition;
    saving: boolean;
    saveError: string | null;
    onSave: (values: FormulaValues) => void;
    onDelete?: () => void;
    deleting?: boolean;
  } = $props();

  const seed = untrack(() => formula);
  const author = seed?.author;
  const deleted = seed?.deleted ?? false;
  // A system formula and a deleted one cannot be changed; they can still be run.
  const readOnly = author === SYSTEM_FORMULA_AUTHOR || deleted;

  // The new-formula page is drawn on the server; a click before its scripts run would be lost.
  let ready = $state(false);
  onMount(() => {
    ready = true;
  });

  let name = $state(seed?.name ?? '');
  let description = $state(seed?.description ?? '');
  let source = $state(seed?.source ?? BLANK_TEMPLATE.source);
  let warmupPeriod = $state(String(seed?.warmupPeriod ?? 0));
  let parameters = $state.raw<ParameterDraft[]>((seed?.parameters ?? []).map(draftFromProto));
  let outputs = $state.raw<OutputDraft[]>((seed?.outputs ?? []).map(outputDraftFromProto));
  let fundamentalInputs = $state.raw<FundamentalMetric[]>(seed?.fundamentalInputs ?? []);
  let paramValues = $state.raw<Record<string, string>>({});
  let jsonInput = $state(SAMPLE_INPUT_JSON);
  let jsonError = $state<string | null>(null);
  let showReference = $state(true);
  // The fundamentals test values, by snake_case data key, as typed.
  let gridValues = $state.raw<Record<string, string>>({});
  let symbol = $state('');
  let loadingFundamentals = $state(false);
  let fundamentalsError = $state<string | null>(null);
  let confirmDelete = $state(false);

  const execute = useExecuteFormula();
  const metricsCatalog = useFundamentalMetrics();
  // Declared metrics, as the catalog names them. Any one switches the run cell from JSON to a value grid.
  const declaredMetrics = $derived(
    fundamentalInputs
      .filter((metric) => metric !== FundamentalMetric.UNSPECIFIED)
      .flatMap((metric) => metricsCatalog.data?.metrics.find((c) => c.metric === metric) ?? []),
  );
  const hasFundamentals = $derived(declaredMetrics.length > 0);
  const named = $derived(parameters.filter((p) => p.name.trim()));

  async function loadFundamentals() {
    const wanted = symbol.trim().toUpperCase();
    if (!wanted) return;
    loadingFundamentals = true;
    fundamentalsError = null;
    try {
      const response = await insightsMarketDataClient.getFundamentalsMulti({ symbols: [wanted] });
      const row = response.fundamentals[0];
      if (!row) {
        fundamentalsError = `No fundamentals for ${wanted}`;
        return;
      }
      // A metric the provider lacks is blank, never NaN.
      const values = fundamentalsToInputData(row, declaredMetrics);
      gridValues = Object.fromEntries(
        Object.entries(values).map(([key, value]) => [key, value === null ? '' : String(value)]),
      );
    } catch (error) {
      fundamentalsError = error instanceof Error ? error.message : 'Failed to load fundamentals';
    } finally {
      loadingFundamentals = false;
    }
  }

  function run() {
    let inputData: Record<string, unknown>;
    if (hasFundamentals) {
      // A blank or unreadable value is left out, so `data` never carries NaN.
      inputData = {};
      for (const { dataKey } of declaredMetrics) {
        const value = parseSignedDecimal(gridValues[dataKey] ?? '');
        if (Number.isFinite(value)) inputData[dataKey] = value;
      }
      jsonError = null;
    } else {
      try {
        inputData = JSON.parse(jsonInput) as Record<string, unknown>;
        jsonError = null;
      } catch {
        jsonError = 'Input must be valid JSON';
        return;
      }
    }
    // A blank value is left out, so the engine applies the declared default.
    const inputParams: Record<string, unknown> = {};
    for (const p of named) {
      const raw = paramValues[p.name] ?? p.default;
      if (raw === '') continue;
      if (p.type === ParameterType.BOOL) inputParams[p.name] = raw === 'true';
      else if (p.type === ParameterType.STRING) inputParams[p.name] = raw;
      else if (Number.isFinite(Number(raw))) inputParams[p.name] = Number(raw);
    }
    // An unsaved run has no stored definition: the engine checks the values against these definitions.
    execute.mutate({
      formulaSource: source,
      inputData,
      inputParams,
      parameters: named.map(toParameterInit),
    });
  }

  function loadTemplate(template: FormulaTemplate) {
    source = template.source;
    parameters = template.parameters.map((p) => ({ ...p }));
    outputs = template.outputs.map((o) => ({ ...o }));
    // Each parameter starts again from its declared default.
    paramValues = {};
    jsonInput = JSON.stringify(template.sampleInput, null, 2);
    jsonError = null;
    execute.reset();
  }

  function save() {
    onSave({
      name: name.trim(),
      description,
      source,
      parameters: named.map(toParameterInit),
      outputs: outputs.filter((o) => o.name.trim()).map(toOutputInit),
      warmupPeriod: Math.max(0, Math.floor(Number(warmupPeriod) || 0)),
      fundamentalInputs: fundamentalInputs.filter((m) => m !== FundamentalMetric.UNSPECIFIED),
    });
  }

  const cell = 'm-0 flex min-w-0 flex-col gap-3 border-0 p-0';
  const aside = 'text-(length:--font-size-meta) text-muted-foreground';
  const headed = 'flex flex-row flex-wrap items-center justify-between gap-2';
</script>

<PageHeader
  title={mode === 'create' ? 'New formula' : name || 'Formula'}
  description={author ? `by ${author}` : undefined}
>
  {#snippet actions()}
    <div class="flex flex-wrap items-center gap-2">
      {#if deleted}
        <Badge class="tone-warning" data-testid="formula-deleted-badge">Deleted</Badge>
      {:else if readOnly}
        <Badge class="tone-info">Read-only · system formula</Badge>
      {/if}
      <Button variant="outline" onclick={() => (showReference = !showReference)}>
        <BookOpen aria-hidden="true" />
        {showReference ? 'Hide reference' : 'Reference'}
      </Button>
      {#if onDelete && !readOnly}
        <Button
          variant="outline"
          disabled={deleting}
          aria-busy={deleting}
          onclick={() => (confirmDelete = true)}
        >
          Delete
        </Button>
      {/if}
      <Button variant="outline" href="/insights/formulas">{readOnly ? 'Back' : 'Cancel'}</Button>
      {#if !readOnly}
        <Button disabled={saving || !name.trim()} aria-busy={saving} onclick={save}>
          {mode === 'create' ? 'Create formula' : 'Save'}
        </Button>
      {/if}
    </div>
  {/snippet}
</PageHeader>

{#if saveError}
  <Alert.Root variant="destructive">
    <Alert.Title>Couldn’t save.</Alert.Title>
    <Alert.Description>{saveError}</Alert.Description>
  </Alert.Root>
{/if}

<Page.Grid>
  <Card.Root>
    <Card.Content>
      <fieldset disabled={readOnly || !ready} class={cell}>
        <Field label="Name">
          {#snippet children(control)}
            <Input
              {...control}
              name="name"
              autocomplete="off"
              placeholder="My RSI variant"
              bind:value={name}
            />
          {/snippet}
        </Field>
        <Field label="Description">
          {#snippet children(control)}
            <Textarea
              {...control}
              placeholder="What it computes and the inputs it expects"
              bind:value={description}
            />
          {/snippet}
        </Field>
        <Field
          label="Warm-up period (bars)"
          hint="Bars this formula needs before its outputs are valid. Used to mark warm-up rows in backtest diagnostics."
        >
          {#snippet children(control)}
            <Input
              {...control}
              name="warmupPeriod"
              inputmode="numeric"
              autocomplete="off"
              placeholder="0"
              bind:value={warmupPeriod}
            />
          {/snippet}
        </Field>
      </fieldset>
    </Card.Content>
  </Card.Root>

  <Card.Root>
    <Card.Header class={headed}>
      <Card.Title level={2}>Parameters</Card.Title>
      <span class={aside}>typed inputs, read via <code class="text-foreground">params</code></span>
    </Card.Header>
    <Card.Content>
      <fieldset disabled={readOnly || !ready} class={cell}>
        <ParameterEditor value={parameters} onChange={(next) => (parameters = next)} />
      </fieldset>
    </Card.Content>
  </Card.Root>

  <Card.Root>
    <Card.Header class={headed}>
      <Card.Title level={2}>Outputs</Card.Title>
      <span class={aside}>
        series in <code class="text-foreground">result</code>, used in rules
      </span>
    </Card.Header>
    <Card.Content>
      <fieldset disabled={readOnly || !ready} class={cell}>
        <OutputEditor value={outputs} onChange={(next) => (outputs = next)} />
      </fieldset>
    </Card.Content>
  </Card.Root>

  <Card.Root>
    <Card.Header class={headed}>
      <Card.Title level={2}>Fundamental inputs</Card.Title>
      <span class={aside}>metrics read via <code class="text-foreground">data</code></span>
    </Card.Header>
    <Card.Content>
      <fieldset disabled={readOnly || !ready} class={cell}>
        <FundamentalInputEditor
          value={fundamentalInputs}
          onChange={(next) => (fundamentalInputs = next)}
        />
      </fieldset>
    </Card.Content>
  </Card.Root>

  <Card.Root class="col-span-full">
    <Card.Header class={headed}>
      <Card.Title level={2}>Formula (Python)</Card.Title>
      <span class={aside}>
        reads <code class="text-foreground">data</code>, assigns
        <code class="text-foreground">result</code>
      </span>
    </Card.Header>
    <Card.Content>
      <FormulaEditor bind:value={source} {readOnly} label="Formula (Python)" />
    </Card.Content>
  </Card.Root>

  <Card.Root>
    <Card.Header class={headed}>
      <Card.Title level={2}>Run</Card.Title>
      {#if !hasFundamentals}
        <Button
          variant="outline"
          class="max-w-full whitespace-normal"
          onclick={() => {
            jsonInput = JSON.stringify(SAMPLE_OHLCV, null, 2);
            jsonError = null;
          }}
        >
          <Sparkles aria-hidden="true" />
          Load sample data
        </Button>
      {/if}
    </Card.Header>
    <Card.Content class="flex flex-col gap-3">
      {#if hasFundamentals}
        <div class="flex flex-col gap-2" data-testid="fundamentals-grid">
          <p class={aside}>
            Fundamentals test data — available as <code class="text-foreground">data</code>
          </p>
          <div class="flex flex-wrap items-end gap-2">
            <Field label="Prefill symbol" class="min-w-0 flex-1 basis-28">
              {#snippet children(control)}
                <Input {...control} autocomplete="off" placeholder="AAPL" bind:value={symbol} />
              {/snippet}
            </Field>
            <Button
              variant="outline"
              disabled={loadingFundamentals || !symbol.trim()}
              aria-busy={loadingFundamentals}
              onclick={loadFundamentals}
            >
              Load<span class="sr-only"> fundamentals</span>
            </Button>
          </div>
          <div class="grid grid-cols-2 gap-2 sm:grid-cols-3">
            {#each declaredMetrics as metric (metric.dataKey)}
              <Field label="{metric.meaning} ({metric.dataKey})">
                {#snippet children(control)}
                  <Input
                    {...control}
                    inputmode="decimal"
                    autocomplete="off"
                    value={gridValues[metric.dataKey] ?? ''}
                    oninput={(event) =>
                      (gridValues = { ...gridValues, [metric.dataKey]: event.currentTarget.value })}
                  />
                {/snippet}
              </Field>
            {/each}
          </div>
          {#if fundamentalsError}
            <Alert.Root variant="destructive">
              <Alert.Description>{fundamentalsError}</Alert.Description>
            </Alert.Root>
          {/if}
        </div>
      {:else}
        <Field label="Input data (JSON) — available as data" error={jsonError ?? undefined}>
          {#snippet children(control)}
            <Textarea
              {...control}
              class="min-h-30 font-mono text-(length:--font-size-secondary)"
              spellcheck={false}
              bind:value={jsonInput}
            />
          {/snippet}
        </Field>
      {/if}

      {#if named.length > 0}
        <p class={aside}>
          Parameters — available as <code class="text-foreground">params</code>
        </p>
        <div class="grid grid-cols-2 gap-2 sm:grid-cols-3">
          {#each named as p (p.name)}
            <Field label={p.name}>
              {#snippet children(control)}
                {#if p.type === ParameterType.BOOL}
                  <NativeSelect
                    {...control}
                    aria-label="run param {p.name}"
                    value={paramValues[p.name] ?? (p.default || 'false')}
                    onchange={(event) =>
                      (paramValues = { ...paramValues, [p.name]: event.currentTarget.value })}
                  >
                    <option value="true">true</option>
                    <option value="false">false</option>
                  </NativeSelect>
                {:else}
                  <Input
                    {...control}
                    aria-label="run param {p.name}"
                    inputmode={p.type === ParameterType.STRING ? undefined : 'decimal'}
                    autocomplete="off"
                    value={paramValues[p.name] ?? p.default}
                    oninput={(event) =>
                      (paramValues = { ...paramValues, [p.name]: event.currentTarget.value })}
                  />
                {/if}
              {/snippet}
            </Field>
          {/each}
        </div>
      {/if}

      <Button
        class="self-start"
        disabled={!ready || execute.isPending}
        aria-busy={execute.isPending}
        onclick={run}
      >
        <Play aria-hidden="true" />
        Run
      </Button>

      {#if execute.error}
        <Alert.Root variant="destructive">
          <Alert.Description>{execute.error.message || 'Execution failed'}</Alert.Description>
        </Alert.Root>
      {/if}
      {#if execute.data && execute.data.parameterErrors.length > 0}
        <ul class="text-(length:--font-size-meta) font-semibold text-destructive">
          {#each execute.data.parameterErrors as refusal (refusal.name)}
            <li><code class="text-foreground">{refusal.name}</code>: {refusal.reason}</li>
          {/each}
        </ul>
      {/if}
      {#if execute.data}<FormulaRunResult result={execute.data} />{/if}
    </Card.Content>
  </Card.Root>

  {#if showReference}
    <FormulaReferencePanel onLoadTemplate={loadTemplate} onClose={() => (showReference = false)} />
  {/if}
</Page.Grid>

{#if onDelete}
  <AlertDialog.Root bind:open={confirmDelete}>
    <AlertDialog.Content>
      <AlertDialog.Header>
        <AlertDialog.Title>Delete formula</AlertDialog.Title>
        <AlertDialog.Description>
          Delete this formula? This cannot be undone.
        </AlertDialog.Description>
      </AlertDialog.Header>
      <AlertDialog.Footer>
        <AlertDialog.Action variant="destructive" disabled={deleting} onclick={onDelete}>
          Confirm
        </AlertDialog.Action>
        <AlertDialog.Cancel disabled={deleting}>Cancel</AlertDialog.Cancel>
      </AlertDialog.Footer>
    </AlertDialog.Content>
  </AlertDialog.Root>
{/if}
