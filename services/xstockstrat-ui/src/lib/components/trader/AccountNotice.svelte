<script lang="ts">
  import { Alert } from '@hom3lab/tenant-kit-ui';
  import { useAccountState } from '@/lib/client/accountState.svelte';

  // What stands in place of an account's rows while no listed account is selected, so its mode is unknown.
  let { what }: { what: string } = $props();
  const accounts = useAccountState();
</script>

{#if accounts.status === 'loading'}
  <p class="text-muted-foreground">Loading accounts…</p>
{:else if accounts.status === 'failed'}
  <Alert.Root variant="destructive">
    <Alert.Description>Failed to load accounts</Alert.Description>
  </Alert.Root>
{:else}
  <p class="text-muted-foreground">Select an account in the header to load {what}.</p>
{/if}
