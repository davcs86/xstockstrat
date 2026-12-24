<script lang="ts">
  import { onMount } from 'svelte';
  import {
    Alert,
    Button,
    Card,
    Field,
    Input,
    Label,
    Page,
    PageHeader,
    Switch,
  } from '@hom3lab/tenant-kit-ui';
  import { APP_NAME } from '@/lib/app';
  import { useRunFundamentalsScan } from '@/lib/client/useRunFundamentalsScan';
  import { errMessage } from '@/lib/errMessage';

  // Admin only: the BFF refuses anyone else, and the page shows that refusal.
  let force = $state(false);
  let dryRun = $state(false);
  let symbolsText = $state('');
  const scan = useRunFundamentalsScan();
  // The button acts by script: until it runs it is disabled, so no press is lost.
  let ready = $state(false);
  onMount(() => {
    ready = true;
  });
  const summary = $derived(scan.data);

  function run() {
    const symbols = symbolsText
      .split(',')
      .map((s) => s.trim().toUpperCase())
      .filter(Boolean);
    scan.mutate({ force, dryRun, symbols });
  }
</script>

<svelte:head><title>Run Fundamentals Scan · {APP_NAME}</title></svelte:head>

{#snippet toggle(id: string, label: string, hint: string, on: boolean, set: (on: boolean) => void)}
  <div class="flex items-center justify-between gap-3">
    <div class="min-w-0">
      <Label for={id}>{label}</Label>
      <p class="text-(length:--font-size-meta) text-muted-foreground">{hint}</p>
    </div>
    <div class="flex shrink-0 items-center gap-1">
      <span class="text-(length:--font-size-secondary)" aria-hidden="true">
        {on ? 'On' : 'Off'}
      </span>
      <Switch {id} data-testid={id} bind:checked={() => on, set} />
    </div>
  </div>
{/snippet}

<Page.Root>
  <PageHeader
    title="Run Fundamentals Scan"
    description="Manually trigger the fundamentals signal producer. Admin-scoped — the scheduled loop is unaffected, and a same-day re-run emits nothing unless force is set."
  />
  <Card.Root>
    <Card.Content class="flex flex-col gap-4">
      {@render toggle(
        'force-toggle',
        'Force re-emit',
        "Clear today's idempotency rows and re-emit.",
        force,
        (on) => (force = on),
      )}
      {@render toggle(
        'dry-run-toggle',
        'Dry run',
        'Score and report without emitting or spending cache calls.',
        dryRun,
        (on) => (dryRun = on),
      )}
      <Field label="Symbols (optional, comma-separated)">
        {#snippet children(control)}
          <Input
            {...control}
            data-testid="symbols-input"
            autocomplete="off"
            placeholder="AAPL, MSFT — leave blank for the configured universe"
            bind:value={symbolsText}
          />
        {/snippet}
      </Field>
      <div>
        <Button
          data-testid="run-scan-button"
          disabled={!ready || scan.isPending}
          aria-busy={scan.isPending}
          onclick={run}
        >
          Run scan
        </Button>
      </div>
      {#if scan.error}
        <Alert.Root variant="destructive" data-testid="scan-error">
          <Alert.Description>{errMessage(scan.error)}</Alert.Description>
        </Alert.Root>
      {/if}
      {#if summary}
        <Alert.Root data-testid="scan-summary">
          <Alert.Description>
            <div>Status: <span class="font-semibold">{summary.status}</span></div>
            <div>Symbols processed: {summary.symbolsProcessed}</div>
            <div>Signals emitted: {summary.signalsEmitted}</div>
            <div>Cache calls spent: {summary.callsSpent}</div>
            <div>Deferred: {summary.deferredCount}</div>
          </Alert.Description>
        </Alert.Root>
      {/if}
    </Card.Content>
  </Card.Root>
</Page.Root>
