<script lang="ts">
  import './layout.css';
  // After the kit's stylesheet: the build theme's palette overrides the kit's defaults.
  import '@theme-tokens';

  let { children } = $props();
</script>

{@render children()}
