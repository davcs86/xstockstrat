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

  // A watchlist starts with its name; symbols and strategies are added once it exists.
  const back = '/insights/watchlists';
  let name = $state('');
  let error = $state<string>();

  const form = recordForm(() => ({
    validate: () => {
      error = name.trim() ? undefined : 'Enter a name';
      return !error;
    },
    back,
    invalidate: [['watchlists']],
    save: () => insightsPortfolioClient.createWatchlist({ name: name.trim() }),
    saved: 'Watchlist created',
    // The new watchlist is the one that is open afterwards.
    then: (created) =>
      created.watchlist
        ? `${back}?list=${encodeURIComponent(created.watchlist.watchlistId)}`
        : undefined,
  }));
</script>

<FormFrame documentTitle="New watchlist · {APP_NAME}">
  {#snippet chrome()}
    <PageHeader title="New watchlist" back={{ href: back, label: 'Watchlists' }} />
  {/snippet}
  <form method="POST" novalidate class="flex flex-col gap-3.5" onsubmit={form.submit}>
    <p class="text-(length:--font-size-secondary) text-muted-foreground">
      Name it now — add symbols and bind strategies after it's created.
    </p>
    <Field label="Watchlist name" {error}>
      {#snippet children(control)}
        <Input
          {...control}
          name="name"
          autocomplete="off"
          placeholder="e.g. Tech Large-Cap"
          bind:value={name}
        />
      {/snippet}
    </Field>
    <FormActions>
      <Button type="submit" size="lg" class="flex-1" disabled={!form.ready} aria-busy={form.busy}>
        Create
      </Button>
      <FormCancel href={back} />
    </FormActions>
  </form>
</FormFrame>
