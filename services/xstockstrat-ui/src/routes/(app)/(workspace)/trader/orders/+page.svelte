<script lang="ts">
  import { Button, Card, Page, PageHeader } from '@hom3lab/tenant-kit-ui';
  import { APP_NAME } from '@/lib/app';
  import { useAccountState } from '@/lib/client/accountState.svelte';
  import { useOrders, type OrderFilters as Filters } from '@/lib/client/useOrders';
  import OrderFilters from '@/lib/components/trader/OrderFilters.svelte';
  import OrdersTable from '@/lib/components/trader/OrdersTable.svelte';

  // The list is the selected account's, in the deployment's mode; the ticket opens in a sheet over it.
  const accounts = useAccountState();
  let filters = $state.raw<Filters>({});
  const orders = useOrders(() => ({
    mode: accounts.environmentMode,
    selectedAccountId: accounts.selectedAccountId,
    filters: {
      ...filters,
      ...(accounts.selectedAccountId ? { accountId: accounts.selectedAccountId } : {}),
    },
  }));
  const mode = $derived(accounts.environmentMode);
</script>

<svelte:head><title>Orders · {APP_NAME}</title></svelte:head>

<Page.Root width="fluid">
  <PageHeader title="Orders" description="Every order traced back to the signal that produced it.">
    {#snippet actions()}
      <Button href="/trader/orders/new" data-drawer="Place order">Place order</Button>
    {/snippet}
  </PageHeader>
  <Page.Grid>
    <Card.Root class="col-span-full">
      <Card.Header><Card.Title level={2}>Filters</Card.Title></Card.Header>
      <Card.Content><OrderFilters onChange={(next) => (filters = next)} /></Card.Content>
    </Card.Root>
    <Card.Root class="col-span-full">
      <Card.Header><Card.Title level={2}>Orders</Card.Title></Card.Header>
      <Card.Content class="flex flex-col gap-3">
        <OrdersTable
          orders={orders.data?.orders ?? []}
          isLoading={orders.isLoading}
          error={orders.error}
          emptyLabel={`No ${mode ? `${mode} ` : ''}orders`}
        />
      </Card.Content>
    </Card.Root>
  </Page.Grid>
</Page.Root>
