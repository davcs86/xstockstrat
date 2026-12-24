<script lang="ts">
  import { goto } from '$app/navigation';
  import { page } from '$app/state';
  import { Alert, Page } from '@hom3lab/tenant-kit-ui';
  import { APP_NAME } from '@/lib/app';
  import { useDeleteFormula, useFormula, useUpdateFormula } from '@/lib/client/useFormulas';
  import Breadcrumb from '@/lib/components/Breadcrumb.svelte';
  import FormulaWorkspace from '@/lib/components/insights/FormulaWorkspace.svelte';
  import { errMessage } from '@/lib/errMessage';

  const id = $derived(page.params.id ?? '');
  const formulaQuery = useFormula(() => id);
  const update = useUpdateFormula();
  const remove = useDeleteFormula();
  const formula = $derived(formulaQuery.data);
</script>

<svelte:head><title>{formula?.name ?? 'Formula'} · {APP_NAME}</title></svelte:head>

<Page.Root width="fluid">
  {#if formulaQuery.isLoading}
    <p class="text-(length:--font-size-secondary) text-muted-foreground">Loading formula…</p>
  {:else if !formula}
    <Alert.Root variant="destructive">
      <Alert.Description>Formula not found.</Alert.Description>
    </Alert.Root>
  {:else}
    <Breadcrumb
      label="Formula path"
      items={[{ label: 'Formulas', href: '/insights/formulas' }, { label: formula.name }]}
    />
    <!-- Keyed by the formula: another formula starts from its own values, not from the edits of this one. -->
    {#key formula.formulaId}
      <FormulaWorkspace
        mode="edit"
        {formula}
        saving={update.isPending}
        saveError={update.error ? errMessage(update.error) : null}
        onSave={(values) => update.mutate({ formulaId: id, ...values })}
        onDelete={() =>
          remove.mutate(
            { formulaId: id, userId: '' },
            { onSuccess: () => void goto('/insights/formulas') },
          )}
        deleting={remove.isPending}
      />
    {/key}
  {/if}
</Page.Root>
