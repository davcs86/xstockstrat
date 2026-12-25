<script lang="ts">
  import { timestampFromDate } from '@bufbuild/protobuf/wkt';
  import { Input } from '@hom3lab/tenant-kit-ui';
  import {
    OrderSide as PbOrderSide,
    OrderStatus as PbOrderStatus,
    OrderType as PbOrderType,
  } from '@xstockstrat/proto/trading/v1/trading_pb';
  import type { OrderFilters } from '@/lib/client/useOrders';
  import FilterToolbar from '@/lib/components/FilterToolbar.svelte';

  // The server-side filters of the orders list. The account comes from the header and is merged in by the page.
  let { onChange }: { onChange: (filters: OrderFilters) => void } = $props();

  const ANY = 'any';
  const SIDES = [
    { value: ANY, label: 'Any side' },
    { value: String(PbOrderSide.BUY), label: 'Buy' },
    { value: String(PbOrderSide.SELL), label: 'Sell' },
  ];
  const TYPES = [
    { value: ANY, label: 'Any type' },
    { value: String(PbOrderType.MARKET), label: 'Market' },
    { value: String(PbOrderType.LIMIT), label: 'Limit' },
    { value: String(PbOrderType.STOP), label: 'Stop' },
    { value: String(PbOrderType.STOP_LIMIT), label: 'Stop Limit' },
    { value: String(PbOrderType.TRAILING_STOP), label: 'Trailing Stop' },
  ];
  const STATUSES = [
    { value: ANY, label: 'Any status' },
    { value: String(PbOrderStatus.NEW), label: 'New' },
    { value: String(PbOrderStatus.PARTIALLY_FILLED), label: 'Partially Filled' },
    { value: String(PbOrderStatus.FILLED), label: 'Filled' },
    { value: String(PbOrderStatus.CANCELED), label: 'Canceled' },
    { value: String(PbOrderStatus.EXPIRED), label: 'Expired' },
    { value: String(PbOrderStatus.REJECTED), label: 'Rejected' },
    { value: String(PbOrderStatus.PENDING_APPROVAL), label: 'Pending Approval' },
  ];

  let symbol = $state('');
  let side = $state(ANY);
  let orderType = $state(ANY);
  let status = $state(ANY);
  let from = $state('');
  let to = $state('');

  function emit() {
    const filters: OrderFilters = {};
    if (symbol.trim()) filters.symbol = symbol.trim().toUpperCase();
    if (side !== ANY) filters.side = Number(side) as PbOrderSide;
    if (orderType !== ANY) filters.orderType = Number(orderType) as PbOrderType;
    if (status !== ANY) filters.status = Number(status) as PbOrderStatus;
    if (from || to) {
      filters.range = {
        ...(from ? { start: timestampFromDate(new Date(from)) } : {}),
        ...(to ? { end: timestampFromDate(new Date(to)) } : {}),
      };
    }
    onChange(filters);
  }

  function reset() {
    symbol = '';
    side = orderType = status = ANY;
    from = to = '';
    onChange({});
  }
</script>

<div class="flex flex-col gap-2">
  <!-- Free text is sent when the field is left or Enter is pressed, not on each key. -->
  <Input
    class="uppercase placeholder:normal-case"
    placeholder="Symbol"
    aria-label="Filter by symbol"
    bind:value={symbol}
    onblur={emit}
    onkeydown={(event) => event.key === 'Enter' && emit()}
  />
  <FilterToolbar
    filters={[
      {
        value: side,
        options: SIDES,
        ariaLabel: 'Filter by side',
        onValueChange: (v) => ((side = v), emit()),
      },
      {
        value: orderType,
        options: TYPES,
        ariaLabel: 'Filter by order type',
        onValueChange: (v) => ((orderType = v), emit()),
      },
      {
        value: status,
        options: STATUSES,
        ariaLabel: 'Filter by status',
        onValueChange: (v) => ((status = v), emit()),
      },
    ]}
    dateRange={{
      from,
      to,
      onFromChange: (v) => ((from = v), emit()),
      onToChange: (v) => ((to = v), emit()),
    }}
    onClear={reset}
  />
</div>
