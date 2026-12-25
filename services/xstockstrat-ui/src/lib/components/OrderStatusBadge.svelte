<script lang="ts">
  import { Badge } from '@hom3lab/tenant-kit-ui';
  import { IntentState, OrderStatus } from '@xstockstrat/proto/trading/v1/trading_pb';
  import { INTENT_STATE_LABEL, STATUS_TONE } from '@/lib/orderShared';

  let { status, intentState }: { status: OrderStatus; intentState: IntentState } = $props();
  const name = $derived(OrderStatus[status] ?? 'UNKNOWN');
  const intent = $derived(INTENT_STATE_LABEL[intentState]);
</script>

<span class="inline-flex flex-wrap items-center gap-1">
  <Badge class={STATUS_TONE[name]}>{name}</Badge>
  {#if intent}
    <Badge
      class="tone-warning"
      title="Command outcome unknown — check the broker dashboard before retrying"
    >
      {intent}
    </Badge>
  {/if}
</span>
