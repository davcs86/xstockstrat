<script lang="ts">
  import {
    Button,
    Field,
    FormActions,
    FormCancel,
    FormFrame,
    Input,
    PageHeader,
  } from '@hom3lab/tenant-kit-ui';
  import { APP_NAME } from '@/lib/app';
  import { insightsPortfolioClient } from '@/lib/browserClients/insightsPortfolioClient';
  import { recordForm } from '@/lib/client/recordForm.svelte';
  import { useWatchlists } from '@/lib/client/useWatchlists';
  import WatchlistGate from '@/lib/components/insights/WatchlistGate.svelte';

  // A rename writes the name alone (a masked update): the stored symbols are never sent again or dropped.
  let { data } = $props();
  const back = $derived(`/insights/watchlists?list=${encodeURIComponent(data.watchlistId)}`);
  const watchlists = useWatchlists();
  const watchlist = $derived(
    watchlists.data?.watchlists.find((wl) => wl.watchlistId === data.watchlistId),
  );

  let name = $state('');
  let error = $state<string>();
  // Set once, when the list arrives, so a later read of the list never undoes what is typed.
  let seeded = false;
  $effect(() => {
    if (!watchlist || seeded) return;
    seeded = true;
    name = watchlist.name;
  });

  const form = recordForm(() => ({
    validate: () => {
      error = name.trim() ? undefined : 'Enter a name';
      return !error;
    },
    back,
    invalidate: [['watchlists']],
    save: () =>
      insightsPortfolioClient.updateWatchlist({
        watchlistId: data.watchlistId,
        name: name.trim(),
        updateMask: { paths: ['name'] },
      }),
    saved: 'Watchlist renamed',
  }));
</script>

<FormFrame documentTitle="Rename watchlist · {APP_NAME}">
  {#snippet chrome()}
    <PageHeader title="Rename watchlist" back={{ href: back, label: 'Watchlists' }} />
  {/snippet}
  <WatchlistGate watchlistId={data.watchlistId}>
    <form method="POST" novalidate class="flex flex-col gap-3.5" onsubmit={form.submit}>
      <Field label="Watchlist name" {error}>
        {#snippet children(control)}
          <Input {...control} name="name" autocomplete="off" bind:value={name} />
        {/snippet}
      </Field>
      <FormActions>
        <Button type="submit" size="lg" class="flex-1" disabled={!form.ready} aria-busy={form.busy}>
          Save
        </Button>
        <FormCancel href={back} />
      </FormActions>
    </form>
  </WatchlistGate>
</FormFrame>
