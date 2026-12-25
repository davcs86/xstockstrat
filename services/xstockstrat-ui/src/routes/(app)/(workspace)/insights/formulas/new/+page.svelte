<script lang="ts">
  import { goto } from '$app/navigation';
  import { Page } from '@hom3lab/tenant-kit-ui';
  import { APP_NAME } from '@/lib/app';
  import { useRegisterFormula } from '@/lib/client/useFormulas';
  import FormulaWorkspace from '@/lib/components/insights/FormulaWorkspace.svelte';
  import { errMessage } from '@/lib/errMessage';

  const register = useRegisterFormula();
</script>

<svelte:head><title>New formula · {APP_NAME}</title></svelte:head>

<Page.Root width="fluid">
  <FormulaWorkspace
    mode="create"
    saving={register.isPending}
    saveError={register.error ? errMessage(register.error) : null}
    onSave={(values) =>
      register.mutate(values, {
        onSuccess: (created) => void goto(`/insights/formulas/${created.formulaId}`),
      })}
  />
</Page.Root>
