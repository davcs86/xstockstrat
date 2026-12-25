<script lang="ts" module>
  /** A column of a `DataTable`. */
  export type Column<T> = {
    key: string;
    header: string;
    /** Makes the header a sort button: a tap sorts, a second reverses, a third restores the given order. */
    sort?: (a: T, b: T) => number;
    /** The cell's text, for a column the table's `cell` snippet does not draw itself. */
    value?: (row: T) => string;
    /** Numbers: right-aligned, tabular figures, and sorted largest first on the first tap. */
    numeric?: boolean;
  };
</script>

<script lang="ts" generics="T">
  import type { Snippet } from 'svelte';
  import type { HTMLAttributes } from 'svelte/elements';
  import { Button, Table, cn } from '@hom3lab/tenant-kit-ui';
  import ArrowDown from '@lucide/svelte/icons/arrow-down';
  import ArrowUp from '@lucide/svelte/icons/arrow-up';
  import ArrowUpDown from '@lucide/svelte/icons/arrow-up-down';

  // The UI's one table of records (design 391 §6), of the kit's Table parts. A row that leads somewhere has a
  // link, or a button, in its first cell (drawn by `cell`); the row itself is never the control.
  let {
    label,
    columns,
    rows,
    key,
    cell,
    pageSize = 0,
    empty = 'No results.',
    newer = 'Newer',
    older = 'Older',
    rowAttrs,
  }: {
    /** Names the table's scrolling region. */
    label: string;
    columns: Column<T>[];
    rows: T[];
    key: (row: T) => string;
    /** Draws a cell; for a column it has nothing of its own for, it renders `column.value?.(row)`. */
    cell?: Snippet<[T, Column<T>]>;
    /** Rows a page; 0 shows them all. */
    pageSize?: number;
    empty?: string;
    /** The paging words: a list that is not by time passes its own ("Previous", "Next"). */
    newer?: string;
    older?: string;
    rowAttrs?: (row: T) => HTMLAttributes<HTMLTableRowElement> & Record<`data-${string}`, unknown>;
  } = $props();

  let sorted = $state<{ key: string; descending: boolean } | null>(null);
  let pageIndex = $state(0);

  const ordered = $derived.by(() => {
    const by = sorted && columns.find((column) => column.key === sorted?.key)?.sort;
    if (!sorted || !by) return rows;
    const direction = sorted.descending ? -1 : 1;
    return [...rows].sort((a, b) => direction * by(a, b));
  });
  const pages = $derived(pageSize > 0 ? Math.max(1, Math.ceil(ordered.length / pageSize)) : 1);
  const at = $derived(Math.min(pageIndex, pages - 1));
  const shown = $derived(
    pageSize > 0 ? ordered.slice(at * pageSize, (at + 1) * pageSize) : ordered,
  );

  function sortBy(column: Column<T>) {
    const first = Boolean(column.numeric);
    sorted =
      sorted?.key !== column.key
        ? { key: column.key, descending: first }
        : sorted.descending === first
          ? { key: column.key, descending: !first }
          : null;
    pageIndex = 0;
  }

  const ariaSort = (column: Column<T>) =>
    !column.sort
      ? undefined
      : sorted?.key !== column.key
        ? 'none'
        : sorted.descending
          ? 'descending'
          : 'ascending';
</script>

<div data-slot="data-table" class="flex min-w-0 flex-col gap-2">
  <Table.Root {label}>
    <Table.Header>
      <Table.Row>
        {#each columns as column (column.key)}
          <Table.Head aria-sort={ariaSort(column)} class={cn(column.numeric && 'text-right')}>
            {#if column.sort}
              <button
                type="button"
                class={cn(
                  'inline-flex min-h-11 min-w-11 items-center gap-1 font-semibold',
                  column.numeric && 'flex-row-reverse',
                )}
                onclick={() => sortBy(column)}
              >
                {column.header}
                {#if sorted?.key !== column.key}
                  <ArrowUpDown aria-hidden="true" class="size-3.5 text-muted-foreground" />
                {:else if sorted.descending}
                  <ArrowDown aria-hidden="true" class="size-3.5" />
                {:else}
                  <ArrowUp aria-hidden="true" class="size-3.5" />
                {/if}
              </button>
            {:else}
              {column.header}
            {/if}
          </Table.Head>
        {/each}
      </Table.Row>
    </Table.Header>
    <Table.Body>
      {#each shown as row (key(row))}
        <Table.Row {...rowAttrs?.(row)}>
          {#each columns as column (column.key)}
            <Table.Cell class={cn(column.numeric && 'text-right tabular-nums')}>
              {#if cell}{@render cell(row, column)}{:else}{column.value?.(row)}{/if}
            </Table.Cell>
          {/each}
        </Table.Row>
      {:else}
        <Table.Row>
          <Table.Cell colspan={columns.length} class="h-24 text-center text-muted-foreground">
            {empty}
          </Table.Cell>
        </Table.Row>
      {/each}
    </Table.Body>
  </Table.Root>
  {#if pages > 1}
    <div class="flex items-center justify-end gap-2">
      <Button variant="ghost" disabled={at === 0} onclick={() => (pageIndex = at - 1)}>
        {newer}
      </Button>
      <Button variant="ghost" disabled={at >= pages - 1} onclick={() => (pageIndex = at + 1)}>
        {older}
      </Button>
    </div>
  {/if}
</div>
