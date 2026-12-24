<script lang="ts" module>
  /** A row's own callbacks, bound to its index. `move` is absent when the list has no order to change. */
  export type RepeatableRowCtx<T> = {
    update: (patch: Partial<T>) => void;
    remove: () => void;
    move?: (dir: -1 | 1) => void;
  };
</script>

<script lang="ts" generics="T extends object">
  import type { Snippet } from 'svelte';
  import { Button } from '@hom3lab/tenant-kit-ui';
  import Plus from '@lucide/svelte/icons/plus';

  // The rows of an edited list and its Add button. It holds no state: the caller's `listEditor` does.
  let {
    items,
    onAdd,
    addLabel,
    onUpdate,
    onRemove,
    onMove,
    row,
  }: {
    items: T[];
    onAdd: () => void;
    addLabel: string;
    onUpdate: (index: number, patch: Partial<T>) => void;
    onRemove: (index: number) => void;
    onMove?: (index: number, dir: -1 | 1) => void;
    row: Snippet<[T, number, RepeatableRowCtx<T>]>;
  } = $props();
</script>

{#each items as item, i (i)}
  {@render row(item, i, {
    update: (patch) => onUpdate(i, patch),
    remove: () => onRemove(i),
    move: onMove ? (dir) => onMove(i, dir) : undefined,
  })}
{/each}
<Button
  type="button"
  variant="outline"
  class="max-w-full self-start whitespace-normal"
  onclick={onAdd}
>
  <Plus aria-hidden="true" />
  {addLabel}
</Button>
