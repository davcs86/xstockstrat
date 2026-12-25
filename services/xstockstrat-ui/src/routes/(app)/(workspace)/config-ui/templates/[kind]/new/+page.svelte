<script lang="ts">
  import { FormFrame, PageHeader } from '@hom3lab/tenant-kit-ui';
  import { APP_NAME } from '@/lib/app';
  import { TEMPLATE_KIND_LABEL } from '@/lib/client/useTemplates';
  import TemplateForm from '@/lib/components/config-ui/TemplateForm.svelte';

  let { data } = $props();
  const title = $derived(`New ${TEMPLATE_KIND_LABEL[data.kind].toLowerCase()} template`);
</script>

<FormFrame documentTitle="{title} · {APP_NAME}">
  {#snippet chrome()}
    <PageHeader {title} back={{ href: '/config-ui/templates', label: 'Templates' }} />
  {/snippet}
  <TemplateForm kind={data.kind} />
</FormFrame>
