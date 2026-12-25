<script lang="ts">
  import {
    Button,
    Field,
    FormActions,
    FormCancel,
    FormFrame,
    Input,
    PageHeader,
  } from '@hom3lab/tenant-kit-ui';
  import { TemplateKind } from '@xstockstrat/proto/common/v1/common_pb';
  import { APP_NAME } from '@/lib/app';
  import { recordForm } from '@/lib/client/recordForm.svelte';
  import { useInstantiateMcpSourceTemplate } from '@/lib/client/useSignalSourceMutations';
  import { instanceHref, useTemplates } from '@/lib/client/useTemplates';

  // Using an MCP source template takes the person's own bearer: stored as their encrypted secret first,
  // named to the new source by reference, and never shown again.
  let { data } = $props();
  const back = '/insights/templates';
  const templates = useTemplates(() => TemplateKind.SIGNAL_SOURCE);
  const instantiate = useInstantiateMcpSourceTemplate();
  const name = $derived(
    templates.data?.find((t) => t.template.meta?.templateId === data.templateId)?.template.meta
      ?.name || data.templateId,
  );
  const title = $derived(`Use template ${name}`);

  let bearer = $state('');
  let error = $state<string>();

  const form = recordForm(() => ({
    validate: () => {
      error = bearer.trim() ? undefined : 'Enter the bearer token';
      return !error;
    },
    back,
    invalidate: [],
    save: () => instantiate.mutateAsync({ templateId: data.templateId, bearerToken: bearer }),
    saved: 'Source created',
    then: (slug) => instanceHref(TemplateKind.SIGNAL_SOURCE, slug),
  }));
</script>

<FormFrame documentTitle="{title} · {APP_NAME}">
  {#snippet chrome()}
    <PageHeader {title} back={{ href: back, label: 'Templates' }} />
  {/snippet}
  <form method="POST" novalidate class="flex flex-col gap-3.5" onsubmit={form.submit}>
    <p class="text-(length:--font-size-secondary) text-muted-foreground">
      This MCP source needs your own bearer token. It is stored encrypted under your account and
      never shown again.
    </p>
    <Field label="Bearer token" {error}>
      {#snippet children(control)}
        <Input
          {...control}
          name="bearerToken"
          type="password"
          autocomplete="off"
          bind:value={bearer}
        />
      {/snippet}
    </Field>
    <FormActions>
      <Button type="submit" size="lg" class="flex-1" disabled={!form.ready} aria-busy={form.busy}>
        Create source
      </Button>
      <FormCancel href={back} />
    </FormActions>
  </form>
</FormFrame>
