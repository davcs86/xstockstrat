<script lang="ts">
  import { cn } from '@hom3lab/tenant-kit-ui';

  // The still block that stands where content is loading (the kit has none, and allows no new motion).
  let { class: className }: { class?: string } = $props();
</script>

<div data-slot="skeleton" aria-hidden="true" class={cn('rounded-lg bg-muted', className)}></div>
