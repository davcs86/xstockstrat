<script lang="ts">
  import {
    Alert,
    Card,
    EmptyState,
    Field,
    NativeSelect,
    Page,
    PageHeader,
  } from '@hom3lab/tenant-kit-ui';
  import type { SignalSource } from '@xstockstrat/proto/ingest/v1/ingest_pb';
  import { APP_NAME } from '@/lib/app';
  import { byText } from '@/lib/byText';
  import { useIsAdmin } from '@/lib/client/useLiveStrategies';
  import { useSignalSources } from '@/lib/client/useSignalSources';
  import { useUsers } from '@/lib/client/useUsers';
  import DataTable, { type Column } from '@/lib/components/DataTable.svelte';
  import EnumBadge from '@/lib/components/EnumBadge.svelte';
  import Skeleton from '@/lib/components/Skeleton.svelte';
  import { SOURCE_HEALTH } from '@/lib/opportunityShared';

  // Read-only by design (feature 224, FR-13): one owner's sources, with no write and no credential field.
  const admin = useIsAdmin();
  let owner = $state('');
  const users = useUsers(() => admin.data);
  const sources = useSignalSources(() => owner);

  const weight = (s: SignalSource) => s.reliabilityWeight ?? 1.0;

  const columns: Column<SignalSource>[] = [
    { key: 'slug', header: 'Slug', sort: byText((s) => s.slug) },
    {
      key: 'displayName',
      header: 'Display Name',
      value: (s) => s.displayName,
      sort: byText((s) => s.displayName),
    },
    {
      key: 'sourceType',
      header: 'Source Type',
      value: (s) => s.sourceType,
      sort: byText((s) => s.sourceType),
    },
    {
      key: 'status',
      header: 'Status',
      value: (s) => (s.active ? 'Active' : 'Inactive'),
      sort: (a, b) => Number(a.active) - Number(b.active),
    },
    { key: 'health', header: 'Health', sort: (a, b) => a.health - b.health },
    {
      key: 'weight',
      header: 'Weight',
      numeric: true,
      value: (s) => String(weight(s)),
      sort: (a, b) => weight(a) - weight(b),
    },
  ];
</script>

<svelte:head><title>Signal Sources (admin) · {APP_NAME}</title></svelte:head>

<Page.Root>
  <PageHeader
    title="Signal Sources (admin)"
    description="Read-only view of one user's signal sources. Every read of another user's sources is audited. Users manage their own sources under Engine → Signal sources."
  />
  {#if admin.query.isPending}
    <p class="text-(length:--font-size-secondary) text-muted-foreground">Loading…</p>
  {:else if !admin.data}
    <Alert.Root><Alert.Description>Admin only</Alert.Description></Alert.Root>
  {:else}
    <Field label="Owner" class="max-w-96">
      {#snippet children(control)}
        <NativeSelect {...control} bind:value={owner}>
          <option value="">Select a user</option>
          {#each users.data?.users ?? [] as user (user.userId)}
            <option value={user.userId}>{user.email || user.userId}</option>
          {/each}
        </NativeSelect>
      {/snippet}
    </Field>
    {#if users.isError}
      <Alert.Root variant="destructive">
        <Alert.Description>Users unavailable</Alert.Description>
      </Alert.Root>
    {:else if users.isPending}
      <p class="text-(length:--font-size-secondary) text-muted-foreground">Loading users…</p>
    {/if}
    {#if owner !== ''}
      {#if sources.query.isError}
        <Alert.Root variant="destructive">
          <Alert.Description>Signal sources unavailable</Alert.Description>
        </Alert.Root>
      {:else if sources.query.isPending}
        <Skeleton class="h-40 w-full" />
      {:else if sources.sources.length === 0}
        <EmptyState title="This user has no signal sources" />
      {:else}
        <Card.Root>
          <Card.Content>
            <DataTable label="Signal sources" {columns} rows={sources.sources} key={(s) => s.slug}>
              {#snippet cell(source, column)}
                {#if column.key === 'slug'}
                  <span class="font-mono">{source.slug}</span>
                {:else if column.key === 'health'}
                  <EnumBadge render={SOURCE_HEALTH[source.health]} />
                {:else}
                  {column.value?.(source)}
                {/if}
              {/snippet}
            </DataTable>
          </Card.Content>
        </Card.Root>
      {/if}
    {/if}
  {/if}
</Page.Root>
