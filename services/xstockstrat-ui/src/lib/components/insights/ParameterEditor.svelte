<script lang="ts">
  import { Button, Checkbox, Field, Input, NativeSelect } from '@hom3lab/tenant-kit-ui';
  import ArrowDown from '@lucide/svelte/icons/arrow-down';
  import ArrowUp from '@lucide/svelte/icons/arrow-up';
  import X from '@lucide/svelte/icons/x';
  import type { ParameterType } from '@xstockstrat/proto/indicators/v1/indicators_pb';
  import { listEditor } from '@/lib/client/listEditor.svelte';
  import RepeatableRowList from '@/lib/components/RepeatableRowList.svelte';
  import {
    PARAMETER_TYPE_OPTIONS,
    emptyParameter,
    isNumericType,
    type ParameterDraft,
  } from '@/lib/formulaParameters';

  // A formula's typed parameter definitions: added, edited, moved and removed. Only a numeric type has a
  // minimum and a maximum.
  let { value, onChange }: { value: ParameterDraft[]; onChange: (next: ParameterDraft[]) => void } =
    $props();

  const list = listEditor(
    () => value,
    (next) => onChange(next),
    emptyParameter,
  );
</script>

<div class="flex flex-col gap-3">
  {#if value.length === 0}
    <p class="text-(length:--font-size-meta) text-muted-foreground">
      No parameters. Add typed inputs read inside the formula via
      <code class="text-foreground">params["name"]</code>.
    </p>
  {/if}
  <RepeatableRowList
    items={value}
    onAdd={list.add}
    addLabel="Add parameter"
    onUpdate={list.update}
    onRemove={list.remove}
    onMove={list.move}
  >
    {#snippet row(parameter, i, ctx)}
      <div class="flex flex-col gap-2 rounded-(--radius-card-item) border p-3">
        <div class="flex flex-wrap items-center gap-2">
          <Input
            class="min-w-0 flex-1 basis-40"
            aria-label="parameter name {i}"
            placeholder="name (e.g. period)"
            autocomplete="off"
            value={parameter.name}
            oninput={(event) => ctx.update({ name: event.currentTarget.value })}
          />
          <NativeSelect
            aria-label="parameter type {i}"
            value={String(parameter.type)}
            onchange={(event) =>
              ctx.update({ type: Number(event.currentTarget.value) as ParameterType })}
          >
            {#each PARAMETER_TYPE_OPTIONS as option (option.value)}
              <option value={String(option.value)}>{option.label}</option>
            {/each}
          </NativeSelect>
          <Button
            type="button"
            variant="ghost"
            size="icon"
            aria-label="move parameter up {i}"
            title="Move up"
            disabled={i === 0}
            onclick={() => ctx.move?.(-1)}
          >
            <ArrowUp aria-hidden="true" />
          </Button>
          <Button
            type="button"
            variant="ghost"
            size="icon"
            aria-label="move parameter down {i}"
            title="Move down"
            disabled={i === value.length - 1}
            onclick={() => ctx.move?.(1)}
          >
            <ArrowDown aria-hidden="true" />
          </Button>
          <Button
            type="button"
            variant="ghost"
            size="icon"
            aria-label="remove parameter {i}"
            title="Remove"
            onclick={ctx.remove}
          >
            <X aria-hidden="true" />
          </Button>
        </div>
        <div class="grid grid-cols-2 items-end gap-2 sm:grid-cols-4">
          <Field label="Default">
            {#snippet children(control)}
              <Input
                {...control}
                aria-label="parameter default {i}"
                autocomplete="off"
                value={parameter.default}
                oninput={(event) => ctx.update({ default: event.currentTarget.value })}
              />
            {/snippet}
          </Field>
          {#if isNumericType(parameter.type)}
            <Field label="Min">
              {#snippet children(control)}
                <Input
                  {...control}
                  aria-label="parameter min {i}"
                  inputmode="decimal"
                  autocomplete="off"
                  value={parameter.min}
                  oninput={(event) => ctx.update({ min: event.currentTarget.value })}
                />
              {/snippet}
            </Field>
            <Field label="Max">
              {#snippet children(control)}
                <Input
                  {...control}
                  aria-label="parameter max {i}"
                  inputmode="decimal"
                  autocomplete="off"
                  value={parameter.max}
                  oninput={(event) => ctx.update({ max: event.currentTarget.value })}
                />
              {/snippet}
            </Field>
          {/if}
          <Checkbox
            aria-label="parameter required {i}"
            checked={parameter.required}
            onchange={(event) => ctx.update({ required: event.currentTarget.checked })}
          >
            Required
          </Checkbox>
        </div>
        <Input
          aria-label="parameter description {i}"
          placeholder="description"
          autocomplete="off"
          value={parameter.description}
          oninput={(event) => ctx.update({ description: event.currentTarget.value })}
        />
      </div>
    {/snippet}
  </RepeatableRowList>
</div>
