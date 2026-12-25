<script lang="ts">
  import {
    Button,
    Field,
    FormActions,
    FormCancel,
    FormFrame,
    Input,
    NativeSelect,
    PageHeader,
  } from '@hom3lab/tenant-kit-ui';
  import { APP_NAME } from '@/lib/app';
  import { insightsPortfolioClient } from '@/lib/browserClients/insightsPortfolioClient';
  import { recordForm } from '@/lib/client/recordForm.svelte';
  import { useStrategyDefinitions } from '@/lib/client/useStrategyDefinitions';
  import { UNBOUND, toApiStrategyId } from '@/lib/client/useWatchlists';
  import { watchlistRefusals } from '@/lib/client/watchlistRefusals.svelte';

  // Adds symbols, each already bound to the chosen strategy, in one call. The server upper-cases them, drops
  // repeats and refuses what it cannot serve; the watchlist then says what was refused.
  let { data } = $props();
  const back = $derived(`/insights/watchlists?list=${encodeURIComponent(data.watchlistId)}`);
  const definitions = useStrategyDefinitions();
  const liveStrategies = $derived(
    (definitions.data?.definitions ?? []).filter((s) => s.liveEnabled),
  );

  let symbolsText = $state('');
  let strategyId = $state(UNBOUND);
  let error = $state<string>();
  const symbols = $derived(symbolsText.split(/[\s,]+/).filter(Boolean));

  const form = recordForm(() => ({
    validate: () => {
      error = symbols.length > 0 ? undefined : 'Enter at least one symbol';
      return !error;
    },
    back,
    invalidate: [['watchlists']],
    save: async () => {
      const bound = toApiStrategyId(strategyId);
      const answer = await insightsPortfolioClient.addWatchlistSymbols({
        watchlistId: data.watchlistId,
        symbols,
        bindings: symbols.map((symbol) => ({ symbol, strategyId: bound })),
      });
      watchlistRefusals.set(data.watchlistId, answer.refusedSymbols);
      return answer;
    },
    saved: (answer) =>
      answer.refusedSymbols.length >= symbols.length ? 'No symbols added' : 'Symbols added',
  }));
</script>

<FormFrame documentTitle="Add symbols · {APP_NAME}">
  {#snippet chrome()}
    <PageHeader title="Add symbols" back={{ href: back, label: 'Watchlists' }} />
  {/snippet}
  <form method="POST" novalidate class="flex flex-col gap-3.5" onsubmit={form.submit}>
    <Field label="Symbols" hint="Separate several with a space or a comma." {error}>
      {#snippet children(control)}
        <Input
          {...control}
          name="symbols"
          autocomplete="off"
          autocapitalize="characters"
          placeholder="e.g. AAPL MSFT"
          bind:value={symbolsText}
        />
      {/snippet}
    </Field>
    <Field label="Strategy for new symbols">
      {#snippet children(control)}
        <NativeSelect {...control} name="strategyId" bind:value={strategyId}>
          <option value={UNBOUND}>Unbound</option>
          {#each liveStrategies as s (s.strategyId)}
            <option value={s.strategyId}>{s.displayName || s.strategyId}</option>
          {/each}
        </NativeSelect>
      {/snippet}
    </Field>
    <FormActions>
      <Button type="submit" size="lg" class="flex-1" disabled={!form.ready} aria-busy={form.busy}>
        Add
      </Button>
      <FormCancel href={back} />
    </FormActions>
  </form>
</FormFrame>
