<script lang="ts">
  import { onMount } from 'svelte';
  import './layout.css';
  // After the kit's stylesheet: the build theme's palette overrides the kit's defaults.
  import '@theme-tokens';

  let { children } = $props();

  // Root scope: one worker for every page, sign-in included. Best-effort: a failure never blocks the app.
  onMount(() => {
    if ('serviceWorker' in navigator) navigator.serviceWorker.register('/sw.js').catch(() => {});
  });
</script>

{@render children()}
