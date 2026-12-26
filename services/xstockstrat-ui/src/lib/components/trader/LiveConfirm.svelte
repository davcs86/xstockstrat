<script lang="ts">
  import { onDestroy, type Snippet } from 'svelte';
  import { AlertDialog } from '@hom3lab/tenant-kit-ui';

  // Asks before real money moves. Draw it after and outside the form; `ask` answers once, and any way out
  // but Confirm is a no.
  let {
    title,
    blockedReason,
    children,
  }: { title: string; blockedReason: string | null; children: Snippet } = $props();

  let open = $state(false);
  let answer: ((yes: boolean) => void) | undefined;

  function settle(yes: boolean) {
    open = false;
    answer?.(yes);
    answer = undefined;
  }

  export function ask(): Promise<boolean> {
    settle(false);
    open = true;
    return new Promise((resolve) => (answer = resolve));
  }

  onDestroy(() => settle(false));
</script>

<AlertDialog.Root {open} onOpenChange={(next) => !next && settle(false)}>
  <AlertDialog.Content>
    <AlertDialog.Header>
      <AlertDialog.Title>{title}</AlertDialog.Title>
      <AlertDialog.Description>
        Check it before you confirm: this can move real money.
      </AlertDialog.Description>
    </AlertDialog.Header>
    {@render children()}
    {#if blockedReason}<p class="text-muted-foreground">{blockedReason}</p>{/if}
    <AlertDialog.Footer>
      <AlertDialog.Action disabled={!!blockedReason} onclick={() => settle(true)}>
        Confirm
      </AlertDialog.Action>
      <AlertDialog.Cancel>Cancel</AlertDialog.Cancel>
    </AlertDialog.Footer>
  </AlertDialog.Content>
</AlertDialog.Root>
