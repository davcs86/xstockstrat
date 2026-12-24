<script lang="ts">
  import { untrack } from 'svelte';
  import {
    Alert,
    Badge,
    Button,
    Card,
    Checkbox,
    Field,
    FormActions,
    Input,
  } from '@hom3lab/tenant-kit-ui';
  import X from '@lucide/svelte/icons/x';
  import {
    StrategyOperation,
    type StrategyDefinition,
  } from '@xstockstrat/proto/analysis/v1/analysis_pb';
  import { TemplateKind } from '@xstockstrat/proto/common/v1/common_pb';
  import { useFormulas } from '@/lib/client/useFormulas';
  import { useManageStrategy } from '@/lib/client/useStrategyDefinitions';
  import { useInstantiateTemplate, useTemplates } from '@/lib/client/useTemplates';
  import { errMessage } from '@/lib/errMessage';
  import { liveOverrides, normalizeOverride, type SectorOverrideDraft } from '@/lib/sectors';
  import { operandRefs, type FormulaOutputsMap } from '@/lib/strategyCatalog';
  import {
    STRATEGY_ID_RE,
    emptyComponent,
    parseDays,
    stepForError,
    type StrategyComponentDraft,
  } from '@/lib/strategyDraft';
  import ComponentEditor from './ComponentEditor.svelte';
  import RuleEditor from './RuleEditor.svelte';
  import RuleSummary from './RuleSummary.svelte';
  import SectorOverridesEditor from './SectorOverridesEditor.svelte';

  // Registers or replaces a strategy in four steps. It has no signal-weight controls; an existing
  // signal_params (the live loop's symbol universe) is sent back untouched.
  let {
    mode,
    initial,
    onSubmitDone,
  }: {
    mode: 'create' | 'edit';
    initial?: StrategyDefinition;
    onSubmitDone?: (id: string) => void;
  } = $props();

  const STEPS = ['Identity', 'Components', 'Rules', 'Review'] as const;
  const seed = untrack(() => initial);

  let step = $state(1);
  // Step 1 shows one of its four fields at a time; Back from step 2 lands on the fourth.
  let identitySubStep = $state<1 | 2 | 3 | 4>(1);
  const manage = useManageStrategy({ meta: { errorHandled: true } });
  const formulasQuery = useFormulas(() => ({ pageSize: 50 }));

  let strategyId = $state(seed?.strategyId ?? '');
  let displayName = $state(seed?.displayName ?? '');
  // Blank when the strategy has none: an unrelated edit must never write 0 over the platform default.
  let cooldownDaysRaw = $state(seed?.cooldownDays !== undefined ? String(seed.cooldownDays) : '');
  let exitCooldownDaysRaw = $state(
    seed?.exitCooldownDays !== undefined ? String(seed.exitCooldownDays) : '',
  );
  let components = $state.raw<StrategyComponentDraft[]>(
    (seed?.components ?? []).map((c) => ({
      refName: c.refName,
      kind: c.kind,
      indicator: c.indicator,
      formulaId: c.formulaId,
      params: { ...c.params },
      fundamentalMetric: c.fundamentalMetric,
    })),
  );
  let entryRule = $state(seed?.entryRule ?? '');
  let exitRule = $state(seed?.exitRule ?? '');
  let deniedSymbols = $state.raw<string[]>((seed?.deniedSymbols ?? []).map((s) => s.toUpperCase()));
  let deniedInput = $state('');
  let signalEligible = $state(seed?.signalEligible ?? false);
  let sectorOverrides = $state.raw<SectorOverrideDraft[]>(
    (seed?.sectorParamOverrides ?? []).map((o) => ({
      componentRef: o.componentRef,
      paramName: o.paramName,
      defaultValue: o.defaultValue,
      bySector: o.bySector.map((sv) => ({ sector: sv.sector, value: sv.value })),
    })),
  );
  // An override whose component or parameter was removed is dropped, not sent dangling.
  const submittedOverrides = $derived(
    liveOverrides(sectorOverrides, components).map(normalizeOverride),
  );

  function addDenied() {
    const symbol = deniedInput.trim().toUpperCase();
    if (symbol && !deniedSymbols.includes(symbol)) deniedSymbols = [...deniedSymbols, symbol];
    deniedInput = '';
  }

  const serverError = $derived(manage.error ? errMessage(manage.error) : null);
  const errorTarget = $derived(serverError ? stepForError(serverError) : null);

  // A formula's declared outputs are rule operands, as a built-in indicator's further series are.
  const operands = $derived.by(() => {
    const formulaOutputs: FormulaOutputsMap = {};
    for (const f of formulasQuery.data?.formulas ?? []) {
      if (f.outputs.length > 0) {
        formulaOutputs[f.formulaId] = f.outputs.map((o) => ({
          name: o.name,
          description: o.description,
        }));
      }
    }
    return operandRefs(components, formulaOutputs);
  });

  const idValid = $derived(STRATEGY_ID_RE.test(strategyId));
  const cooldown = $derived(parseDays(cooldownDaysRaw, 'cooldown days'));
  const exitCooldown = $derived(parseDays(exitCooldownDaysRaw, 'exit cooldown days'));
  const canAdvance = $derived(
    step === 2
      ? components.length >= 1
      : step === 3
        ? entryRule.trim() !== '' && exitRule.trim() !== ''
        : true,
  );
  // Step 1's Next, per sub-screen. An old strategy's id may predate the id rule, so edit never checks it.
  const identityNext = $derived(
    identitySubStep === 1
      ? mode === 'edit' || idValid
      : identitySubStep === 2
        ? displayName.trim() !== ''
        : identitySubStep === 3
          ? cooldown.valid
          : exitCooldown.valid,
  );

  function next() {
    if (step > 1) step += 1;
    else if (identitySubStep === 4) step = 2;
    else identitySubStep = (identitySubStep + 1) as 2 | 3 | 4;
  }
  function back() {
    if (step > 1) step -= 1;
    else if (identitySubStep > 1) identitySubStep = (identitySubStep - 1) as 1 | 2 | 3;
  }

  function submit() {
    manage.mutate(
      {
        operation: mode === 'create' ? StrategyOperation.REGISTER : StrategyOperation.UPDATE,
        // A full replace: the deny list and the overrides are always sent, so an empty one clears.
        definition: {
          strategyId,
          displayName,
          components,
          entryRule,
          exitRule,
          ...(seed?.signalParams !== undefined ? { signalParams: seed.signalParams } : {}),
          ...(cooldown.valid && cooldown.value !== undefined
            ? { cooldownDays: cooldown.value }
            : {}),
          ...(exitCooldown.valid && exitCooldown.value !== undefined
            ? { exitCooldownDays: exitCooldown.value }
            : {}),
          deniedSymbols,
          signalEligible,
          sectorParamOverrides: submittedOverrides,
        },
      },
      { onSuccess: () => onSubmitDone?.(strategyId) },
    );
  }

  // Create only: a strategy template, with its formulas, copied into a strategy of the person's own.
  const templates = useTemplates(() => TemplateKind.STRATEGY);
  const instantiate = useInstantiateTemplate();
  let templateStrategyId = $state('');
  const templateIdValid = $derived(
    templateStrategyId === '' || STRATEGY_ID_RE.test(templateStrategyId),
  );
  const ID_RULE = 'Use lowercase letters, digits, and underscores only.';
  const muted = 'text-(length:--font-size-secondary) text-muted-foreground';
</script>

<div class="flex flex-col gap-4">
  {#if mode === 'create' && step === 1}
    <Card.Root data-testid="start-from-template">
      <Card.Header><Card.Title level={2}>Start from template</Card.Title></Card.Header>
      <Card.Content class="flex flex-col gap-3">
        {#if templates.isLoading}
          <p class={muted}>Loading strategy templates…</p>
        {:else if templates.error}
          <Alert.Root variant="destructive">
            <Alert.Description>Strategy templates unavailable</Alert.Description>
          </Alert.Root>
        {:else if (templates.data ?? []).length === 0}
          <p class={muted}>
            No strategy templates yet. Build the strategy from scratch with the steps below.
          </p>
        {:else}
          <Field
            label="Strategy ID (optional)"
            error={templateIdValid ? undefined : ID_RULE}
            id="template-strategy-id"
          >
            {#snippet children(control)}
              <Input
                {...control}
                autocomplete="off"
                placeholder="Defaults to the template's strategy ID"
                value={templateStrategyId}
                oninput={(event) => (templateStrategyId = event.currentTarget.value.trim())}
              />
            {/snippet}
          </Field>
          <ul class="flex flex-col gap-2">
            {#each templates.data ?? [] as { template } (template.meta?.templateId)}
              {@const templateId = template.meta?.templateId ?? ''}
              {@const name = template.meta?.name || templateId}
              <li class="flex flex-wrap items-center justify-between gap-3">
                <div class="min-w-0 text-(length:--font-size-secondary)">
                  <p class="font-semibold wrap-anywhere">{name}</p>
                  {#if template.meta?.description}
                    <p class="text-(length:--font-size-meta) text-muted-foreground">
                      {template.meta.description}
                    </p>
                  {/if}
                </div>
                <Button
                  type="button"
                  variant="outline"
                  disabled={!templateIdValid || instantiate.isPending}
                  onclick={() =>
                    instantiate.mutate(
                      { kind: TemplateKind.STRATEGY, templateId, strategyId: templateStrategyId },
                      { onSuccess: (id) => onSubmitDone?.(id) },
                    )}
                >
                  Use template<span class="sr-only"> {name}</span>
                </Button>
              </li>
            {/each}
          </ul>
        {/if}
        {#if instantiate.error}
          <Alert.Root variant="destructive">
            <Alert.Description>{errMessage(instantiate.error)}</Alert.Description>
          </Alert.Root>
        {/if}
      </Card.Content>
    </Card.Root>
  {/if}

  <ol aria-label="Step {step} of {STEPS.length}" class="flex flex-wrap gap-2">
    {#each STEPS as label, i (label)}
      <li>
        <Badge
          aria-current={i + 1 === step ? 'step' : undefined}
          class={i + 1 === step
            ? '[--badge-tone:var(--foreground)]'
            : i + 1 > step
              ? 'opacity-60'
              : undefined}
        >
          {i + 1}. {label}
        </Badge>
      </li>
    {/each}
  </ol>

  <Card.Root>
    <Card.Header>
      <Card.Title level={2}>Step {step} — {STEPS[step - 1]}</Card.Title>
    </Card.Header>
    <Card.Content>
      <!-- Enter in a field of step 1 is Next; nothing here is ever a native submit. -->
      <form
        novalidate
        class="flex flex-col gap-4"
        onsubmit={(event) => {
          event.preventDefault();
          if (step === 1 && identityNext) next();
        }}
      >
        {#if step === 1 && identitySubStep === 1}
          <Field
            label="Strategy ID"
            error={mode === 'create' && !idValid && strategyId !== '' ? ID_RULE : undefined}
          >
            {#snippet children(control)}
              <Input
                {...control}
                autocomplete="off"
                disabled={mode === 'edit'}
                placeholder="e.g. sma_crossover"
                bind:value={strategyId}
              />
            {/snippet}
          </Field>
        {:else if step === 1 && identitySubStep === 2}
          <Field label="Display name">
            {#snippet children(control)}
              <Input
                {...control}
                autocomplete="off"
                placeholder="SMA Crossover"
                bind:value={displayName}
              />
            {/snippet}
          </Field>
        {:else if step === 1 && identitySubStep === 3}
          <Field
            label="Re-entry cooldown (days)"
            error={cooldown.valid ? undefined : cooldown.error}
          >
            {#snippet children(control)}
              <Input
                {...control}
                inputmode="numeric"
                autocomplete="off"
                placeholder="31 (default)"
                bind:value={cooldownDaysRaw}
              />
            {/snippet}
          </Field>
        {:else if step === 1}
          <Field
            label="Exit cooldown (days)"
            error={exitCooldown.valid ? undefined : exitCooldown.error}
          >
            {#snippet children(control)}
              <Input
                {...control}
                inputmode="numeric"
                autocomplete="off"
                placeholder="0 (default)"
                bind:value={exitCooldownDaysRaw}
              />
            {/snippet}
          </Field>
          <Field label="Denied symbols (entry-only — held positions still exit)">
            {#snippet children(control)}
              <div class="flex gap-2">
                <Input
                  {...control}
                  autocomplete="off"
                  placeholder="e.g. TSLA"
                  data-testid="denied-input"
                  bind:value={deniedInput}
                  onkeydown={(event) => {
                    if (event.key !== 'Enter') return;
                    event.preventDefault();
                    addDenied();
                  }}
                />
                <Button
                  type="button"
                  variant="outline"
                  data-testid="denied-add"
                  onclick={addDenied}
                >
                  Add
                </Button>
              </div>
            {/snippet}
          </Field>
          <ul class="flex flex-wrap gap-2 empty:hidden" data-testid="denied-chips">
            {#each deniedSymbols as symbol (symbol)}
              <li
                data-testid="denied-chip-{symbol}"
                class="flex items-center gap-1 rounded-(--radius-compact) border pl-3 font-mono text-(length:--font-size-secondary)"
              >
                {symbol}
                <Button
                  type="button"
                  variant="ghost"
                  size="icon"
                  aria-label="Remove {symbol}"
                  title="Remove {symbol}"
                  onclick={() => (deniedSymbols = deniedSymbols.filter((s) => s !== symbol))}
                >
                  <X aria-hidden="true" />
                </Button>
              </li>
            {/each}
          </ul>
          <Checkbox data-testid="signal-eligible-toggle" bind:checked={signalEligible}>
            Signal-eligible (join platform-wide signals in the live universe)
          </Checkbox>
        {:else if step === 2}
          {#each components as component, i (i)}
            <ComponentEditor
              value={component}
              onChange={(nextValue) =>
                (components = components.map((c, j) => (j === i ? nextValue : c)))}
              onRemove={() => (components = components.filter((_, j) => j !== i))}
            />
          {/each}
          <Button
            type="button"
            variant="outline"
            class="self-start"
            onclick={() => (components = [...components, emptyComponent()])}
          >
            Add component
          </Button>
          {#if components.length === 0}
            <p class={muted}>At least one component is required.</p>
          {/if}
          <SectorOverridesEditor
            {components}
            value={sectorOverrides}
            onChange={(nextValue) => (sectorOverrides = nextValue)}
          />
        {:else if step === 3}
          <RuleEditor
            label="Entry rule"
            value={entryRule}
            onChange={(json) => (entryRule = json)}
            {operands}
          />
          <RuleEditor
            label="Exit rule"
            value={exitRule}
            onChange={(json) => (exitRule = json)}
            {operands}
          />
        {:else}
          <div class="flex flex-col gap-3 text-(length:--font-size-secondary)">
            <div><span class="text-muted-foreground">Strategy ID:</span> {strategyId}</div>
            <div><span class="text-muted-foreground">Display name:</span> {displayName}</div>
            <div>
              <span class="text-muted-foreground">Components:</span>
              {components.length}
              <ul class="ml-4 list-disc text-(length:--font-size-meta) text-muted-foreground">
                {#each components as c, i (i)}
                  <li>{c.refName || '(unnamed)'} — {c.formulaId || c.indicator || '(none)'}</li>
                {/each}
              </ul>
            </div>
            {#if submittedOverrides.length > 0}
              <div data-testid="review-sector-overrides">
                <span class="text-muted-foreground">Per-sector overrides:</span>
                {submittedOverrides.length}
                <ul class="ml-4 list-disc text-(length:--font-size-meta) text-muted-foreground">
                  {#each submittedOverrides as o (`${o.componentRef}.${o.paramName}`)}
                    <li>
                      {o.componentRef}.{o.paramName} — default {o.defaultValue},
                      {o.bySector.length} sector value(s)
                    </li>
                  {/each}
                </ul>
              </div>
            {/if}
            <RuleSummary label="Entry rule" value={entryRule} />
            <RuleSummary label="Exit rule" value={exitRule} />
            {#if serverError && errorTarget}
              <Alert.Root variant="destructive">
                <Alert.Description>{serverError}</Alert.Description>
                <Button
                  type="button"
                  variant="outline"
                  class="mt-3"
                  onclick={() => {
                    step = errorTarget.step;
                    if (errorTarget.step === 1) identitySubStep = errorTarget.identitySubStep ?? 1;
                  }}
                >
                  Go to Step {errorTarget.step}
                </Button>
              </Alert.Root>
            {/if}
          </div>
        {/if}

        <FormActions>
          {#if step < 4}
            <Button
              type={step === 1 ? 'submit' : 'button'}
              disabled={step === 1 ? !identityNext : !canAdvance}
              onclick={step === 1 ? undefined : next}
            >
              Next
            </Button>
          {:else}
            <Button
              type="button"
              disabled={manage.isPending}
              aria-busy={manage.isPending}
              onclick={submit}
            >
              {mode === 'create' ? 'Create Strategy' : 'Save Changes'}
            </Button>
          {/if}
          <Button
            type="button"
            variant="outline"
            disabled={step === 1 && identitySubStep === 1}
            onclick={back}
          >
            Back
          </Button>
        </FormActions>
      </form>
    </Card.Content>
  </Card.Root>
</div>
