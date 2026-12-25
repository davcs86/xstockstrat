<script lang="ts">
  import { Alert, Card, Page, PageHeader, Tabs } from '@hom3lab/tenant-kit-ui';
  import { TemplateKind, TemplateOperation } from '@xstockstrat/proto/common/v1/common_pb';
  import { APP_NAME } from '@/lib/app';
  import { useIsAdmin } from '@/lib/client/useLiveStrategies';
  import {
    CATALOG_KINDS,
    TEMPLATE_KIND_LABEL,
    useManageTemplate,
    type CatalogTemplate,
    type ManageTemplateInput,
  } from '@/lib/client/useTemplates';
  import TemplateTable from '@/lib/components/config-ui/TemplateTable.svelte';
  import { errMessage } from '@/lib/errMessage';

  const admin = useIsAdmin();
  const manage = useManageTemplate();
  let actionError = $state<string | null>(null);

  function retire(row: CatalogTemplate) {
    manage.mutate(
      {
        kind: row.kind,
        operation: TemplateOperation.RETIRE,
        template: { meta: { templateId: row.template.meta?.templateId ?? '', kind: row.kind } },
      } as ManageTemplateInput,
      {
        onSuccess: () => (actionError = null),
        onError: (error) => (actionError = errMessage(error)),
      },
    );
  }
</script>

<svelte:head><title>Templates · {APP_NAME}</title></svelte:head>

<Page.Root>
  <PageHeader
    title="Templates"
    description="Author the template catalog. Updates bump the version; retiring hides a template without touching copies users already made."
  />
  {#if admin.query.isPending}
    <p class="text-(length:--font-size-secondary) text-muted-foreground">Loading…</p>
  {:else if !admin.data}
    <Alert.Root><Alert.Description>Admin only</Alert.Description></Alert.Root>
  {:else}
    {#if actionError}
      <Alert.Root variant="destructive">
        <Alert.Description>{actionError}</Alert.Description>
      </Alert.Root>
    {/if}
    <Tabs.Root value={String(TemplateKind.FORMULA)}>
      <Tabs.List>
        {#each CATALOG_KINDS as kind (kind)}
          <Tabs.Trigger value={String(kind)}>{TEMPLATE_KIND_LABEL[kind]}</Tabs.Trigger>
        {/each}
      </Tabs.List>
      {#each CATALOG_KINDS as kind (kind)}
        <Tabs.Content value={String(kind)}>
          <Card.Root>
            <Card.Content><TemplateTable {kind} onRetire={retire} /></Card.Content>
          </Card.Root>
        </Tabs.Content>
      {/each}
    </Tabs.Root>
  {/if}
</Page.Root>
