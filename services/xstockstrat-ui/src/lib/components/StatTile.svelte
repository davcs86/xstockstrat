<script lang="ts">
  import { cn } from '@hom3lab/tenant-kit-ui';

  // The one stat tile of the platform's summary rows: a small label over a figure, with an optional line under.
  let {
    label,
    value,
    sub,
    tone,
    size = 'lg',
  }: {
    label: string;
    value: string | number;
    sub?: string;
    tone?: 'accent' | 'gain' | 'loss' | 'paper';
    size?: 'lg' | 'md';
  } = $props();

  // A long figure may break after a comma.
  const parts = $derived(typeof value === 'number' ? [String(value)] : value.split(','));
</script>

<div data-slot="stat-tile" class="min-w-0 px-4 py-3">
  <div class="text-(length:--font-size-meta-sm) font-semibold text-muted-foreground">{label}</div>
  <div
    class={cn(
      'mt-1 font-mono font-semibold wrap-anywhere tabular-nums',
      size === 'lg' ? 'text-2xl' : 'text-xl',
      tone === 'accent' && 'text-primary-ink',
      tone === 'gain' && 'text-buy',
      tone === 'loss' && 'text-destructive',
      tone === 'paper' && 'text-paper',
    )}
  >
    {#each parts as part, i (i)}{part}{#if i < parts.length - 1},<wbr />{/if}{/each}
  </div>
  {#if sub}
    <div class="mt-0.5 text-(length:--font-size-meta) text-muted-foreground">{sub}</div>
  {/if}
</div>
