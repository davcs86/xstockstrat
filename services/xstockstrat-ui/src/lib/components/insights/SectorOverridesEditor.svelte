<script lang="ts">
  import { Button, NativeSelect } from '@hom3lab/tenant-kit-ui';
  import type { Sector } from '@xstockstrat/proto/common/v1/common_pb';
  import { OVERRIDABLE_SECTORS, SECTOR_LABEL, type SectorOverrideDraft } from '@/lib/sectors';
  import type { StrategyComponentDraft } from '@/lib/strategyDraft';
  import NumberInput from './NumberInput.svelte';

  // A component parameter's values by sector: a default every unclassified symbol uses, and a value per
  // sector, resolved by the symbol's sector at each bar.
  let {
    components,
    value,
    onChange,
  }: {
    components: StrategyComponentDraft[];
    value: SectorOverrideDraft[];
    onChange: (next: SectorOverrideDraft[]) => void;
  } = $props();

  const withParams = $derived(
    components.filter((c) => c.refName && Object.keys(c.params).length > 0),
  );
  const update = (i: number, next: SectorOverrideDraft) =>
    onChange(value.map((o, j) => (j === i ? next : o)));

  function chooseComponent(i: number, o: SectorOverrideDraft, ref: string) {
    const component = withParams.find((c) => c.refName === ref);
    const first = component ? Object.keys(component.params)[0] : '';
    update(i, {
      ...o,
      componentRef: ref,
      paramName: first,
      defaultValue: component && first ? component.params[first] : 0,
    });
  }
</script>

<div
  class="flex flex-col gap-3 rounded-(--radius-card-item) border p-3"
  data-testid="sector-overrides"
>
  <div>
    <p class="text-(length:--font-size-secondary) font-semibold">Per-sector parameter overrides</p>
    <p class="text-(length:--font-size-meta) text-muted-foreground">
      Optional. Override a component parameter by the symbol’s sector; unclassified symbols use the
      default.
    </p>
  </div>
  {#each value as o, i (i)}
    {@const component = withParams.find((c) => c.refName === o.componentRef)}
    {@const used = new Set(o.bySector.map((sv) => sv.sector))}
    {@const label = `override ${i + 1}`}
    <div
      class="flex flex-col gap-2 rounded-(--radius-card-item) bg-muted p-2"
      data-testid="sector-override"
    >
      <div class="grid grid-cols-1 gap-2 sm:grid-cols-3">
        <NativeSelect
          aria-label="{label} component"
          value={o.componentRef}
          onchange={(event) => chooseComponent(i, o, event.currentTarget.value)}
        >
          <option value="" disabled>Component</option>
          {#each withParams as c (c.refName)}
            <option value={c.refName}>{c.refName}</option>
          {/each}
        </NativeSelect>
        <NativeSelect
          aria-label="{label} parameter"
          disabled={!component}
          value={o.paramName}
          onchange={(event) => {
            const paramName = event.currentTarget.value;
            update(i, {
              ...o,
              paramName,
              defaultValue: component?.params[paramName] ?? o.defaultValue,
            });
          }}
        >
          <option value="" disabled>Parameter</option>
          {#each component ? Object.keys(component.params) : [] as key (key)}
            <option value={key}>{key}</option>
          {/each}
        </NativeSelect>
        <NumberInput
          aria-label="{label} default value"
          value={o.defaultValue}
          onChange={(defaultValue) => update(i, { ...o, defaultValue })}
        />
      </div>
      {#each o.bySector as sv, k (k)}
        <div class="flex flex-wrap items-center gap-2">
          <NativeSelect
            aria-label="{label} sector {k + 1}"
            value={String(sv.sector)}
            onchange={(event) =>
              update(i, {
                ...o,
                bySector: o.bySector.map((x, m) =>
                  m === k ? { ...x, sector: Number(event.currentTarget.value) as Sector } : x,
                ),
              })}
          >
            {#each OVERRIDABLE_SECTORS.filter((s) => s === sv.sector || !used.has(s)) as sector (sector)}
              <option value={String(sector)}>{SECTOR_LABEL[sector]}</option>
            {/each}
          </NativeSelect>
          <NumberInput
            aria-label="{label} {SECTOR_LABEL[sv.sector]} value"
            value={sv.value}
            onChange={(next) =>
              update(i, {
                ...o,
                bySector: o.bySector.map((x, m) => (m === k ? { ...x, value: next } : x)),
              })}
          />
          <Button
            type="button"
            variant="outline"
            onclick={() => update(i, { ...o, bySector: o.bySector.filter((_, m) => m !== k) })}
          >
            Remove<span class="sr-only"> {SECTOR_LABEL[sv.sector]} from {label}</span>
          </Button>
        </div>
      {/each}
      <div class="flex flex-wrap gap-2">
        <Button
          type="button"
          variant="outline"
          disabled={used.size >= OVERRIDABLE_SECTORS.length}
          onclick={() => {
            const next = OVERRIDABLE_SECTORS.find((s) => !used.has(s));
            if (next === undefined) return;
            update(i, { ...o, bySector: [...o.bySector, { sector: next, value: o.defaultValue }] });
          }}
        >
          Add sector
        </Button>
        <Button
          type="button"
          variant="outline"
          class="max-w-full whitespace-normal"
          onclick={() => onChange(value.filter((_, j) => j !== i))}
        >
          Remove override<span class="sr-only"> {i + 1}</span>
        </Button>
      </div>
    </div>
  {/each}
  <Button
    type="button"
    variant="outline"
    class="max-w-full self-start whitespace-normal"
    disabled={withParams.length === 0}
    onclick={() =>
      onChange([...value, { componentRef: '', paramName: '', defaultValue: 0, bySector: [] }])}
  >
    Add sector override
  </Button>
</div>
