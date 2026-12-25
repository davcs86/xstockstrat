<script lang="ts">
  import {
    Alert,
    Badge,
    Button,
    Field,
    FormActions,
    FormCancel,
    FormFrame,
    Input,
    Label,
    NativeSelect,
    PageHeader,
    Switch,
    Textarea,
  } from '@hom3lab/tenant-kit-ui';
  import { APP_NAME } from '@/lib/app';
  import { recordForm } from '@/lib/client/recordForm.svelte';
  import { SYSTEM_SOURCE_OWNER, useOwnSignalSources } from '@/lib/client/useOwnSignalSources';
  import {
    useManageSignalSource,
    useRegisterMcpClientSource,
  } from '@/lib/client/useSignalSourceMutations';
  import Skeleton from '@/lib/components/Skeleton.svelte';
  import {
    EMPTY_SOURCE_FORM,
    SOURCE_TYPES,
    formFromSource,
    isAttachmentType,
    isAuthWebsiteType,
    isEmailType,
    isLinkedEmailType,
    isMcpClientType,
    isMediatedType,
    isWebsiteType,
    manageRequestOf,
    sourceOf,
    validateSourceForm,
    type SourceFormErrors,
    type SourceFormState,
  } from '@/lib/signalSourceForm';

  // Registers a source of the person's own, or edits one (`slug`). A secret is never read back: an edit that
  // types none keeps the stored one, and an MCP client's bearer is stored as an encrypted secret first.
  let { slug }: { slug?: string } = $props();
  const isNew = $derived(slug === undefined);
  const back = '/insights/signal-sources';
  const title = $derived(isNew ? 'Register New Source' : `Edit: ${slug}`);

  const own = useOwnSignalSources();
  const manage = useManageSignalSource();
  const registerMcp = useRegisterMcpClientSource();
  const stored = $derived(
    own.sources.find((s) => s.slug === slug && s.userId !== SYSTEM_SOURCE_OWNER),
  );

  let form = $state<SourceFormState>({ ...EMPTY_SOURCE_FORM });
  let errors = $state<SourceFormErrors>({});
  // Set once, when the source arrives, so a later read of the list never undoes what is typed.
  let seeded = false;
  $effect(() => {
    if (!stored || seeded) return;
    seeded = true;
    form = formFromSource(stored);
  });

  const record = recordForm(() => ({
    validate: () => {
      errors = validateSourceForm(form, isNew);
      return Object.keys(errors).length === 0;
    },
    back,
    invalidate: [['signal-sources'], ['insights-signal-sources']],
    save: (): Promise<unknown> =>
      isNew && isMcpClientType(form.sourceType)
        ? registerMcp.mutateAsync({
            bearerToken: form.bearerToken,
            source: sourceOf(form, true),
          })
        : manage.mutateAsync(manageRequestOf(form, isNew)),
    saved: isNew ? 'Source registered' : 'Source saved',
  }));
</script>

<FormFrame documentTitle="{title} · {APP_NAME}">
  {#snippet chrome()}
    <PageHeader {title} back={{ href: back, label: 'Signal sources' }} />
  {/snippet}
  {#if !isNew && own.query.isError}
    <Alert.Root variant="destructive">
      <Alert.Description>Signal sources unavailable</Alert.Description>
    </Alert.Root>
  {:else if !isNew && own.query.isLoading}
    <Skeleton class="h-64 w-full" />
  {:else if !isNew && !stored}
    <Alert.Root variant="destructive">
      <Alert.Description>You have no source named {slug}.</Alert.Description>
    </Alert.Root>
  {:else}
    <form method="POST" novalidate class="flex flex-col gap-3.5" onsubmit={record.submit}>
      {#if isNew}
        <Field label="Slug">
          {#snippet children(control)}
            <Input
              {...control}
              name="slug"
              autocomplete="off"
              placeholder="e.g. unusual_whales"
              bind:value={form.slug}
            />
          {/snippet}
        </Field>
      {/if}
      <Field label="Display Name">
        {#snippet children(control)}
          <Input
            {...control}
            name="displayName"
            autocomplete="off"
            placeholder="Display name"
            bind:value={form.displayName}
          />
        {/snippet}
      </Field>
      {#if isNew}
        <Field label="Source Type">
          {#snippet children(control)}
            <NativeSelect {...control} name="sourceType" bind:value={form.sourceType}>
              {#each SOURCE_TYPES as type (type)}<option value={type}>{type}</option>{/each}
            </NativeSelect>
          {/snippet}
        </Field>
      {/if}

      {#if isMediatedType(form.sourceType)}
        <Field label="Extraction instructions" error={errors.extractionInstructions}>
          {#snippet children(control)}
            <Textarea
              {...control}
              name="extractionInstructions"
              rows={6}
              placeholder="What an agent should extract from this source, and how to map it to a signal"
              bind:value={form.extractionInstructions}
            />
          {/snippet}
        </Field>
      {:else}
        <Field label="Extractor Module">
          {#snippet children(control)}
            <Input
              {...control}
              name="extractorModule"
              autocomplete="off"
              placeholder="e.g. app.extractors.example_simple_email"
              disabled={!isNew}
              bind:value={form.extractorModule}
            />
          {/snippet}
        </Field>
      {/if}

      <Field
        label="Reliability Weight"
        hint="Ranking multiplier in [0, 1] (default 1.0). Higher weights rank this source's signals higher; 0 effectively ignores the source."
        error={errors.reliabilityWeight}
      >
        {#snippet children(control)}
          <Input
            {...control}
            name="reliabilityWeight"
            inputmode="decimal"
            autocomplete="off"
            bind:value={form.reliabilityWeight}
          />
        {/snippet}
      </Field>

      {#if isEmailType(form.sourceType)}
        <Field label="Sender Patterns (comma-separated)">
          {#snippet children(control)}
            <Input
              {...control}
              name="senderPatterns"
              autocomplete="off"
              placeholder="*@unusualwhales.com, noreply@*"
              bind:value={form.senderPatterns}
            />
          {/snippet}
        </Field>
        <Field label="Subject Patterns (comma-separated)">
          {#snippet children(control)}
            <Input
              {...control}
              name="subjectPatterns"
              autocomplete="off"
              placeholder="Daily Flow, *Alert*"
              bind:value={form.subjectPatterns}
            />
          {/snippet}
        </Field>
        {#if isAttachmentType(form.sourceType)}
          <Field label="Attachment MIME Types (comma-separated)">
            {#snippet children(control)}
              <Input
                {...control}
                name="attachmentMimeTypes"
                autocomplete="off"
                placeholder="application/pdf, text/csv"
                bind:value={form.attachmentMimeTypes}
              />
            {/snippet}
          </Field>
        {/if}
        {#if isLinkedEmailType(form.sourceType)}
          <Field label="URL Patterns (comma-separated)">
            {#snippet children(control)}
              <Input
                {...control}
                name="urlPatterns"
                autocomplete="off"
                placeholder="https://unusualwhales.com/*, https://example.com/signals/*"
                bind:value={form.urlPatterns}
              />
            {/snippet}
          </Field>
        {/if}
      {/if}

      {#if isWebsiteType(form.sourceType)}
        <Field label="URL">
          {#snippet children(control)}
            <Input
              {...control}
              name="url"
              autocomplete="off"
              placeholder="https://example.com/signals"
              bind:value={form.url}
            />
          {/snippet}
        </Field>
        <Field label="Scrape Selector">
          {#snippet children(control)}
            <Input
              {...control}
              name="scrapeSelector"
              autocomplete="off"
              placeholder=".signal-row, #trades-table tr"
              bind:value={form.scrapeSelector}
            />
          {/snippet}
        </Field>
        {#if isAuthWebsiteType(form.sourceType)}
          <Field
            label="Credentials Ref (secret.* key name)"
            hint={isNew ? undefined : 'Leave it empty to keep the stored credentials.'}
          >
            {#snippet children(control)}
              <Input
                {...control}
                name="credentialsRef"
                autocomplete="off"
                placeholder="secret.my_source_credentials"
                bind:value={form.credentialsRef}
              />
            {/snippet}
          </Field>
          {#if form.active && !isNew}<Badge class="tone-info">configured</Badge>{/if}
        {/if}
      {/if}

      {#if isMcpClientType(form.sourceType)}
        <Field label="MCP Endpoint">
          {#snippet children(control)}
            <Input
              {...control}
              name="mcpEndpoint"
              autocomplete="off"
              placeholder="https://mcp.acme.example/mcp"
              bind:value={form.mcpEndpoint}
            />
          {/snippet}
        </Field>
        <Field label="MCP tool name">
          {#snippet children(control)}
            <Input
              {...control}
              name="mcpTool"
              autocomplete="off"
              placeholder="get_signals"
              bind:value={form.mcpTool}
            />
          {/snippet}
        </Field>
        {#if isNew}
          <Field
            label="Bearer Token"
            hint="Stored encrypted at rest and never shown again. Required to register."
            error={errors.bearerToken}
          >
            {#snippet children(control)}
              <Input
                {...control}
                name="bearerToken"
                type="password"
                autocomplete="off"
                placeholder="Enter the MCP bearer token"
                bind:value={form.bearerToken}
              />
            {/snippet}
          </Field>
        {/if}
      {/if}

      <!-- A save of an edit never changes whether the source is active: that is the row's own action. -->
      {#if isNew}
        <div class="flex items-center gap-2">
          <Switch id="source-active" bind:checked={form.active} />
          <Label for="source-active">Active</Label>
          <span class="text-(length:--font-size-secondary) text-muted-foreground">
            {form.active ? 'On' : 'Off'}
          </span>
        </div>
      {/if}

      <FormActions>
        <Button
          type="submit"
          size="lg"
          class="flex-1"
          disabled={!record.ready}
          aria-busy={record.busy}
        >
          {isNew ? 'Register' : 'Save'}
        </Button>
        <FormCancel href={back} />
      </FormActions>
    </form>
  {/if}
</FormFrame>
