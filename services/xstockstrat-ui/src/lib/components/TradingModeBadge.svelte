<script lang="ts">
  import { Badge } from '@hom3lab/tenant-kit-ui';
  import type { EnvironmentMode } from '@/lib/tradingMode';

  // The deployment's fixed mode. Nothing is drawn while it is unknown: it never says Paper by default.
  let { mode }: { mode: EnvironmentMode | null } = $props();
</script>

{#if mode}
  <Badge
    class={mode === 'paper' ? 'tone-paper' : 'tone-buy'}
    title="This environment routes all orders to the {mode} broker. The mode is fixed and cannot be switched."
  >
    {mode === 'paper' ? 'Paper' : 'Live'}
  </Badge>
{/if}
