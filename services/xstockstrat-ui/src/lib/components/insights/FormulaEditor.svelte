<script lang="ts">
  import { onMount, tick } from 'svelte';
  import { Textarea, resolvedTheme } from '@hom3lab/tenant-kit-ui';

  // The formula's Python source. The code editor loads in the browser only; until it has, and if it does
  // not, a textarea holds the same text, so the source can always be edited.
  let {
    value = $bindable(''),
    readOnly = false,
    label = 'Formula source',
  }: { value?: string; readOnly?: boolean; label?: string } = $props();

  type Editor = import('monaco-editor/editor/editor.api.js').editor.IStandaloneCodeEditor;
  let host = $state<HTMLDivElement | null>(null);
  let editor = $state.raw<Editor | null>(null);
  let shown = $state(false);

  onMount(() => {
    let gone = false;
    let leave = () => {};
    void (async () => {
      try {
        const [monaco, { default: EditorWorker }] = await Promise.all([
          import('monaco-editor/editor/editor.api.js'),
          import('monaco-editor/editor/editor.worker.js?worker'),
          import('monaco-editor/features/register.all.js'),
          import('monaco-editor/languages/definitions/python/register.js'),
        ]);
        if (gone || !host) return;
        globalThis.MonacoEnvironment = { getWorker: () => new EditorWorker() };
        const theme = () => (resolvedTheme() === 'dark' ? 'vs-dark' : 'vs');
        const typing = host.parentElement?.contains(document.activeElement) ?? false;
        shown = true;
        await tick();
        const made = monaco.editor.create(host, {
          value,
          language: 'python',
          theme: theme(),
          readOnly,
          ariaLabel: label,
          minimap: { enabled: false },
          fontSize: 13,
          // The editor follows its container's width when the page's columns change.
          automaticLayout: true,
        });
        made.onDidChangeModelContent(() => {
          const text = made.getValue();
          if (text !== value) value = text;
        });
        // The page's theme is the root's data-theme or data-resolved, or the device's own while it is auto.
        const again = () => monaco.editor.setTheme(theme());
        const root = new MutationObserver(again);
        root.observe(document.documentElement, {
          attributes: true,
          attributeFilter: ['data-theme', 'data-resolved', 'class'],
        });
        const device = matchMedia('(prefers-color-scheme: dark)');
        device.addEventListener('change', again);
        leave = () => {
          root.disconnect();
          device.removeEventListener('change', again);
          made.dispose();
        };
        if (gone) return leave();
        editor = made;
        if (typing) made.focus();
      } catch {
        shown = false;
      }
    })();
    return () => {
      gone = true;
      leave();
    };
  });

  // A text set from outside (a loaded template) reaches the editor.
  $effect(() => {
    if (editor && editor.getValue() !== value) editor.setValue(value);
  });
  $effect(() => {
    editor?.updateOptions({ readOnly });
  });
</script>

<div data-slot="formula-editor" data-state={editor ? 'ready' : 'plain'}>
  <div
    bind:this={host}
    data-testid="formula-code-editor"
    class={shown ? 'h-80 overflow-hidden rounded-(--radius-compact) border' : 'hidden'}
  ></div>
  {#if !shown}
    <Textarea
      aria-label={label}
      class="min-h-80 font-mono text-(length:--font-size-secondary)"
      spellcheck={false}
      autocomplete="off"
      readonly={readOnly}
      bind:value
    />
  {/if}
</div>
