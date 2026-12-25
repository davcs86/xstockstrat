<script lang="ts" module>
  export type ToolbarFilter = {
    value: string;
    onValueChange: (value: string) => void;
    options: { value: string; label: string }[];
    ariaLabel: string;
  };
</script>

<script lang="ts">
  import { Button, Input, NativeSelect } from '@hom3lab/tenant-kit-ui';

  // The filter controls of a list: only the controls; the caller owns the card around them.
  let {
    search,
    filters,
    dateRange,
    onClear,
  }: {
    search?: { value: string; onChange: (value: string) => void; label: string };
    filters: ToolbarFilter[];
    dateRange?: {
      from: string;
      to: string;
      onFromChange: (value: string) => void;
      onToChange: (value: string) => void;
    };
    /** Draws "Clear filters" after the controls; without it the caller draws its own. */
    onClear?: () => void;
  } = $props();
</script>

<div class="flex flex-wrap items-center gap-2">
  {#if search}
    <Input
      class="min-w-40 flex-1"
      type="search"
      aria-label={search.label}
      placeholder={search.label}
      value={search.value}
      oninput={(event) => search.onChange(event.currentTarget.value)}
    />
  {/if}
  {#each filters as filter (filter.ariaLabel)}
    <NativeSelect
      aria-label={filter.ariaLabel}
      value={filter.value}
      onchange={(event) => filter.onValueChange(event.currentTarget.value)}
    >
      {#each filter.options as option (option.value)}
        <option value={option.value}>{option.label}</option>
      {/each}
    </NativeSelect>
  {/each}
  {#if dateRange}
    <Input
      class="w-auto"
      type="date"
      aria-label="Filter from date"
      value={dateRange.from}
      onchange={(event) => dateRange.onFromChange(event.currentTarget.value)}
    />
    <Input
      class="w-auto"
      type="date"
      aria-label="Filter to date"
      value={dateRange.to}
      onchange={(event) => dateRange.onToChange(event.currentTarget.value)}
    />
  {/if}
  {#if onClear}
    <Button variant="outline" class="ml-auto" onclick={onClear}>Clear filters</Button>
  {/if}
</div>
