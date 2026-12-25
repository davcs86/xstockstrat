<script lang="ts">
  import { goto } from '$app/navigation';
  import { page } from '$app/state';
  import { Page, PageHeader } from '@hom3lab/tenant-kit-ui';
  import { APP_NAME } from '@/lib/app';
  import { useIsAdmin } from '@/lib/client/useLiveStrategies';
  import { useGetStrategy } from '@/lib/client/useStrategyDefinitions';
  import Breadcrumb from '@/lib/components/Breadcrumb.svelte';
  import StrategyWizard from '@/lib/components/insights/StrategyWizard.svelte';

  const id = $derived(page.params.id ?? '');
  const admin = useIsAdmin();
  const strategy = useGetStrategy(() => id);
  const muted = 'text-(length:--font-size-secondary) text-muted-foreground';
</script>

<svelte:head><title>Edit Strategy · {APP_NAME}</title></svelte:head>

<Page.Root>
  <Breadcrumb
    label="Strategy path"
    items={[
      { label: 'Strategies', href: '/insights/strategies' },
      { label: id, href: `/insights/strategies/${id}` },
      { label: 'Edit' },
    ]}
  />
  <PageHeader title="Edit Strategy" />
  {#if !admin.data}
    <p class={muted}>You need admin access to edit strategies.</p>
  {:else if strategy.isLoading}
    <p class={muted}>Loading…</p>
  {:else if strategy.data}
    {#key strategy.data.strategyId}
      <StrategyWizard
        mode="edit"
        initial={strategy.data}
        onSubmitDone={() => void goto(`/insights/strategies/${id}`)}
      />
    {/key}
  {:else}
    <p class={muted}>Strategy not found.</p>
  {/if}
</Page.Root>
