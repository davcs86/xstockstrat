<script lang="ts">
  import { Alert, Badge, Button, EmptyState, openDrawer } from '@hom3lab/tenant-kit-ui';
  import { byText } from '@/lib/byText';
  import {
    TEMPLATE_KIND_LABEL,
    useTemplates,
    type CatalogKind,
    type CatalogTemplate,
  } from '@/lib/client/useTemplates';
  import DataTable, { type Column } from '@/lib/components/DataTable.svelte';
  import RowMenu from '@/lib/components/RowMenu.svelte';
  import Skeleton from '@/lib/components/Skeleton.svelte';
  import { templateEditHref, templateNewHref } from '@/lib/templateForm';

  // One kind's templates in the admin catalog, with its New, Edit and Retire.
  let { kind, onRetire }: { kind: CatalogKind; onRetire: (row: CatalogTemplate) => void } =
    $props();

  const query = useTemplates(() => kind, 'config-ui');
  const rows = $derived(query.data ?? []);
  const label = $derived(TEMPLATE_KIND_LABEL[kind].toLowerCase());
  const id = (row: CatalogTemplate) => row.template.meta?.templateId ?? '';
  const name = (row: CatalogTemplate) => row.template.meta?.name ?? '';
  const version = (row: CatalogTemplate) => row.template.meta?.version ?? 0;

  const columns: Column<CatalogTemplate>[] = [
    { key: 'templateId', header: 'Template ID', sort: byText(id) },
    { key: 'name', header: 'Name', value: name, sort: byText(name) },
    {
      key: 'version',
      header: 'Version',
      value: (row) => `v${version(row)}`,
      sort: (a, b) => version(a) - version(b),
    },
    { key: 'actions', header: 'Actions' },
  ];
</script>

{#snippet add(variant: 'default' | 'outline')}
  <Button href={templateNewHref(kind)} data-drawer="New {label} template" {variant}>
    New {label} template
  </Button>
{/snippet}

<div class="flex flex-col gap-3">
  <div class="flex justify-end">{@render add('default')}</div>
  {#if query.isError}
    <Alert.Root variant="destructive">
      <Alert.Description>{TEMPLATE_KIND_LABEL[kind]} templates unavailable</Alert.Description>
    </Alert.Root>
  {:else if query.isPending}
    <Skeleton class="h-40 w-full" />
  {:else if rows.length === 0}
    <EmptyState
      title="No {label} templates"
      description="The catalog starts empty. Create a template to offer it to every user."
    >
      {@render add('outline')}
    </EmptyState>
  {:else}
    <DataTable label="{TEMPLATE_KIND_LABEL[kind]} templates" {columns} {rows} key={id}>
      {#snippet cell(row, column)}
        {#if column.key === 'templateId'}
          <span class="font-mono">{id(row)}</span>
        {:else if column.key !== 'actions'}
          {column.value?.(row)}
        {:else if row.template.meta?.readOnly}
          <Badge>System</Badge>
        {:else}
          {@const thing = name(row) || id(row)}
          <RowMenu
            label="Actions for template {thing}"
            actions={[
              {
                label: 'Edit',
                onSelect: (from) =>
                  void openDrawer(templateEditHref(kind, id(row)), `Edit ${label} template`, {
                    from,
                  }),
              },
              {
                label: 'Retire',
                destructive: true,
                onSelect: () => onRetire(row),
                confirm: {
                  title: `Retire template ${thing}?`,
                  description:
                    'It disappears from the catalog and can no longer be used. Copies users already made are untouched.',
                  confirmLabel: 'Retire',
                },
              },
            ]}
          />
        {/if}
      {/snippet}
    </DataTable>
  {/if}
</div>
