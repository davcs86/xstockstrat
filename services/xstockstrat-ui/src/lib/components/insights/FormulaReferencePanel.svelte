<script lang="ts">
  import { Badge, Button, Card, Tabs } from '@hom3lab/tenant-kit-ui';
  import X from '@lucide/svelte/icons/x';
  import {
    AVAILABLE_LIBRARIES,
    FORBIDDEN,
    FORMULA_TEMPLATES,
    INPUT_CONTRACT,
    OUTPUT_CONTRACT,
    PARAMS_CONTRACT,
    SANDBOX_LIMITS,
    type FormulaTemplate,
  } from './formulaReference';

  // What a formula author needs beside the editor: the data and result contract, the importable libraries,
  // the sandbox's limits, and starters to load.
  let {
    onLoadTemplate,
    onClose,
  }: { onLoadTemplate: (template: FormulaTemplate) => void; onClose: () => void } = $props();

  let tab = $state('contract');
  const muted = 'text-muted-foreground';
  const well = 'rounded-(--radius-compact) bg-muted p-2';
</script>

<Card.Root data-testid="formula-reference">
  <Card.Header class="flex flex-row items-center justify-between gap-2">
    <Card.Title level={2}>Reference</Card.Title>
    <Button
      variant="ghost"
      size="icon"
      aria-label="Hide reference"
      title="Hide reference"
      onclick={onClose}
    >
      <X aria-hidden="true" />
    </Button>
  </Card.Header>
  <Card.Content>
    <Tabs.Root bind:value={tab}>
      <Tabs.List aria-label="Reference">
        <Tabs.Trigger value="contract">Contract</Tabs.Trigger>
        <Tabs.Trigger value="libraries">Libraries</Tabs.Trigger>
        <Tabs.Trigger value="limits">Limits</Tabs.Trigger>
        <Tabs.Trigger value="templates">Templates</Tabs.Trigger>
      </Tabs.List>
      <div class="pt-3 text-(length:--font-size-secondary)">
        <Tabs.Content value="contract">
          <div class="flex flex-col gap-3">
            <div>
              <p class="font-mono">data →</p>
              <p class={muted}>{INPUT_CONTRACT}</p>
            </div>
            <div>
              <p class="font-mono">params →</p>
              <p class={muted}>{PARAMS_CONTRACT}</p>
            </div>
            <div>
              <p class="font-mono">→ result</p>
              <p class={muted}>{OUTPUT_CONTRACT}</p>
            </div>
            <div class={well}>
              <p class="text-(length:--font-size-meta-sm) font-semibold {muted}">Blocked</p>
              <p class="mt-1 flex flex-wrap gap-1">
                {#each FORBIDDEN as name (name)}
                  <code
                    class="rounded-(--radius-xs) bg-background px-1 text-(length:--font-size-meta) text-destructive"
                  >
                    {name}
                  </code>
                {/each}
              </p>
            </div>
          </div>
        </Tabs.Content>
        <Tabs.Content value="libraries">
          <div class="flex flex-col gap-3">
            {#each AVAILABLE_LIBRARIES as library (library.name)}
              <div>
                <p class="flex flex-wrap items-center gap-2">
                  <Badge class="tone-info">{library.name}</Badge>
                  <code class="text-(length:--font-size-meta) {muted}">{library.importAs}</code>
                </p>
                <p class="mt-1 {muted}">{library.blurb}</p>
                <pre
                  class="{well} mt-1 overflow-x-auto text-(length:--font-size-meta)">{library.examples.join(
                    '\n',
                  )}</pre>
              </div>
            {/each}
          </div>
        </Tabs.Content>
        <Tabs.Content value="limits">
          <div class="flex flex-col gap-2">
            {#each SANDBOX_LIMITS as limit (limit.label)}
              <div class={well}>
                <p class="flex items-center justify-between gap-2">
                  <span class="font-semibold">{limit.label}</span>
                  <span class="tabular-nums">{limit.value}</span>
                </p>
                <p class={muted}>{limit.note}</p>
              </div>
            {/each}
          </div>
        </Tabs.Content>
        <Tabs.Content value="templates">
          <div class="flex flex-col gap-2">
            <p class={muted}>
              Load a starter into the editor, Parameters, and Outputs cells. This replaces the
              current code, parameters, and outputs.
            </p>
            {#each FORMULA_TEMPLATES as template (template.id)}
              <div class="rounded-(--radius-compact) border p-2">
                <p class="flex items-center justify-between gap-2">
                  <span class="font-semibold">{template.label}</span>
                  <Button variant="outline" onclick={() => onLoadTemplate(template)}>
                    Load<span class="sr-only"> {template.label}</span>
                  </Button>
                </p>
                <p class="mt-1 {muted}">{template.description}</p>
              </div>
            {/each}
          </div>
        </Tabs.Content>
      </div>
    </Tabs.Root>
  </Card.Content>
</Card.Root>
