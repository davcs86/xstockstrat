<script lang="ts">
  import { untrack } from 'svelte';
  import { Button, NativeSelect, Tabs, Textarea } from '@hom3lab/tenant-kit-ui';
  import { listEditor } from '@/lib/client/listEditor.svelte';
  import RepeatableRowList from '@/lib/components/RepeatableRowList.svelte';
  import SuggestInput from '@/lib/components/SuggestInput.svelte';
  import { parseRuleTree, type Condition, type RuleTree } from '@/lib/ruleSummary';
  import { RULE_FUNCTIONS, type OperandRef, type RuleFn } from '@/lib/strategyCatalog';
  import { serializeRule } from '@/lib/strategyDraft';

  // An entry or exit rule as its JSON string: a visual builder over a flat condition tree, or the JSON itself.
  let {
    value,
    onChange,
    label,
    operands,
  }: {
    value: string;
    onChange: (json: string) => void;
    label: string;
    /** One per component, and one per further output series of it (`bb.upper`). */
    operands: OperandRef[];
  } = $props();

  type Mode = 'visual' | 'json';
  let mode = $state<Mode>('visual');
  let parseError = $state<string | null>(null);
  // The builder edits this model; every edit is serialized to `onChange`.
  let tree = $state.raw<RuleTree>(
    untrack(() => parseRuleTree(value)) ?? { op: 'AND', conditions: [] },
  );

  const refNames = $derived(operands.map((o) => o.value));
  const refOptions = $derived(refNames.filter((name) => name.trim() !== ''));

  function updateTree(next: RuleTree) {
    tree = next;
    onChange(serializeRule(next, refNames));
  }

  const conditions = listEditor<Condition>(
    () => tree.conditions,
    (next) => updateTree({ ...tree, conditions: next }),
    () => ({ lhs: '', fn: '>', rhs: '' }),
  );

  function switchTo(next: string) {
    if (next === mode) return;
    if (next === 'visual') {
      const parsed = parseRuleTree(value);
      if (parsed === null) {
        parseError =
          'Current JSON is not a simple condition tree. Edit it in JSON mode, or clear it to use the visual builder.';
        return;
      }
      tree = parsed;
    } else {
      onChange(serializeRule(tree, refNames));
    }
    parseError = null;
    mode = next as Mode;
  }
</script>

<div class="flex flex-col gap-2" data-testid="rule-editor">
  <p class="text-(length:--font-size-secondary) font-semibold">{label}</p>
  {#if parseError}
    <p class="text-(length:--font-size-meta) font-semibold text-destructive">{parseError}</p>
  {/if}
  <Tabs.Root bind:value={() => mode, switchTo}>
    <Tabs.List aria-label="{label} editor">
      <Tabs.Trigger value="visual">Visual</Tabs.Trigger>
      <Tabs.Trigger value="json">JSON</Tabs.Trigger>
    </Tabs.List>
    <Tabs.Content value="visual">
      <div class="flex flex-col gap-2 rounded-(--radius-card-item) border p-3">
        <div class="flex flex-wrap items-center gap-2 text-(length:--font-size-secondary)">
          <span class="text-muted-foreground">Match</span>
          <NativeSelect
            aria-label="match mode"
            value={tree.op}
            onchange={(event) =>
              updateTree({ ...tree, op: event.currentTarget.value as 'AND' | 'OR' })}
          >
            <option value="AND">ALL (and)</option>
            <option value="OR">ANY (or)</option>
          </NativeSelect>
          <span class="text-muted-foreground">of:</span>
        </div>
        {#if refOptions.length === 0}
          <p class="text-(length:--font-size-meta) text-muted-foreground">
            Add at least one component in Step 2 to reference it here.
          </p>
        {/if}
        <RepeatableRowList
          items={tree.conditions}
          onAdd={conditions.add}
          addLabel="Add condition"
          onUpdate={conditions.update}
          onRemove={conditions.remove}
        >
          {#snippet row(condition, i, ctx)}
            <div class="flex flex-wrap items-center gap-2" data-testid="rule-condition">
              <SuggestInput
                class="min-w-0 flex-1 basis-32"
                aria-label="left operand"
                placeholder="component"
                options={refOptions}
                bind:value={() => condition.lhs, (lhs) => ctx.update({ lhs })}
              />
              <NativeSelect
                aria-label="comparator"
                value={condition.fn}
                onchange={(event) => ctx.update({ fn: event.currentTarget.value as RuleFn })}
              >
                {#each RULE_FUNCTIONS as option (option.fn)}
                  <option value={option.fn}>{option.label}</option>
                {/each}
              </NativeSelect>
              <SuggestInput
                class="min-w-0 flex-1 basis-32"
                aria-label="right operand"
                placeholder="component or number"
                options={refOptions}
                bind:value={() => condition.rhs, (rhs) => ctx.update({ rhs })}
              />
              <Button type="button" variant="outline" onclick={ctx.remove}>
                Remove<span class="sr-only"> condition {i + 1}</span>
              </Button>
            </div>
          {/snippet}
        </RepeatableRowList>
      </div>
    </Tabs.Content>
    <Tabs.Content value="json">
      <Textarea
        aria-label="{label} JSON"
        class="min-h-36 font-mono"
        placeholder={'{ "op": "AND", "conditions": [ { "fn": ">", "lhs": "sma_fast", "rhs": "sma_slow" } ] }'}
        {value}
        oninput={(event) => onChange(event.currentTarget.value)}
      />
    </Tabs.Content>
  </Tabs.Root>
</div>
