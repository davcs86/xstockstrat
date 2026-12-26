<script lang="ts">
  import {
    Alert,
    Button,
    FormActions,
    FormCancel,
    FormFrame,
    PageHeader,
  } from '@hom3lab/tenant-kit-ui';
  import { BrokerType } from '@xstockstrat/proto/common/v1/common_pb';
  import {
    EMPTY_CREDENTIALS,
    buildCredentialsJson,
    credentialErrors,
    type CredentialState,
  } from '@/lib/accountCredentials';
  import { APP_NAME } from '@/lib/app';
  import { tradingClient } from '@/lib/browserClients/tradingClient';
  import { brokerLabel } from '@/lib/brokers';
  import { useAccountState } from '@/lib/client/accountState.svelte';
  import { recordForm } from '@/lib/client/recordForm.svelte';
  import AccountNotice from '@/lib/components/trader/AccountNotice.svelte';
  import CredentialFields from '@/lib/components/trader/CredentialFields.svelte';
  import { accountMode } from '@/lib/tradingMode';

  // Replaces an account's stored keys. Nothing stored is ever shown: every field starts empty.
  let { data } = $props();
  const BACK = '/trader/accounts';
  const accounts = useAccountState();
  const account = $derived(accounts.accountOf(data.accountId));
  const blocked = $derived(accountMode(account) === 'live' ? accounts.liveBlockedReason : null);

  let creds = $state<CredentialState>({ ...EMPTY_CREDENTIALS });
  let errors = $state<Partial<Record<keyof CredentialState, string>>>({});

  const form = recordForm(() => ({
    validate: () => {
      errors = account ? credentialErrors(account.brokerType, creds) : {};
      return !!account && !blocked && Object.keys(errors).length === 0;
    },
    back: BACK,
    invalidate: [],
    save: async () => {
      await tradingClient.updateBrokerAccountCredentials({
        accountId: data.accountId,
        credentialsJson: buildCredentialsJson(account!.brokerType, creds),
      });
      await accounts.refreshAccounts();
    },
    saved: 'Keys saved',
  }));
</script>

<FormFrame documentTitle="Edit keys · {APP_NAME}">
  {#snippet chrome()}
    <PageHeader
      title={account ? `Edit ${account.displayName} keys` : 'Edit keys'}
      back={{ href: BACK, label: 'Broker Accounts' }}
    />
  {/snippet}
  {#if !account && accounts.status === 'failed'}
    <AccountNotice what="the account" />
  {:else if !account && accounts.status === 'ready'}
    <Alert.Root variant="destructive">
      <Alert.Description>Account not found</Alert.Description>
    </Alert.Root>
  {:else if !account}
    <p class="text-muted-foreground">Loading account…</p>
  {:else if account.brokerType === BrokerType.OFFLINE || !account.isActive}
    <Alert.Root>
      <Alert.Description>This account has no keys to update.</Alert.Description>
    </Alert.Root>
  {:else}
    <form method="POST" novalidate class="flex flex-col gap-3.5" onsubmit={form.submit}>
      <p class="text-(length:--font-size-secondary) text-muted-foreground">
        Enter new {brokerLabel(account.brokerType)} secrets to replace the stored ones. They are validated
        against the broker on save.
        {#if account.brokerType === BrokerType.IBKR}
          Rotating requires all seven values, including the three key files (signature key,
          encryption key and DH prime) from IBKR's OAuth self-service portal.
        {/if}
      </p>
      <CredentialFields brokerType={account.brokerType} bind:creds {errors} />
      {#if blocked}<p class="text-(length:--font-size-secondary) text-muted-foreground">
          {blocked}
        </p>{/if}
      <FormActions>
        <Button
          type="submit"
          size="lg"
          class="flex-1"
          disabled={!form.ready || !!blocked}
          aria-busy={form.busy}
        >
          Save keys
        </Button>
        <FormCancel href={BACK} />
      </FormActions>
    </form>
  {/if}
</FormFrame>
