<script lang="ts">
  import { enhance } from '$app/forms';
  import {
    Button,
    Field,
    FormActions,
    FormErrorSummary,
    FormFrame,
    Input,
    PageHeader,
    Textarea,
    savedAs,
  } from '@hom3lab/tenant-kit-ui';
  import { APP_NAME } from '@/lib/app';

  let { data, form } = $props();

  const errors = $derived(form?.errors ?? []);
  const fieldError = (field: string) => errors.find((e) => e.field === field)?.message;
  const metadata = $derived(
    form?.values.metadata ?? JSON.stringify(data.profile.metadata ?? {}, null, 2),
  );
</script>

<FormFrame documentTitle="My Profile · {APP_NAME}" answer={form}>
  {#snippet chrome()}
    <PageHeader
      title="My Profile"
      description="Your user ID and email are read-only. Edit your display name, phone, and custom metadata below."
      rule
    />
  {/snippet}
  <form
    method="POST"
    class="flex flex-col gap-3.5"
    novalidate
    use:enhance={savedAs('Profile updated')}
  >
    <FormErrorSummary {errors} />
    <Field label="User ID">
      {#snippet children(control)}
        <Input {...control} readonly value={data.profile.userId} />
      {/snippet}
    </Field>
    <Field label="Email">
      {#snippet children(control)}
        <Input {...control} readonly value={data.profile.email} />
      {/snippet}
    </Field>
    <Field label="Display name" id="displayName">
      {#snippet children(control)}
        <Input
          {...control}
          name="displayName"
          autocomplete="name"
          value={form?.values.displayName ?? data.profile.displayName ?? ''}
        />
      {/snippet}
    </Field>
    <Field label="Phone" id="phone">
      {#snippet children(control)}
        <Input
          {...control}
          name="phone"
          type="tel"
          autocomplete="tel"
          value={form?.values.phone ?? data.profile.phone ?? ''}
        />
      {/snippet}
    </Field>
    <Field label="Metadata (JSON)" id="metadata" error={fieldError('metadata')}>
      {#snippet children(control)}
        <Textarea {...control} name="metadata" class="font-mono" rows={4} value={metadata} />
      {/snippet}
    </Field>
    <FormActions>
      <Button type="submit" size="lg">Save</Button>
    </FormActions>
  </form>
</FormFrame>
