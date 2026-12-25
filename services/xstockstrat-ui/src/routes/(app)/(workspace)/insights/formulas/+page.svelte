<script lang="ts">
  import {
    Alert,
    Badge,
    Button,
    Card,
    Field,
    Input,
    Page,
    PageHeader,
  } from '@hom3lab/tenant-kit-ui';
  import Plus from '@lucide/svelte/icons/plus';
  import type { FormulaDefinition } from '@xstockstrat/proto/indicators/v1/indicators_pb';
  import { APP_NAME } from '@/lib/app';
  import { useFormulas } from '@/lib/client/useFormulas';
  import DataTable, { type Column } from '@/lib/components/DataTable.svelte';
  import { SYSTEM_FORMULA_AUTHOR } from '@/lib/components/insights/FormulaWorkspace.svelte';

  const PAGE = 50;
  const formulasQuery = useFormulas(() => ({ pageSize: PAGE }));
  let search = $state('');

  const formulas = $derived(formulasQuery.data?.formulas ?? []);
  const filtered = $derived.by(() => {
    const q = search.trim().toLowerCase();
    if (!q) return formulas;
    return formulas.filter((f) =>
      [f.name, f.description, f.author].some((text) => text.toLowerCase().includes(q)),
    );
  });

  const created = (f: FormulaDefinition) => f.createdAt?.seconds ?? 0n;
  const columns: Column<FormulaDefinition>[] = [
    { key: 'name', header: 'Name', sort: (a, b) => a.name.localeCompare(b.name) },
    {
      key: 'author',
      header: 'Author',
      value: (f) => f.author,
      sort: (a, b) => a.author.localeCompare(b.author),
    },
    {
      key: 'created',
      header: 'Created',
      numeric: true,
      value: (f) => (created(f) ? new Date(Number(created(f)) * 1000).toLocaleDateString() : '—'),
      sort: (a, b) => Number(created(a) - created(b)),
    },
  ];
</script>

<svelte:head><title>Formulas · {APP_NAME}</title></svelte:head>

<Page.Root>
  <PageHeader
    title="Formulas"
    description="Custom indicator formulas. Open one to edit and test it, or create a new one — the editor includes a reference panel with the data contract, available libraries, and starter templates."
  >
    {#snippet actions()}
      <Button href="/insights/formulas/new">
        <Plus aria-hidden="true" />
        New Formula
      </Button>
    {/snippet}
  </PageHeader>

  <Field label="Search formulas">
    {#snippet children(control)}
      <Input
        {...control}
        type="search"
        placeholder="Search by name, description, or author"
        bind:value={search}
      />
    {/snippet}
  </Field>

  {#if formulasQuery.isLoading}
    <p class="text-(length:--font-size-secondary) text-muted-foreground">Loading formulas…</p>
  {:else if formulasQuery.error}
    <Alert.Root variant="destructive">
      <Alert.Description>Failed to load formulas</Alert.Description>
    </Alert.Root>
  {:else if formulasQuery.data}
    <Card.Root>
      <Card.Content>
        <DataTable
          label="Formulas"
          {columns}
          rows={filtered}
          key={(f) => f.formulaId}
          pageSize={PAGE}
          newer="Previous"
          older="Next"
          empty={formulas.length === 0
            ? 'No formulas yet. Click New Formula to create one.'
            : 'No formulas match your search.'}
        >
          {#snippet cell(formula, column)}
            {#if column.key === 'name'}
              <div class="flex max-w-88 flex-col">
                <span class="flex flex-wrap items-center gap-2">
                  <a
                    href="/insights/formulas/{formula.formulaId}"
                    class="inline-flex min-h-11 min-w-11 items-center font-semibold text-primary-ink hover:underline"
                  >
                    {formula.name}
                  </a>
                  {#if formula.author === SYSTEM_FORMULA_AUTHOR}<Badge>System</Badge>{/if}
                  {#if formula.origin?.updateAvailable}
                    <Badge class="tone-info">Update available</Badge>
                  {/if}
                </span>
                {#if formula.description}
                  <span class="text-muted-foreground">{formula.description}</span>
                {/if}
              </div>
            {:else}
              <span class="text-muted-foreground">{column.value?.(formula)}</span>
            {/if}
          {/snippet}
        </DataTable>
      </Card.Content>
    </Card.Root>
  {/if}
</Page.Root>
