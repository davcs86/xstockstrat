<script lang="ts">
  import { Button, NativeSelect } from '@hom3lab/tenant-kit-ui';
  import Settings from '@lucide/svelte/icons/settings';
  import { CredentialStatus } from '@xstockstrat/proto/trading/v1/trading_pb';
  import { brokerLabel } from '@/lib/brokers';
  import { useAccountState } from '@/lib/client/accountState.svelte';
  import { accountMode } from '@/lib/tradingMode';
  import BrokerUnreachableBadge from './BrokerUnreachableBadge.svelte';
  import CredentialStatusBadge from './CredentialStatusBadge.svelte';

  // The header's account choice on /trader pages. An option holds text only, so its mode and state are words;
  // the shell draws the selected account's one mode badge beside this.
  const state = useAccountState();
  const active = $derived(state.accounts.filter((a) => a.isActive));
  const selected = $derived(active.find((a) => a.id === state.selectedAccountId));
  // Bad keys, a halt or an unreachable broker on any account marks the way to the accounts page.
  const hasIssue = $derived(
    active.some(
      (a) =>
        a.credentialStatus === CredentialStatus.INVALID ||
        a.credentialStatus === CredentialStatus.UNKNOWN ||
        a.halted === true ||
        a.brokerUnreachable,
    ),
  );
  const modeWord = (a: (typeof active)[number]) => (accountMode(a) === 'live' ? 'Live' : 'Paper');
  const note = (a: (typeof active)[number]) =>
    (a.credentialStatus === CredentialStatus.INVALID
      ? ' · keys invalid'
      : a.halted === true
        ? ' · halted'
        : '') + (a.brokerUnreachable ? ' · Broker unreachable' : '');
</script>

<div class="flex min-w-0 items-center gap-2">
  <NativeSelect
    aria-label="Account"
    class="max-w-56"
    value={state.selectedAccountId ?? ''}
    onchange={(event) => (state.selectedAccountId = event.currentTarget.value || null)}
  >
    <option value="" disabled>Select account</option>
    {#each active as account (account.id)}
      <option value={account.id}>
        {account.displayName} · {brokerLabel(account.brokerType)} · {modeWord(account)}{note(
          account,
        )}
      </option>
    {/each}
  </NativeSelect>
  {#if selected}<CredentialStatusBadge status={selected.credentialStatus} />{/if}
  {#if selected?.brokerUnreachable}<BrokerUnreachableBadge />{/if}
  <!-- On a phone the accounts page is in More; the row keeps its room. -->
  <Button
    href="/trader/accounts"
    variant="ghost"
    size="icon"
    class="relative max-md:hidden"
    aria-label="Manage accounts"
    title={hasIssue ? 'Manage accounts: an account needs attention' : 'Manage accounts'}
  >
    <Settings aria-hidden="true" />
    {#if hasIssue}
      <span
        data-testid="account-issue"
        class="absolute top-2 right-2 size-2 rounded-(--radius-pill) bg-destructive"
      ></span>
    {/if}
  </Button>
</div>
