<script lang="ts">
  import { untrack } from 'svelte';
  import type { HTMLInputAttributes } from 'svelte/elements';
  import { Input } from '@hom3lab/tenant-kit-ui';
  import { parseSignedDecimal } from '@/lib/formulaParameters';

  // A number a list editor holds as a number. The typed text is kept here, so "-" or "1." can be typed on
  // the way to a value; the text follows `value` only when it changes from outside.
  let {
    value,
    onChange,
    fallback = Number.NaN,
    ...rest
  }: Pick<
    HTMLInputAttributes,
    'id' | 'class' | 'placeholder' | 'disabled' | 'aria-label' | 'aria-describedby' | 'aria-invalid'
  > & {
    value: number;
    onChange: (next: number) => void;
    /** What a text that is no number gives. */
    fallback?: number;
  } = $props();

  const show = (n: number) => (Number.isFinite(n) ? String(n) : '');
  let text = $state(untrack(() => show(value)));
  let emitted = untrack(() => value);
  $effect(() => {
    if (Object.is(value, emitted)) return;
    emitted = value;
    text = show(value);
  });

  function typed(event: Event & { currentTarget: HTMLInputElement }) {
    text = event.currentTarget.value;
    const parsed = parseSignedDecimal(text);
    emitted = Number.isFinite(parsed) ? parsed : fallback;
    onChange(emitted);
  }
</script>

<Input {...rest} inputmode="decimal" autocomplete="off" value={text} oninput={typed} />
