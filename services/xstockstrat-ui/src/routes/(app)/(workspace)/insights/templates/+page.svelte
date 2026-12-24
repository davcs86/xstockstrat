<script lang="ts">
  import { Page, PageHeader, Tabs } from '@hom3lab/tenant-kit-ui';
  import { TemplateKind } from '@xstockstrat/proto/common/v1/common_pb';
  import { APP_NAME } from '@/lib/app';
  import { CATALOG_KINDS, TEMPLATE_KIND_LABEL } from '@/lib/client/useTemplates';
  import Breadcrumb from '@/lib/components/Breadcrumb.svelte';
  import TemplateCatalog from '@/lib/components/insights/TemplateCatalog.svelte';

  // Only the open kind's catalog is drawn, so only its templates are read.
  let kind = $state(String(TemplateKind.FORMULA));
</script>

<svelte:head><title>Templates · {APP_NAME}</title></svelte:head>

<Page.Root>
  <Breadcrumb label="Templates path" items={[{ label: 'Templates' }]} />
  <PageHeader
    title="Templates"
    description="Start from a curated template. Each use creates a private copy you own; later template updates never change it."
  />
  <Tabs.Root bind:value={kind}>
    <Tabs.List>
      {#each CATALOG_KINDS as k (k)}
        <Tabs.Trigger value={String(k)}>{TEMPLATE_KIND_LABEL[k]}</Tabs.Trigger>
      {/each}
    </Tabs.List>
    {#each CATALOG_KINDS as k (k)}
      <Tabs.Content value={String(k)}>
        {#if kind === String(k)}<TemplateCatalog kind={k} />{/if}
      </Tabs.Content>
    {/each}
  </Tabs.Root>
</Page.Root>
