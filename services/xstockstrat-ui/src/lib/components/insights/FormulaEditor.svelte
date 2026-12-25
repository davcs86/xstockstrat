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
  const DARK_THEME = 'page-dark';

  // A token's colour as six sRGB hex digits, which is how the editor takes a colour: a canvas reads it.
  function tokenHex(at: Element, token: string): string | undefined {
    const value = getComputedStyle(at).getPropertyValue(token).trim();
    const probe = Object.assign(document.createElement('canvas'), {
      width: 1,
      height: 1,
    }).getContext('2d');
    if (!value || !probe) return undefined;
    probe.fillStyle = value;
    probe.fillRect(0, 0, 1, 1);
    const [r, g, b] = probe.getImageData(0, 0, 1, 1).data;
    return [r, g, b].map((channel) => channel.toString(16).padStart(2, '0')).join('');
  }
  let frame = $state<HTMLDivElement | null>(null);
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
        // vs-dark's comments are under 4.5:1 on its background; they take the page's muted text.
        const theme = () => {
          if (resolvedTheme() !== 'dark') return 'vs';
          const comment = tokenHex(document.documentElement, '--muted-foreground');
          monaco.editor.defineTheme(DARK_THEME, {
            base: 'vs-dark',
            inherit: true,
            rules: comment ? [{ token: 'comment', foreground: comment }] : [],
            colors: {},
          });
          return DARK_THEME;
        };
        const typing = frame?.contains(document.activeElement) ?? false;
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

<div bind:this={frame} data-slot="formula-editor" data-state={editor ? 'ready' : 'plain'}>
  <!-- The editor is out of the flow: its own fixed width must never hold the column open. -->
  <div
    data-testid="formula-code-editor"
    class={shown ? 'relative h-80 overflow-hidden rounded-(--radius-compact) border' : 'hidden'}
  >
    <div bind:this={host} class="absolute inset-0"></div>
  </div>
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
