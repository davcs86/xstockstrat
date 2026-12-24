<script lang="ts">
  import { Button, Page, PageHeader } from '@hom3lab/tenant-kit-ui';
  import { APP_NAME } from '@/lib/app';
  import ChartPanel from '@/lib/components/trader/ChartPanel.svelte';
  import LiveStrategiesPanel from '@/lib/components/trader/LiveStrategiesPanel.svelte';
  import OrderBook from '@/lib/components/trader/OrderBook.svelte';
  import PortfolioPanel from '@/lib/components/trader/PortfolioPanel.svelte';
</script>

<svelte:head><title>Trade · {APP_NAME}</title></svelte:head>

<Page.Root width="fluid">
  <PageHeader title="Trade">
    {#snippet actions()}
      <Button href="/trader/orders/new" data-drawer="Place order">Place order</Button>
    {/snippet}
  </PageHeader>
  <Page.Grid>
    <PortfolioPanel />
    <OrderBook />
    <ChartPanel />
    <LiveStrategiesPanel />
  </Page.Grid>
</Page.Root>
