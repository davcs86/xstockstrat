<script lang="ts">
  import { Alert, Badge, Card, Page, PageHeader } from '@hom3lab/tenant-kit-ui';
  import { formatDistanceToNow } from 'date-fns';
  import { APP_NAME } from '@/lib/app';
  import { byText } from '@/lib/byText';
  import { useAuditLog, type AuditEntry } from '@/lib/client/useAuditLog';
  import Breadcrumb from '@/lib/components/Breadcrumb.svelte';
  import DataTable, { type Column } from '@/lib/components/DataTable.svelte';
  import Skeleton from '@/lib/components/Skeleton.svelte';
  import { configFqn } from '@/lib/configFqn';

  const query = useAuditLog();

  const fqn = (e: AuditEntry) => configFqn(e.namespace, e.key);
  const scope = (e: AuditEntry) => (e.userId ? `user:${e.userId}` : 'global');

  const columns: Column<AuditEntry>[] = [
    {
      key: 'changedAt',
      header: 'When',
      value: (e) => formatDistanceToNow(new Date(e.changedAt), { addSuffix: true }),
      sort: byText((e) => e.changedAt),
    },
    { key: 'namespaceKey', header: 'Namespace / Key', value: fqn, sort: byText(fqn) },
    {
      key: 'oldValue',
      header: 'Old Value',
      value: (e) => e.oldValue || '—',
      sort: byText((e) => e.oldValue),
    },
    {
      key: 'newValue',
      header: 'New Value',
      value: (e) => e.newValue,
      sort: byText((e) => e.newValue),
    },
    { key: 'changedBy', header: 'By', value: (e) => e.changedBy, sort: byText((e) => e.changedBy) },
    {
      key: 'envScope',
      header: 'Env / Scope',
      sort: byText((e) => `${e.environment} ${e.userId || 'global'}`),
    },
    { key: 'reason', header: 'Reason', value: (e) => e.reason, sort: byText((e) => e.reason) },
  ];
  const MONO = new Set(['namespaceKey', 'oldValue', 'newValue']);
</script>

<svelte:head><title>Audit log · {APP_NAME}</title></svelte:head>

<Page.Root width="fluid">
  <PageHeader title="Audit log" />
  <Page.Grid>
    <Card.Root class="col-span-full">
      <Card.Header>
        <Card.Title level={2}>Config changes</Card.Title>
        <Breadcrumb
          label="Audit log path"
          items={[{ label: 'Config', href: '/config-ui' }, { label: 'Audit Log' }]}
        />
      </Card.Header>
      <Card.Content>
        {#if query.isError}
          <Alert.Root variant="destructive">
            <Alert.Description>Failed to load audit log: {query.error.message}</Alert.Description>
          </Alert.Root>
        {:else if query.isPending}
          <Skeleton class="h-40 w-full" />
        {:else}
          <DataTable
            label="Audit log"
            {columns}
            rows={query.data}
            key={(e) => e.id}
            empty="No audit entries yet"
          >
            {#snippet cell(entry, column)}
              {#if column.key === 'envScope'}
                <div class="flex flex-wrap gap-1">
                  <Badge>{entry.environment}</Badge>
                  <Badge>{scope(entry)}</Badge>
                </div>
              {:else if MONO.has(column.key)}
                <span class="font-mono">{column.value?.(entry)}</span>
              {:else}
                {column.value?.(entry)}
              {/if}
            {/snippet}
          </DataTable>
        {/if}
      </Card.Content>
    </Card.Root>
  </Page.Grid>
</Page.Root>
