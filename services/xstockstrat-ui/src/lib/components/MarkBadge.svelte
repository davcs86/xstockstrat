<script lang="ts">
  import { Badge } from '@hom3lab/tenant-kit-ui';
  import { MarkSource, type Position } from '@xstockstrat/proto/portfolio/v1/portfolio_pb';
  import { fmtNyDate } from '@/lib/protoTime';

  // A position whose price is not live (feature 240): a last close names its session, an unpriced one says so.
  let { position }: { position: Pick<Position, 'markSource' | 'markAsOf'> } = $props();
</script>

{#if position.markSource === MarkSource.LAST_CLOSE}
  <Badge class="tone-warning" title="No live quote — valued at the last daily close">
    {`Last close ${fmtNyDate(position.markAsOf) ?? ''}`.trim()}
  </Badge>
{:else if position.markSource === MarkSource.NONE}
  <Badge class="tone-warning" title="No quote or recent daily close — excluded from equity and P&L">
    No price
  </Badge>
{/if}
