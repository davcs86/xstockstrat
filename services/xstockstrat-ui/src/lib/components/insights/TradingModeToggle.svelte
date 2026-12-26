<script lang="ts">
  import { ToggleGroup } from '@hom3lab/tenant-kit-ui';
  import { useAccountState } from '@/lib/client/accountState.svelte';
  import { defaultResultsMode, type AccountMode } from '@/lib/tradingMode';

  // Whose results the insights pages show, paper or live: one choice for all of them, never both at once.
  const state = useAccountState();

  // Without the accounts there is no guess: the person chooses, and until then a page reads nothing.
  $effect(() => {
    if (state.status === 'ready') state.resultsMode ??= defaultResultsMode(state.accounts);
  });
</script>

<div class="flex flex-wrap items-center gap-3">
  <ToggleGroup.Root
    type="single"
    aria-label="Trading mode"
    bind:value={
      () => state.resultsMode ?? '', (mode) => mode && (state.resultsMode = mode as AccountMode)
    }
  >
    <ToggleGroup.Item value="paper">Paper</ToggleGroup.Item>
    <ToggleGroup.Item value="live">Live</ToggleGroup.Item>
  </ToggleGroup.Root>
  {#if !state.resultsMode}
    <p class="text-(length:--font-size-secondary) text-muted-foreground">Choose Paper or Live</p>
  {/if}
</div>
