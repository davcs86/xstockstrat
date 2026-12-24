<script lang="ts">
  import {
    Alert,
    Badge,
    Button,
    EmptyState,
    Input,
    Page,
    PageHeader,
    openDrawer,
  } from '@hom3lab/tenant-kit-ui';
  import { SourceHealthStatus, type SignalSource } from '@xstockstrat/proto/ingest/v1/ingest_pb';
  import { APP_NAME } from '@/lib/app';
  import { SYSTEM_SOURCE_OWNER, useOwnSignalSources } from '@/lib/client/useOwnSignalSources';
  import { useManageSignalSource } from '@/lib/client/useSignalSourceMutations';
  import Breadcrumb from '@/lib/components/Breadcrumb.svelte';
  import DataTable, { type Column } from '@/lib/components/DataTable.svelte';
  import EnumBadge from '@/lib/components/EnumBadge.svelte';
  import RowMenu from '@/lib/components/RowMenu.svelte';
  import StatTile from '@/lib/components/StatTile.svelte';
  import { errMessage } from '@/lib/errMessage';
  import { SOURCE_HEALTH } from '@/lib/opportunityShared';
  import { isMediatedType, parseWeight } from '@/lib/signalSourceForm';

  // A person's own signal sources, and the system's, which are read-only to everyone.
  const own = useOwnSignalSources();
  const manage = useManageSignalSource();
  const sources = $derived(own.sources);

  let toggleError = $state<string | null>(null);
  // The reliability weight is edited in its row, apart from the source's form.
  let weightSlug = $state<string | null>(null);
  let weightText = $state('');
  let weightError = $state<string | null>(null);

  const weightOf = (src: SignalSource) => src.reliabilityWeight ?? 1.0;
  const isSystem = (src: SignalSource) => src.userId === SYSTEM_SOURCE_OWNER;

  function openWeight(src: SignalSource) {
    weightSlug = src.slug;
    weightText = String(weightOf(src));
    weightError = null;
  }

  function saveWeight(slug: string) {
    const reliabilityWeight = parseWeight(weightText);
    if (reliabilityWeight === undefined) {
      weightError = 'Weight must be a number in [0, 1]';
      return;
    }
    manage.mutate(
      {
        operation: 'update',
        source: { slug, reliabilityWeight },
        updateMask: { paths: ['reliability_weight'] },
      },
      { onSuccess: () => (weightSlug = null), onError: (e) => (weightError = errMessage(e)) },
    );
  }

  // Deactivating and reactivating are verbs of their own: an update never changes `active`.
  function toggle(src: SignalSource) {
    manage.mutate(
      { source: { slug: src.slug }, operation: src.active ? 'deactivate' : 'reactivate' },
      { onSuccess: () => (toggleError = null), onError: (e) => (toggleError = errMessage(e)) },
    );
  }

  const live = $derived(sources.filter((s) => s.health === SourceHealthStatus.LIVE).length);
  const attention = $derived(
    sources.filter(
      (s) => s.health === SourceHealthStatus.STALE || s.health === SourceHealthStatus.DOWN,
    ),
  );
  const fed = $derived(sources.reduce((sum, s) => sum + Number(s.signalsFed ?? 0), 0));

  const byText = (pick: (s: SignalSource) => string) => (a: SignalSource, b: SignalSource) =>
    pick(a).localeCompare(pick(b));
  const byNumber = (pick: (s: SignalSource) => number) => (a: SignalSource, b: SignalSource) =>
    pick(a) - pick(b);
  const columns: Column<SignalSource>[] = [
    { key: 'slug', header: 'Slug', sort: byText((s) => s.slug) },
    {
      key: 'displayName',
      header: 'Display Name',
      value: (s) => s.displayName,
      sort: byText((s) => s.displayName),
    },
    { key: 'sourceType', header: 'Source Type', sort: byText((s) => s.sourceType) },
    { key: 'active', header: 'Active', sort: byNumber((s) => Number(s.active)) },
    { key: 'health', header: 'Health', sort: byNumber((s) => s.health) },
    {
      key: 'fed',
      header: 'Fed',
      numeric: true,
      value: (s) => (s.signalsFed ? s.signalsFed.toString() : '—'),
      sort: byNumber((s) => Number(s.signalsFed ?? 0)),
    },
    { key: 'weight', header: 'Weight', sort: byNumber(weightOf) },
    { key: 'actions', header: 'Actions' },
  ];
</script>

<svelte:head><title>Signal Sources · {APP_NAME}</title></svelte:head>

<Page.Root>
  <Breadcrumb label="Signal sources path" items={[{ label: 'Signal sources' }]} />
  <PageHeader
    title="Signal Sources"
    description="Inputs the strategies evaluate against, and whether they are fresh enough to trust."
  >
    {#snippet actions()}
      <Button href="/insights/signal-sources/new" data-drawer="Register New Source">
        Register New Source
      </Button>
    {/snippet}
  </PageHeader>

  {#if sources.length > 0}
    <div
      class="grid grid-cols-2 overflow-hidden rounded-(--radius-card-summary) border bg-card sm:grid-cols-5"
    >
      <StatTile
        label="Sources live"
        value={live}
        tone="gain"
        sub="of {sources.length} configured"
      />
      <StatTile
        label="Needs attention"
        value={attention.length}
        tone={attention.length > 0 ? 'loss' : undefined}
        sub={attention[0]?.slug}
      />
      <StatTile label="Configured" value={sources.length} sub="registered" />
      <StatTile label="Signals fed" value={fed} tone="accent" sub="lifetime" />
      <StatTile
        label="Active feeds"
        value={sources.filter((s) => s.active).length}
        sub="evaluating"
      />
    </div>
  {/if}

  {#if toggleError}
    <Alert.Root variant="destructive">
      <Alert.Description>{toggleError}</Alert.Description>
    </Alert.Root>
  {/if}

  {#if own.query.isLoading}
    <p class="text-(length:--font-size-secondary) text-muted-foreground">Loading sources…</p>
  {:else if own.query.error}
    <Alert.Root variant="destructive">
      <Alert.Description>
        Signal sources unavailable: {errMessage(own.query.error)}
      </Alert.Description>
    </Alert.Root>
  {:else if sources.length === 0}
    <EmptyState
      title="No signal sources yet"
      description="Register a source, or start from a signal-source template."
    >
      <Button
        variant="outline"
        href="/insights/signal-sources/new"
        data-drawer="Register New Source"
      >
        Register New Source
      </Button>
    </EmptyState>
  {:else}
    <DataTable label="Signal sources" {columns} rows={sources} key={(s) => `${s.userId}:${s.slug}`}>
      {#snippet cell(src, column)}
        {#if column.key === 'slug'}
          <span class="font-mono">{src.slug}</span>
        {:else if column.key === 'sourceType'}
          <div class="flex flex-wrap items-center gap-1.5">
            <span>{src.sourceType}</span>
            {#if isMediatedType(src.sourceType)}
              <Badge class="tone-info">Claude-mediated</Badge>
            {/if}
          </div>
        {:else if column.key === 'active'}
          <Badge>{src.active ? 'Active' : 'Inactive'}</Badge>
        {:else if column.key === 'health'}
          <span title={src.lastError || undefined}>
            <EnumBadge render={SOURCE_HEALTH[src.health]} />
          </span>
        {:else if column.key === 'weight'}
          {#if isSystem(src)}
            <span class="tabular-nums" data-testid="weight-{src.slug}">{weightOf(src)}</span>
          {:else if weightSlug === src.slug}
            <div class="flex min-w-56 flex-col gap-1">
              <div class="flex flex-wrap items-center gap-1.5">
                <Input
                  class="w-20"
                  inputmode="decimal"
                  autocomplete="off"
                  aria-label="Weight for {src.slug}"
                  bind:value={weightText}
                />
                <Button
                  variant="outline"
                  disabled={manage.isPending}
                  onclick={() => saveWeight(src.slug)}
                >
                  Save
                </Button>
                <Button variant="ghost" onclick={() => (weightSlug = null)}>Cancel</Button>
              </div>
              {#if weightError}
                <p class="text-(length:--font-size-meta) font-semibold text-destructive">
                  {weightError}
                </p>
              {/if}
              <p class="text-(length:--font-size-meta) text-muted-foreground">
                Ranking multiplier in [0, 1] (default 1.0). Higher = this source's signals rank
                higher; 0 ignores the source.
              </p>
            </div>
          {:else}
            <button
              type="button"
              class="inline-flex min-h-11 min-w-11 items-center tabular-nums hover:underline"
              data-testid="weight-{src.slug}"
              title="Edit the weight of {src.slug}"
              onclick={() => openWeight(src)}
            >
              {weightOf(src)}
            </button>
          {/if}
        {:else if column.key === 'actions'}
          <!-- A system source is the platform's: read-only for everyone. -->
          {#if isSystem(src)}
            <Badge>System</Badge>
          {:else}
            <RowMenu
              label="Actions for {src.slug}"
              testId="actions-{src.slug}"
              actions={[
                {
                  label: src.active ? 'Disable' : 'Enable',
                  disabled: manage.isPending,
                  onSelect: () => toggle(src),
                },
                {
                  label: 'Edit',
                  onSelect: (from) =>
                    void openDrawer(
                      `/insights/signal-sources/${encodeURIComponent(src.slug)}/edit`,
                      `Edit: ${src.slug}`,
                      { from },
                    ),
                },
              ]}
            />
          {/if}
        {:else}
          {column.value?.(src)}
        {/if}
      {/snippet}
    </DataTable>
  {/if}
</Page.Root>
