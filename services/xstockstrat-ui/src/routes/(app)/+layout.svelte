<script lang="ts">
  import { page } from '$app/state';
  import { AppShell, Button, drawerRoutes, toast } from '@hom3lab/tenant-kit-ui';
  import Sparkles from '@lucide/svelte/icons/sparkles';
  import { QueryClientProvider } from '@tanstack/svelte-query';
  import { APP_NAME } from '@/lib/app';
  import { provideAccountState } from '@/lib/client/accountState.svelte';
  import AccountSelector from '@/lib/components/AccountSelector.svelte';
  import AlertBell from '@/lib/components/AlertBell.svelte';
  import CopilotRail from '@/lib/components/CopilotRail.svelte';
  import TradingModeBadge from '@/lib/components/TradingModeBadge.svelte';
  import {
    clearMutationError,
    getMutationError,
    subscribeMutationError,
  } from '@/lib/mutationErrorStore';
  import { HOME_HREF, navFor } from '@/lib/nav';
  import { createQueryClient } from '@/lib/queryClient';

  let { data, children } = $props();

  // One cache per browser session, made here: a module's would be shared between people on the server.
  const queryClient = createQueryClient();
  // Above the shell: a sheet's page renders in the shell's DrawerHost, outside any segment layout.
  const accounts = provideAccountState(queryClient);
  const entries = $derived(navFor(data.isAdmin));
  const trader = $derived(
    page.url.pathname === '/trader' || page.url.pathname.startsWith('/trader/'),
  );
  let showCopilot = $state(false);

  // Any page under the shell may open in a sheet; only a form page is ever linked that way.
  const drawer = drawerRoutes(import.meta.glob('./**/+page.svelte'), '.');

  // A write that failed and told nobody itself is told here, so none fails silently (constitution UI-9).
  $effect(() =>
    subscribeMutationError(() => {
      const failed = getMutationError();
      if (!failed) return;
      toast.failure(failed.message);
      clearMutationError();
    }),
  );
</script>

<QueryClientProvider client={queryClient}>
  <AppShell appName={APP_NAME} homeHref={HOME_HREF} {entries} {drawer} theme={data.theme}>
    {#snippet header()}
      {#if trader}
        <AccountSelector />
        <TradingModeBadge mode={accounts.selectedMode} />
      {:else}
        <a
          href={HOME_HREF}
          class="flex min-h-11 min-w-0 items-center text-base font-bold wrap-anywhere md:hidden"
        >
          {APP_NAME}
        </a>
      {/if}
    {/snippet}
    {#snippet actions()}
      <AlertBell />
      <Button
        variant={showCopilot ? 'default' : 'outline'}
        size="icon"
        aria-label="Toggle copilot"
        title="Copilot"
        aria-pressed={showCopilot}
        data-testid="copilot-toggle"
        onclick={() => (showCopilot = !showCopilot)}
      >
        <Sparkles aria-hidden="true" />
      </Button>
    {/snippet}
    {@render children()}
  </AppShell>
  <CopilotRail bind:open={showCopilot} />
</QueryClientProvider>
