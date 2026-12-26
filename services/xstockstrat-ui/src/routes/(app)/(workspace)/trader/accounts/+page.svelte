<script lang="ts">
  import {
    Alert,
    Badge,
    Button,
    EmptyState,
    Page,
    PageHeader,
    RowList,
    openDrawer,
  } from '@hom3lab/tenant-kit-ui';
  import Plus from '@lucide/svelte/icons/plus';
  import { createMutation } from '@tanstack/svelte-query';
  import { BrokerType } from '@xstockstrat/proto/common/v1/common_pb';
  import { CredentialStatus, type BrokerAccount } from '@xstockstrat/proto/trading/v1/trading_pb';
  import { APP_NAME } from '@/lib/app';
  import { tradingClient } from '@/lib/browserClients/tradingClient';
  import { brokerLabel } from '@/lib/brokers';
  import { useAccountState } from '@/lib/client/accountState.svelte';
  import { useIsAdmin } from '@/lib/client/useLiveStrategies';
  import BrokerUnreachableBadge from '@/lib/components/BrokerUnreachableBadge.svelte';
  import CredentialStatusBadge from '@/lib/components/CredentialStatusBadge.svelte';
  import EnumBadge from '@/lib/components/EnumBadge.svelte';
  import FilterToolbar from '@/lib/components/FilterToolbar.svelte';
  import HaltBadge from '@/lib/components/HaltBadge.svelte';
  import RowMenu, { type RowAction } from '@/lib/components/RowMenu.svelte';
  import TradingModeBadge from '@/lib/components/TradingModeBadge.svelte';
  import AccountNotice from '@/lib/components/trader/AccountNotice.svelte';
  import { errMessage } from '@/lib/errMessage';
  import { HALT_SOURCE } from '@/lib/opportunityShared';
  import { accountMode } from '@/lib/tradingMode';

  // The person's broker accounts: register one, replace its keys, resume a halted one (admins), deregister.
  const ALL = 'all';
  const BROKER_FILTER: Record<string, BrokerType> = {
    alpaca: BrokerType.ALPACA,
    ibkr: BrokerType.IBKR,
    offline: BrokerType.OFFLINE,
  };
  const STATUS_FILTER: Record<string, CredentialStatus> = {
    ok: CredentialStatus.OK,
    unknown: CredentialStatus.UNKNOWN,
    invalid: CredentialStatus.INVALID,
  };

  const accounts = useAccountState();
  const admin = useIsAdmin();

  let search = $state('');
  let brokerFilter = $state(ALL);
  let activeFilter = $state(ALL);
  let statusFilter = $state(ALL);
  const filtered = $derived(
    accounts.accounts.filter(
      (a) =>
        a.displayName.toLowerCase().includes(search.toLowerCase()) &&
        (brokerFilter === ALL || a.brokerType === BROKER_FILTER[brokerFilter]) &&
        (activeFilter === ALL || a.isActive === (activeFilter === 'active')) &&
        (statusFilter === ALL || a.credentialStatus === STATUS_FILTER[statusFilter]),
    ),
  );
  const filtering = $derived(
    search !== '' || brokerFilter !== ALL || activeFilter !== ALL || statusFilter !== ALL,
  );
  function clearFilters() {
    search = '';
    brokerFilter = activeFilter = statusFilter = ALL;
  }

  // Each tells its own failure, above the list.
  const resume = createMutation(() => ({
    mutationFn: async (accountId: string) => {
      // The answer carries the account whole: the halt clears before the list is read again.
      const { account } = await tradingClient.resumeAccount({ accountId });
      if (account) await accounts.applyAccountUpdate(account);
      await accounts.refreshAccounts();
    },
    meta: { errorHandled: true },
  }));
  const remove = createMutation(() => ({
    mutationFn: async (accountId: string) => {
      await tradingClient.deregisterBrokerAccount({ accountId });
      const left = await accounts.refreshAccounts();
      // A list read that failed still names the removed account.
      if (accounts.selectedAccountId === accountId) {
        accounts.selectedAccountId = left.find((a) => a.isActive && a.id !== accountId)?.id ?? null;
      }
    },
    meta: { errorHandled: true },
  }));
  const failure = $derived(resume.error ?? remove.error);

  const canResume = (account: BrokerAccount) => admin.data && account.halted;
  const hasKeys = (account: BrokerAccount) => account.brokerType !== BrokerType.OFFLINE;
  /** Why a live account's own actions are off: keys need the trade role too, a resume only the switch. */
  const blockedReason = (account: BrokerAccount): string | null =>
    accountMode(account) !== 'live' || !account.isActive
      ? null
      : hasKeys(account)
        ? accounts.liveBlockedReason
        : canResume(account)
          ? accounts.switchBlockedReason
          : null;

  const actionsFor = (account: BrokerAccount): RowAction[] => [
    // An offline account has no keys.
    ...(!hasKeys(account)
      ? []
      : [
          {
            label: 'Edit keys',
            disabled: accountMode(account) === 'live' && !!accounts.liveBlockedReason,
            onSelect: (from: HTMLElement | null) =>
              void openDrawer(
                `/trader/accounts/${encodeURIComponent(account.id)}/credentials`,
                `Edit ${account.displayName} keys`,
                { from },
              ),
          },
        ]),
    ...(canResume(account)
      ? [
          {
            label: 'Resume',
            disabled:
              resume.isPending ||
              (accountMode(account) === 'live' && !!accounts.switchBlockedReason),
            onSelect: () => resume.mutate(account.id),
            confirm: {
              title: 'Resume account',
              description: `Resume ${account.displayName}? Halt reason: ${account.haltReason}. This clears the halt and re-enables order placement.`,
            },
          },
        ]
      : []),
    {
      label: 'Remove',
      destructive: true,
      disabled: remove.isPending,
      onSelect: () => remove.mutate(account.id),
      confirm: {
        title: 'Deregister account',
        description: `Deregister ${account.displayName}? In-flight orders will complete but no new orders can be placed.`,
      },
    },
  ];
</script>

<svelte:head><title>Broker Accounts · {APP_NAME}</title></svelte:head>

<Page.Root>
  <PageHeader title="Broker Accounts">
    {#snippet actions()}
      <Button href="/trader/accounts/new" data-drawer="Add account">
        <Plus aria-hidden="true" />Add account
      </Button>
    {/snippet}
  </PageHeader>
  {#if failure}
    <Alert.Root variant="destructive">
      <Alert.Description>{errMessage(failure)}</Alert.Description>
    </Alert.Root>
  {/if}

  <h2 class="font-semibold">
    Registered Accounts
    {#if filtering}
      <span class="text-(length:--font-size-secondary) font-normal text-muted-foreground">
        ({filtered.length} of {accounts.accounts.length})
      </span>
    {/if}
  </h2>
  <FilterToolbar
    search={{ value: search, onChange: (v) => (search = v), label: 'Search by name…' }}
    filters={[
      {
        value: brokerFilter,
        onValueChange: (v) => (brokerFilter = v),
        ariaLabel: 'Broker',
        options: [
          { value: ALL, label: 'All brokers' },
          { value: 'alpaca', label: 'Alpaca' },
          { value: 'ibkr', label: 'IBKR' },
          { value: 'offline', label: 'Offline' },
        ],
      },
      {
        value: activeFilter,
        onValueChange: (v) => (activeFilter = v),
        ariaLabel: 'State',
        options: [
          { value: ALL, label: 'All states' },
          { value: 'active', label: 'Active' },
          { value: 'disabled', label: 'Disabled' },
        ],
      },
      {
        value: statusFilter,
        onValueChange: (v) => (statusFilter = v),
        ariaLabel: 'Status',
        options: [
          { value: ALL, label: 'All statuses' },
          { value: 'ok', label: 'OK' },
          { value: 'unknown', label: 'Unknown' },
          { value: 'invalid', label: 'Invalid' },
        ],
      },
    ]}
    onClear={filtering ? clearFilters : undefined}
  />
  {#if accounts.status !== 'ready'}
    <AccountNotice what="accounts" />
  {:else if accounts.accounts.length === 0}
    <EmptyState title="No accounts registered." />
  {:else if filtered.length === 0}
    <p class="text-muted-foreground">No accounts match the current filters.</p>
  {:else}
    <RowList.Root aria-label="Registered accounts">
      {#each filtered as account (account.id)}
        <RowList.Row title={account.displayName} data-testid="account-row-{account.id}">
          {#snippet detail()}
            <Badge>{brokerLabel(account.brokerType)}</Badge>
            <TradingModeBadge mode={accountMode(account)} />
            {#if !account.isActive}<Badge>Disabled</Badge>{/if}
            <CredentialStatusBadge status={account.credentialStatus} />
            {#if account.brokerUnreachable}<BrokerUnreachableBadge />{/if}
            {#if account.halted}
              <HaltBadge reason={account.haltReason} />
              {#if account.haltReason}<span>{account.haltReason}</span>{/if}
              <EnumBadge render={HALT_SOURCE[account.haltSource]} />
            {/if}
            <span class="font-mono wrap-anywhere">{account.id}</span>
            {#if blockedReason(account)}<span>{blockedReason(account)}</span>{/if}
          {/snippet}
          {#if account.isActive}
            <RowMenu label="Actions for {account.displayName}" actions={actionsFor(account)} />
          {/if}
        </RowList.Row>
      {/each}
    </RowList.Root>
  {/if}
</Page.Root>
