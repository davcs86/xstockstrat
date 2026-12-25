<script lang="ts">
  import { cn } from '@hom3lab/tenant-kit-ui';

  // A label and its value on one line, as the portfolio summaries list them.
  let {
    label,
    value,
    valueClass = 'text-foreground',
  }: { label: string; value: string; valueClass?: string } = $props();
</script>

<div class="flex justify-between gap-3 text-(length:--font-size-secondary)">
  <span class="text-muted-foreground">{label}</span>
  <span class={cn('font-semibold tabular-nums', valueClass)}>{value}</span>
</div>
