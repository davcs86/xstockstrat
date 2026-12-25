<script lang="ts">
  import { goto } from '$app/navigation';
  import { Alert, Button, EmptyState, RowList } from '@hom3lab/tenant-kit-ui';
  import {
    TEMPLATE_KIND_LABEL,
    instanceHref,
    needsBearer,
    useInstantiateTemplate,
    useTemplates,
    type CatalogKind,
  } from '@/lib/client/useTemplates';
  import { errMessage } from '@/lib/errMessage';

  // The templates of one kind. Using one makes a private copy and goes to it: at one tap, or through a form
  // page for an MCP source, which needs the person's own bearer.
  let { kind }: { kind: CatalogKind } = $props();

  const templates = useTemplates(() => kind);
  const instantiate = useInstantiateTemplate();
  const label = $derived(TEMPLATE_KIND_LABEL[kind].toLowerCase());
  const rows = $derived(templates.data ?? []);
</script>

<div class="flex flex-col gap-3">
  {#if instantiate.error}
    <Alert.Root variant="destructive">
      <Alert.Description>{errMessage(instantiate.error)}</Alert.Description>
    </Alert.Root>
  {/if}
  {#if templates.isLoading}
    <p class="text-(length:--font-size-secondary) text-muted-foreground">
      Loading {label} templates…
    </p>
  {:else if templates.error}
    <Alert.Root variant="destructive">
      <Alert.Description>{TEMPLATE_KIND_LABEL[kind]} templates unavailable</Alert.Description>
    </Alert.Root>
  {:else if rows.length === 0}
    <EmptyState
      title="No {label} templates yet"
      description="Admins publish templates here; using one makes a private copy you own."
    />
  {:else}
    <RowList.Root aria-label="{TEMPLATE_KIND_LABEL[kind]} templates">
      {#each rows as row (row.template.meta?.templateId)}
        {@const meta = row.template.meta}
        {@const templateId = meta?.templateId ?? ''}
        {@const name = meta?.name || templateId}
        <RowList.Row title={name}>
          {#snippet detail()}
            {#if meta?.description}<span>{meta.description}</span>{/if}
            <span class="font-mono">v{meta?.version ?? 0}</span>
          {/snippet}
          {#if needsBearer(row)}
            <Button
              variant="outline"
              href="/insights/templates/{encodeURIComponent(templateId)}/use"
              data-drawer="Use template {name}"
            >
              Use template<span class="sr-only"> {name}</span>
            </Button>
          {:else}
            <Button
              variant="outline"
              disabled={instantiate.isPending}
              onclick={() =>
                instantiate.mutate(
                  { kind, templateId },
                  { onSuccess: (id) => void goto(instanceHref(kind, id)) },
                )}
            >
              {instantiate.isPending && instantiate.variables?.templateId === templateId
                ? 'Creating…'
                : 'Use template'}<span class="sr-only"> {name}</span>
            </Button>
          {/if}
        </RowList.Row>
      {/each}
    </RowList.Root>
  {/if}
</div>
