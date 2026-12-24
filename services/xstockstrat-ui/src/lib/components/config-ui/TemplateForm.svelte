<script lang="ts">
  import { Button, Field, FormActions, FormCancel, Input, Textarea } from '@hom3lab/tenant-kit-ui';
  import { TemplateOperation } from '@xstockstrat/proto/common/v1/common_pb';
  import { lateSheetForm } from '@/lib/client/lateSheetForm';
  import { recordForm } from '@/lib/client/recordForm.svelte';
  import {
    useManageTemplate,
    type CatalogKind,
    type CatalogTemplate,
    type ManageTemplateInput,
  } from '@/lib/client/useTemplates';
  import {
    TemplateFieldError,
    buildTemplateInput,
    emptyTemplateForm,
    formFromTemplate,
    templateFields,
  } from '@/lib/templateForm';

  const BACK = '/config-ui/templates';

  // The fields of an admin template's New and Edit pages. `existing` is read once: the Edit page mounts
  // this form when the template it edits is there.
  let { kind, existing = null }: { kind: CatalogKind; existing?: CatalogTemplate | null } =
    $props();

  const fields = $derived(templateFields(kind));
  // svelte-ignore state_referenced_locally
  let values = $state(existing ? formFromTemplate(existing) : emptyTemplateForm(kind));
  let errors = $state<Record<string, string | undefined>>({});
  let input: ManageTemplateInput | undefined;

  const manage = useManageTemplate();
  const focusFirst = lateSheetForm();
  const form = recordForm(() => ({
    validate: () => {
      try {
        input = buildTemplateInput(
          kind,
          existing ? TemplateOperation.UPDATE : TemplateOperation.CREATE,
          values,
          existing,
        );
        errors = {};
        return true;
      } catch (error) {
        if (!(error instanceof TemplateFieldError)) throw error;
        errors = { [error.field]: error.message };
        return false;
      }
    },
    back: BACK,
    invalidate: [['templates']],
    save: () => manage.mutateAsync(input!),
    saved: 'Template saved',
  }));
</script>

<form method="POST" novalidate class="flex flex-col gap-3.5" onsubmit={form.submit} use:focusFirst>
  {#each fields as field (field.key)}
    <Field label={field.label} error={errors[field.key]}>
      {#snippet children(control)}
        {#if field.multiline}
          <Textarea
            {...control}
            name={field.key}
            rows={6}
            class="font-mono"
            placeholder={field.placeholder}
            bind:value={values[field.key]}
          />
        {:else}
          <Input
            {...control}
            name={field.key}
            autocomplete="off"
            placeholder={field.placeholder}
            disabled={field.key === 'templateId' && existing !== null}
            bind:value={values[field.key]}
          />
        {/if}
      {/snippet}
    </Field>
  {/each}
  <FormActions>
    <Button type="submit" size="lg" class="flex-1" disabled={!form.ready} aria-busy={form.busy}>
      Save template
    </Button>
    <FormCancel href={BACK} />
  </FormActions>
</form>
