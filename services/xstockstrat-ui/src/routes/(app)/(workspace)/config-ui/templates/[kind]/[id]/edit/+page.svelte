<script lang="ts">
  import { Alert, FormFrame, PageHeader } from '@hom3lab/tenant-kit-ui';
  import { APP_NAME } from '@/lib/app';
  import {
    TEMPLATE_KIND_LABEL,
    useTemplates,
    type CatalogTemplate,
  } from '@/lib/client/useTemplates';
  import TemplateForm from '@/lib/components/config-ui/TemplateForm.svelte';
  import Skeleton from '@/lib/components/Skeleton.svelte';

  let { data } = $props();
  const title = $derived(`Edit ${TEMPLATE_KIND_LABEL[data.kind].toLowerCase()} template`);
  const query = useTemplates(() => data.kind, 'config-ui');

  // Taken once, from a list that is not being read again: a later read never replaces a form in use.
  let existing = $state.raw<CatalogTemplate>();
  $effect(() => {
    if (existing || query.isFetching) return;
    existing = query.data?.find((row) => row.template.meta?.templateId === data.templateId);
  });
</script>

<FormFrame documentTitle="{title} · {APP_NAME}">
  {#snippet chrome()}
    <PageHeader {title} back={{ href: '/config-ui/templates', label: 'Templates' }} />
  {/snippet}
  {#if existing}
    <TemplateForm kind={data.kind} {existing} />
  {:else if query.isError}
    <Alert.Root variant="destructive">
      <Alert.Description>Templates unavailable</Alert.Description>
    </Alert.Root>
  {:else if query.isPending || query.isFetching}
    <Skeleton class="h-64 w-full" />
  {:else}
    <Alert.Root variant="destructive">
      <Alert.Description>Template not found</Alert.Description>
    </Alert.Root>
  {/if}
</FormFrame>
