<script lang="ts">
  import { Alert } from '@hom3lab/tenant-kit-ui';
  import type { UnservableReason } from '@xstockstrat/proto/common/v1/common_pb';
  import { UNSERVABLE_REASON } from '@/lib/opportunityShared';

  // The symbols a watchlist write refused, each with its reason; nothing when it refused none.
  let { refused }: { refused: { symbol: string; reason: UnservableReason }[] } = $props();
</script>

{#if refused.length > 0}
  <Alert.Root data-testid="watchlist-refused-notice">
    <Alert.Title>Not added:</Alert.Title>
    <Alert.Description>
      <ul class="list-disc pl-5">
        {#each refused as r (r.symbol)}
          <li><span class="font-semibold">{r.symbol}</span> — {UNSERVABLE_REASON[r.reason]}</li>
        {/each}
      </ul>
      <p>A new or mistyped ticker is refused until the asset list refreshes (up to 24h).</p>
    </Alert.Description>
  </Alert.Root>
{/if}
