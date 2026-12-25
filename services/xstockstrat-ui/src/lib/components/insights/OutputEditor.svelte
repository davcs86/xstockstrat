<script lang="ts">
  import { Button, Input } from '@hom3lab/tenant-kit-ui';
  import ArrowDown from '@lucide/svelte/icons/arrow-down';
  import ArrowUp from '@lucide/svelte/icons/arrow-up';
  import X from '@lucide/svelte/icons/x';
  import { listEditor } from '@/lib/client/listEditor.svelte';
  import RepeatableRowList from '@/lib/components/RepeatableRowList.svelte';
  import { emptyOutput, type OutputDraft } from '@/lib/formulaOutputs';

  // A formula's declared output series beyond the implicit `value`. Each is a rule operand
  // `<ref_name>.<name>`, and the sandbox requires the formula to emit every one of them.
  let { value, onChange }: { value: OutputDraft[]; onChange: (next: OutputDraft[]) => void } =
    $props();

  const list = listEditor(
    () => value,
    (next) => onChange(next),
    emptyOutput,
  );
</script>

<div class="flex flex-col gap-3">
  <p class="text-(length:--font-size-meta) text-muted-foreground">
    The primary <code class="text-foreground">value</code> series is always available. Declare
    additional series your formula returns (e.g. <code class="text-foreground">upper</code>) to
    reference them in strategy rules as <code class="text-foreground">ref.series</code>.
  </p>
  <RepeatableRowList
    items={value}
    onAdd={list.add}
    addLabel="Add output"
    onUpdate={list.update}
    onRemove={list.remove}
    onMove={list.move}
  >
    {#snippet row(output, i, ctx)}
      <div class="flex flex-wrap items-center gap-2">
        <Input
          class="min-w-0 flex-1 basis-32"
          aria-label="output name {i}"
          placeholder="name (e.g. upper)"
          autocomplete="off"
          value={output.name}
          oninput={(event) => ctx.update({ name: event.currentTarget.value })}
        />
        <Input
          class="min-w-0 flex-1 basis-32"
          aria-label="output description {i}"
          placeholder="description"
          autocomplete="off"
          value={output.description}
          oninput={(event) => ctx.update({ description: event.currentTarget.value })}
        />
        <Button
          type="button"
          variant="ghost"
          size="icon"
          aria-label="move output up {i}"
          title="Move up"
          disabled={i === 0}
          onclick={() => ctx.move?.(-1)}
        >
          <ArrowUp aria-hidden="true" />
        </Button>
        <Button
          type="button"
          variant="ghost"
          size="icon"
          aria-label="move output down {i}"
          title="Move down"
          disabled={i === value.length - 1}
          onclick={() => ctx.move?.(1)}
        >
          <ArrowDown aria-hidden="true" />
        </Button>
        <Button
          type="button"
          variant="ghost"
          size="icon"
          aria-label="remove output {i}"
          title="Remove"
          onclick={ctx.remove}
        >
          <X aria-hidden="true" />
        </Button>
      </div>
    {/snippet}
  </RepeatableRowList>
</div>
