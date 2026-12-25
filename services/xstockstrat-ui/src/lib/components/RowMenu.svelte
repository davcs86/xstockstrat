<script lang="ts" module>
  /** An action of a row's menu. */
  export type RowAction = {
    /** The item's words, and its accessible name. */
    label: string;
    /** Runs when chosen, after the question when `confirm` is set. `trigger` is `openDrawer`'s `from`. */
    onSelect: (trigger: HTMLElement | null) => void;
    disabled?: boolean;
    destructive?: boolean;
    /** Asks first, in an AlertDialog. Every action that deletes, removes or disconnects sets it. */
    confirm?: { title: string; description: string; confirmLabel?: string; cancelLabel?: string };
  };
</script>

<script lang="ts">
  import { AlertDialog, Menu } from '@hom3lab/tenant-kit-ui';

  // A row's actions that do not fit beside it (kit COMPONENTS §20). The menu closes before the question is
  // asked, so the question stands alone over the page (durable fix-row-menu-stays-open).
  let {
    actions,
    label = 'Actions',
    testId,
    disabled = false,
  }: { actions: RowAction[]; label?: string; testId?: string; disabled?: boolean } = $props();

  let trigger = $state<HTMLElement | null>(null);
  let pending = $state<RowAction | null>(null);

  // A row removed while its trigger holds the focus hands the focus to the page's main region, so it is not
  // lost (durable fix-row-menu-stays-open @AC-4). The blur of a removal comes before the node is gone.
  $effect(() => {
    const button = trigger;
    const main = button?.closest('main');
    if (!button || !main) return;
    const blurred = () =>
      queueMicrotask(() => {
        if (!button.isConnected) main.focus({ preventScroll: true });
      });
    button.addEventListener('blur', blurred);
    return () => button.removeEventListener('blur', blurred);
  });

  function confirmed() {
    const action = pending;
    pending = null;
    action?.onSelect(trigger);
  }
</script>

{#if actions.length > 0}
  <Menu.Root>
    <Menu.Trigger bind:ref={trigger} {label} {disabled} data-testid={testId} />
    <Menu.Content>
      {#each actions as action (action.label)}
        <Menu.Item
          destructive={action.destructive}
          disabled={action.disabled}
          onSelect={() => (action.confirm ? (pending = action) : action.onSelect(trigger))}
        >
          {action.label}
        </Menu.Item>
      {/each}
    </Menu.Content>
  </Menu.Root>
  <AlertDialog.Root
    open={pending !== null}
    onOpenChange={(open) => {
      if (!open) pending = null;
    }}
  >
    {#if pending?.confirm}
      <AlertDialog.Content>
        <AlertDialog.Header>
          <AlertDialog.Title>{pending.confirm.title}</AlertDialog.Title>
          <AlertDialog.Description>{pending.confirm.description}</AlertDialog.Description>
        </AlertDialog.Header>
        <AlertDialog.Footer>
          <AlertDialog.Action
            variant={pending.destructive ? 'destructive' : 'default'}
            onclick={confirmed}
          >
            {pending.confirm.confirmLabel ?? 'Confirm'}
          </AlertDialog.Action>
          <AlertDialog.Cancel>{pending.confirm.cancelLabel ?? 'Cancel'}</AlertDialog.Cancel>
        </AlertDialog.Footer>
      </AlertDialog.Content>
    {/if}
  </AlertDialog.Root>
{/if}
