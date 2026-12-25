<script lang="ts">
  import { Input } from '@hom3lab/tenant-kit-ui';
  import type { HTMLInputAttributes } from 'svelte/elements';

  // Free text with suggestions (design 391 §6): the kit's Input and the browser's own list of the best matches.
  let {
    value = $bindable(''),
    options,
    max = 50,
    ...rest
  }: Pick<
    HTMLInputAttributes,
    | 'id'
    | 'name'
    | 'class'
    | 'placeholder'
    | 'disabled'
    | 'aria-label'
    | 'aria-describedby'
    | 'aria-invalid'
    | 'onblur'
    | 'onkeydown'
  > & {
    value?: string;
    /** Every choice; the list offers the first `max` that contain what was typed. */
    options: readonly string[];
    max?: number;
  } = $props();

  const uid = $props.id();
  const matches = $derived.by(() => {
    const typed = value.trim().toUpperCase();
    const found = typed ? options.filter((o) => o.toUpperCase().includes(typed)) : options;
    return found.slice(0, max);
  });
</script>

<Input {...rest} bind:value list="{uid}-list" autocomplete="off" />
<datalist id="{uid}-list">
  {#each matches as option (option)}<option value={option}></option>{/each}
</datalist>
