<script lang="ts">
  import { onMount } from 'svelte';

  // The server does not know the reader's zone: it renders UTC, and the browser's own format replaces it.
  let { iso }: { iso: string | null } = $props();

  let mounted = $state(false);
  onMount(() => {
    mounted = true;
  });

  const date = $derived.by(() => {
    const parsed = iso ? new Date(iso) : null;
    return parsed && !Number.isNaN(parsed.getTime()) ? parsed : null;
  });
</script>

{#if date}
  <time datetime={date.toISOString()}>
    {mounted ? date.toLocaleString() : `${date.toISOString().slice(0, 16).replace('T', ' ')} UTC`}
  </time>
{:else}
  —
{/if}
