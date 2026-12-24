<script lang="ts">
  import {
    Button,
    Checkbox,
    Field,
    FormActions,
    FormCancel,
    FormFrame,
    Input,
    NativeSelect,
    PageHeader,
  } from '@hom3lab/tenant-kit-ui';
  import { Timeframe } from '@xstockstrat/proto/common/v1/common_pb';
  import { BackfillDataKind } from '@xstockstrat/proto/ingest/v1/ingest_pb';
  import { APP_NAME } from '@/lib/app';
  import { buildRange, parseSymbols } from '@/lib/backfillJobs';
  import { insightsIngestClient } from '@/lib/browserClients/insightsIngestClient';
  import { recordForm } from '@/lib/client/recordForm.svelte';
  import { useIsAdmin } from '@/lib/client/useLiveStrategies';

  // Queues a backfill. Bars are daily only, so no timeframe is asked; fundamentals have none.
  const BACK = '/insights/backfills';
  const admin = useIsAdmin();

  let symbols = $state('');
  let dataKind = $state(String(BackfillDataKind.BARS));
  let start = $state('');
  let end = $state('');
  let overwrite = $state(false);
  let symbolsError = $state<string | undefined>();

  const form = recordForm(() => ({
    validate: () => {
      symbolsError = parseSymbols(symbols).length === 0 ? 'Enter at least one symbol' : undefined;
      return !symbolsError;
    },
    back: BACK,
    invalidate: [['insights-backfill-jobs']],
    save: () => {
      const kind = Number(dataKind) as BackfillDataKind;
      return insightsIngestClient.triggerBackfill({
        symbols: parseSymbols(symbols),
        ...(kind === BackfillDataKind.FUNDAMENTALS
          ? {}
          : { timeframeEnum: Timeframe.TIMEFRAME_1DAY }),
        dataKind: kind,
        range: buildRange(start, end),
        overwrite,
      });
    },
    saved: 'Backfill started',
  }));
</script>

<FormFrame documentTitle="New backfill · {APP_NAME}">
  {#snippet chrome()}
    <PageHeader title="New backfill" back={{ href: BACK, label: 'Backfills' }} />
  {/snippet}
  {#if admin.query.isSuccess && !admin.data}
    <p class="text-(length:--font-size-secondary) text-muted-foreground">
      You need admin access to start a backfill.
    </p>
  {:else}
    <form method="POST" novalidate class="flex flex-col gap-3.5" onsubmit={form.submit}>
      <p class="text-(length:--font-size-secondary) text-muted-foreground">
        Queue a historical OHLCV backfill (daily bars). Leave the dates empty to fetch the full
        available history.
      </p>
      <Field label="Symbols" error={symbolsError}>
        {#snippet children(control)}
          <Input
            {...control}
            name="symbols"
            autocomplete="off"
            placeholder="Symbols (AAPL, TSLA)"
            bind:value={symbols}
          />
        {/snippet}
      </Field>
      <Field label="Data kind">
        {#snippet children(control)}
          <NativeSelect
            {...control}
            name="dataKind"
            aria-label="backfill data kind"
            bind:value={dataKind}
          >
            <option value={String(BackfillDataKind.BARS)}>Bars (daily OHLCV)</option>
            <option value={String(BackfillDataKind.FUNDAMENTALS)}>
              Fundamentals (point-in-time)
            </option>
          </NativeSelect>
        {/snippet}
      </Field>
      <div class="grid grid-cols-2 gap-3">
        <Field label="Start">
          {#snippet children(control)}
            <Input {...control} name="start" type="date" bind:value={start} />
          {/snippet}
        </Field>
        <Field label="End">
          {#snippet children(control)}
            <Input {...control} name="end" type="date" bind:value={end} />
          {/snippet}
        </Field>
      </div>
      <Checkbox name="overwrite" bind:checked={overwrite}>Overwrite existing bars</Checkbox>
      <FormActions>
        <Button type="submit" size="lg" class="flex-1" disabled={!form.ready} aria-busy={form.busy}>
          Start backfill
        </Button>
        <FormCancel href={BACK} />
      </FormActions>
    </form>
  {/if}
</FormFrame>
