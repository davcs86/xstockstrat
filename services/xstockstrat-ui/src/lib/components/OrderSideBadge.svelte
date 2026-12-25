<script lang="ts">
  import { Badge } from '@hom3lab/tenant-kit-ui';
  import { OrderSide } from '@xstockstrat/proto/trading/v1/trading_pb';

  let { side }: { side: OrderSide } = $props();
</script>

<Badge class={side === OrderSide.BUY ? 'tone-buy' : 'tone-sell'}>
  {side === OrderSide.BUY ? 'BUY' : 'SELL'}
</Badge>
