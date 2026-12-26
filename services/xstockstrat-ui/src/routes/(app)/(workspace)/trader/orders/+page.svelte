<script lang="ts">
  import { Button, Card, Page, PageHeader } from '@hom3lab/tenant-kit-ui';
  import { APP_NAME } from '@/lib/app';
  import { useAccountState } from '@/lib/client/accountState.svelte';
  import { useOrders, type OrderFilters as Filters } from '@/lib/client/useOrders';
  import AccountNotice from '@/lib/components/trader/AccountNotice.svelte';
  import OrderFilters from '@/lib/components/trader/OrderFilters.svelte';
  import OrdersTable from '@/lib/components/trader/OrdersTable.svelte';

  // The list is the selected account's, in that account's mode; the ticket opens in a sheet over it.
  const accounts = useAccountState();
  let filters = $state.raw<Filters>({});
  const orders = useOrders(() => ({
    mode: accounts.selectedMode,
    selectedAccountId: accounts.selectedAccountId,
    filters: {
      ...filters,
      ...(accounts.selectedAccountId ? { accountId: accounts.selectedAccountId } : {}),
    },
  }));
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
        {#if accounts.selectedMode}
          <OrdersTable
            orders={orders.data?.orders ?? []}
            isLoading={orders.isLoading}
            error={orders.error}
            emptyLabel="No {accounts.selectedMode} orders"
          />
        {:else}
          <AccountNotice what="orders" />
        {/if}
      </Card.Content>
    </Card.Root>
  </Page.Grid>
</Page.Root>
