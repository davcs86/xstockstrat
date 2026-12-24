<script lang="ts">
  import { cn } from '@hom3lab/tenant-kit-ui';

  // A range drawn by the browser in the app's colour (design 391 §6), with its words before it and its value
  // as text after it. The label is the 44 px target.
  let {
    value = $bindable(0),
    label,
    name = label,
    min = 0,
    max = 100,
    step = 1,
    format = String,
    class: className,
  }: {
    value?: number;
    /** The words before the range. */
    label: string;
    /** Its accessible name, where that is more than the words. */
    name?: string;
    min?: number;
    max?: number;
    step?: number;
    /** The value as it is shown after the range. */
    format?: (value: number) => string;
    class?: string;
  } = $props();
</script>

<label
  data-slot="range-input"
  class={cn(
    'flex min-h-11 flex-wrap items-center gap-x-2 text-(length:--font-size-secondary) text-muted-foreground',
    className,
  )}
>
  {label}
  <input
    type="range"
    class="h-11 min-w-16 flex-1 basis-24 accent-primary"
    aria-label={name}
    {min}
    {max}
    {step}
    bind:value
  />
  <span class="min-w-8 text-right font-mono text-foreground tabular-nums">{format(value)}</span>
</label>
