<script lang="ts">
  import { page } from '$app/state';
  import { APP_NAME } from '@/lib/app';
  import SymbolView from '@/lib/components/trader/symbol/SymbolView.svelte';

  const symbol = $derived((page.params.symbol ?? '').toUpperCase());
</script>

<svelte:head><title>{symbol} · {APP_NAME}</title></svelte:head>

<!-- Another symbol is another page: nothing a person chose for one carries over to the next. -->
{#key symbol}
  <SymbolView {symbol} seedStrategy={page.url.searchParams.get('strategy') ?? ''} />
{/key}
