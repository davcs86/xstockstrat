<script lang="ts">
  import type { Snippet } from 'svelte';

  // A page that is driven in the browser: with JavaScript off it shows the kit's one notice and nothing else.
  let { children }: { children: Snippet } = $props();
</script>

<noscript>
  <p
    data-testid="needs-javascript"
    class="mx-auto max-w-100 rounded-(--radius-card-section) border bg-card p-3.5 text-(length:--font-size-body) text-card-foreground"
  >
    This screen needs JavaScript
  </p>
</noscript>
<div class="noscript:hidden">{@render children()}</div>
