<script lang="ts">
  import { Button, Card, NativeSelect } from '@hom3lab/tenant-kit-ui';
  import { StrategyOperation } from '@xstockstrat/proto/analysis/v1/analysis_pb';
  import { useManageStrategy, useStrategyDefinitions } from '@/lib/client/useStrategyDefinitions';

  // Adds the symbol to one strategy's deny list. The update is MASKED to `denied_symbols`: without the mask the
  // whole definition would be replaced by this one field.
  let { symbol }: { symbol: string } = $props();

  const defs = useStrategyDefinitions(() => true);
  const manage = useManageStrategy();
  let picked = $state('');
  const definitions = $derived(defs.data?.definitions ?? []);
  const chosen = $derived(definitions.find((s) => s.strategyId === picked));
  const alreadyDenied = $derived(chosen?.deniedSymbols.includes(symbol) ?? false);

  function mute() {
    if (!chosen) return;
    manage.mutate({
      operation: StrategyOperation.UPDATE,
      definition: {
        strategyId: chosen.strategyId,
        deniedSymbols: [...new Set([...chosen.deniedSymbols, symbol])],
      },
      updateMask: ['denied_symbols'],
    });
  }
</script>

<Card.Root data-testid="mute-for-strategy">
  <Card.Header>
    <Card.Title level={2}>Mute {symbol} for a strategy</Card.Title>
    <Card.Description>
      Adds {symbol} to the strategy’s entry-only deny list — a held position still exits.
    </Card.Description>
  </Card.Header>
  <Card.Content class="flex flex-wrap items-center gap-2">
    <div class="min-w-0 flex-1">
      <NativeSelect
        aria-label="Mute strategy"
        data-testid="mute-strategy-select"
        bind:value={picked}
      >
        <option value="" disabled>Select a strategy…</option>
        {#each definitions as strategy (strategy.strategyId)}
          <option value={strategy.strategyId}>
            {strategy.displayName || strategy.strategyId}{strategy.deniedSymbols.length
              ? ` (denies ${strategy.deniedSymbols.length})`
              : ''}
          </option>
        {/each}
      </NativeSelect>
    </div>
    <Button
      variant="outline"
      data-testid="mute-submit"
      disabled={!chosen || alreadyDenied || manage.isPending}
      onclick={mute}
    >
      {alreadyDenied ? 'Muted' : 'Mute'}
    </Button>
  </Card.Content>
</Card.Root>
