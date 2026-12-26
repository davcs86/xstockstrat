<script lang="ts">
  import { Badge } from '@hom3lab/tenant-kit-ui';
  import type { AccountMode } from '@/lib/tradingMode';

  // The mode of an account or an order. An unknown one never reads as Paper: it draws nothing, or says so
  // where a stored record has none.
  let { mode, sayUnknown = false }: { mode: AccountMode | null; sayUnknown?: boolean } = $props();
</script>

{#if mode}
  <Badge class={mode === 'paper' ? 'tone-paper' : 'tone-buy'}>
    {mode === 'paper' ? 'Paper' : 'Live'}
  </Badge>
{:else if sayUnknown}
  <Badge class="tone-warning">Mode unknown</Badge>
{/if}
