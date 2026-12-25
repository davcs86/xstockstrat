<script lang="ts">
  import type { OhlcData } from '@/lib/client/useOhlcBars';
  import { fmtUsd } from '@/lib/money';
  import { fmtShortDate } from '@/lib/protoTime';

  // A bar's date and its four prices on one line; nothing while there is no bar.
  let { data, testId }: { data: OhlcData | undefined; testId?: string } = $props();
</script>

{#if data}
  {@const date = fmtShortDate(data.date)}
  <span
    class="font-mono text-(length:--font-size-meta) wrap-anywhere tabular-nums"
    aria-label="OHLC for {date}: Open {fmtUsd(data.open)}, High {fmtUsd(data.high)}, Low {fmtUsd(
      data.low,
    )}, Close {fmtUsd(data.close)}"
    data-testid={testId}
  >
    {date} O {fmtUsd(data.open)} H {fmtUsd(data.high)} L {fmtUsd(data.low)} C {fmtUsd(data.close)}
  </span>
{/if}
