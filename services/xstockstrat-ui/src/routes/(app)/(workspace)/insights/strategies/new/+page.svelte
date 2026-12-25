<script lang="ts">
  import { goto } from '$app/navigation';
  import { Page, PageHeader } from '@hom3lab/tenant-kit-ui';
  import { APP_NAME } from '@/lib/app';
  import { useIsAdmin } from '@/lib/client/useLiveStrategies';
  import StrategyWizard from '@/lib/components/insights/StrategyWizard.svelte';

  const admin = useIsAdmin();
</script>

<svelte:head><title>New Strategy · {APP_NAME}</title></svelte:head>

<Page.Root>
  <PageHeader title="New Strategy" back={{ href: '/insights/strategies', label: 'Strategies' }} />
  {#if admin.data}
    <StrategyWizard mode="create" onSubmitDone={(id) => void goto(`/insights/strategies/${id}`)} />
  {:else}
    <p class="text-(length:--font-size-secondary) text-muted-foreground">
      You need admin access to create strategies.
    </p>
  {/if}
</Page.Root>
