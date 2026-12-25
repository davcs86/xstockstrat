<script lang="ts">
  import {
    Button,
    Field,
    FormActions,
    FormCancel,
    FormFrame,
    Input,
    NativeSelect,
    PageHeader,
    RadioGroup,
  } from '@hom3lab/tenant-kit-ui';
  import { BrokerType, TradingMode } from '@xstockstrat/proto/common/v1/common_pb';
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
  import CredentialFields from '@/lib/components/trader/CredentialFields.svelte';

  // Registers a broker account. The broker checks the keys on save; paper or live is chosen once, here.
  const BACK = '/trader/accounts';
  const BROKERS = [BrokerType.ALPACA, BrokerType.IBKR, BrokerType.OFFLINE];
  const accounts = useAccountState();

  let displayName = $state('');
  let broker = $state(String(BrokerType.ALPACA));
  let creds = $state<CredentialState>({ ...EMPTY_CREDENTIALS });
  // Nothing is preselected: the choice cannot be changed later.
  let mode = $state('');
  let nameError = $state<string>();
  let modeError = $state<string>();
  let errors = $state<Partial<Record<keyof CredentialState, string>>>({});
  const brokerType = $derived(Number(broker) as BrokerType);

  const form = recordForm(() => ({
    validate: () => {
      nameError = displayName.trim() ? undefined : 'Display name is required';
      modeError = !mode
        ? 'Choose paper or live'
        : (mode === 'live' && accounts.liveBlockedReason) || undefined;
      errors = credentialErrors(brokerType, creds);
      return !nameError && !modeError && Object.keys(errors).length === 0;
    },
    back: BACK,
    invalidate: [],
    save: async () => {
      const { account } = await tradingClient.registerBrokerAccount({
        displayName,
        brokerType,
        tradingMode: mode === 'live' ? TradingMode.LIVE : TradingMode.PAPER,
        credentialsJson: buildCredentialsJson(brokerType, creds),
      });
      await accounts.refreshAccounts();
      if (account?.id) accounts.selectedAccountId = account.id;
    },
    saved: 'Account added',
  }));
</script>

<FormFrame documentTitle="Add account · {APP_NAME}">
  {#snippet chrome()}
    <PageHeader title="Add account" back={{ href: BACK, label: 'Broker Accounts' }} />
  {/snippet}
  <form method="POST" novalidate class="flex flex-col gap-3.5" onsubmit={form.submit}>
    <p class="text-(length:--font-size-secondary) text-muted-foreground">
      Register a broker account. Credentials are validated against the broker on save.
    </p>
    <Field label="Display name" error={nameError}>
      {#snippet children(control)}
        <Input {...control} name="displayName" autocomplete="off" bind:value={displayName} />
      {/snippet}
    </Field>
    <Field label="Broker">
      {#snippet children(control)}
        <!-- Another broker's keys are never carried over. -->
        <NativeSelect
          {...control}
          name="brokerType"
          bind:value={broker}
          onchange={() => {
            creds = { ...EMPTY_CREDENTIALS };
            errors = {};
          }}
        >
          {#each BROKERS as choice (choice)}
            <option value={String(choice)}>{brokerLabel(choice)}</option>
          {/each}
        </NativeSelect>
      {/snippet}
    </Field>
    <RadioGroup.Root
      legend="Trading mode"
      name="tradingMode"
      hint={accounts.liveBlockedReason ?? undefined}
      error={modeError}
      bind:value={mode}
    >
      <RadioGroup.Item value="paper">Paper</RadioGroup.Item>
      <RadioGroup.Item value="live" disabled={!!accounts.liveBlockedReason}>Live</RadioGroup.Item>
    </RadioGroup.Root>
    <CredentialFields {brokerType} bind:creds {errors} />
    <FormActions>
      <Button type="submit" size="lg" class="flex-1" disabled={!form.ready} aria-busy={form.busy}>
        Add Account
      </Button>
      <FormCancel href={BACK} />
    </FormActions>
  </form>
</FormFrame>
