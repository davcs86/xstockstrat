import { getContext, onMount, setContext } from 'svelte';
import { createQuery, type CreateQueryResult, type QueryClient } from '@tanstack/svelte-query';
import { TradingMode } from '@xstockstrat/proto/common/v1/common_pb';
import type {
  BrokerAccount,
  GetTradingEnvironmentResponse,
} from '@xstockstrat/proto/trading/v1/trading_pb';
import { accountListStatus, type AccountListStatus } from '@/lib/accountListStatus';
import { tradingClient } from '@/lib/browserClients/tradingClient';
import {
  accountMode,
  liveBlockedReason,
  switchBlockedReason,
  type AccountMode,
} from '@/lib/tradingMode';
import { meQueryOptions, type MeResponse } from './useLiveStrategies';

const ACCOUNTS_KEY = ['broker-accounts'];
const POLL_MS = 30_000;
const NO_ACCOUNTS: BrokerAccount[] = [];

/** The person's broker accounts, the one selected, and what may be done with a live one, for every /trader page and sheet. */
export class AccountState {
  selectedAccountId = $state<string | null>(null);
  #started = $state(false);
  #queryClient: QueryClient;
  #accounts: CreateQueryResult<BrokerAccount[]>;
  #environment: CreateQueryResult<GetTradingEnvironmentResponse>;
  #me: CreateQueryResult<MeResponse>;

  // The client is passed in: this is made above the QueryClientProvider.
  constructor(queryClient: QueryClient) {
    this.#queryClient = queryClient;
    const client = () => queryClient;
    this.#accounts = createQuery(
      () => ({
        queryKey: ACCOUNTS_KEY,
        queryFn: async () => (await tradingClient.listBrokerAccounts({})).accounts,
        enabled: this.#started,
        refetchInterval: POLL_MS,
      }),
      client,
    );
    this.#environment = createQuery(
      () => ({
        queryKey: ['trading-environment'],
        queryFn: () => tradingClient.getTradingEnvironment({}),
        enabled: this.#started,
        refetchInterval: (query) => (query.state.data ? false : POLL_MS),
      }),
      client,
    );
    this.#me = createQuery(
      () => ({
        ...meQueryOptions,
        enabled: this.#started,
        refetchInterval: (query) => (query.state.data?.canTrade === undefined ? POLL_MS : false),
      }),
      client,
    );

    // Once, on the first list read: a later poll never changes what the person trades with.
    let chosen = false;
    $effect(() => {
      if (chosen || !this.#accounts.data) return;
      chosen = true;
      this.selectedAccountId ??= this.accounts.find((account) => account.isActive)?.id ?? null;
    });
  }

  /** The reads begin when the first page or sheet that needs an account asks. */
  start(): void {
    this.#started = true;
  }

  get accounts(): BrokerAccount[] {
    return this.#accounts.data ?? NO_ACCOUNTS;
  }

  get status(): AccountListStatus {
    return accountListStatus(!!this.#accounts.data, this.#accounts.errorUpdateCount);
  }

  accountOf(accountId: string | null): BrokerAccount | undefined {
    return this.accounts.find((account) => account.id === accountId);
  }

  get selectedAccount(): BrokerAccount | undefined {
    return this.accountOf(this.selectedAccountId);
  }

  /** `null` while no listed account is selected: nothing may be read or sent for a mode then. */
  get selectedMode(): AccountMode | null {
    return accountMode(this.selectedAccount);
  }

  /** `undefined` until answered; a failed read counts as off. */
  get liveTradingEnabled(): boolean | undefined {
    return this.#environment.data
      ? this.#environment.data.liveTradingEnabled
      : this.#environment.errorUpdateCount > 0
        ? false
        : undefined;
  }

  /** `undefined` until answered; a failed read counts as no. A cue only: the service checks the scope itself. */
  get canTrade(): boolean | undefined {
    return this.#me.data
      ? (this.#me.data.canTrade ?? false)
      : this.#me.errorUpdateCount > 0
        ? false
        : undefined;
  }

  get switchBlockedReason(): string | null {
    return switchBlockedReason(this.liveTradingEnabled);
  }

  get liveBlockedReason(): string | null {
    return liveBlockedReason(this.liveTradingEnabled, this.canTrade);
  }

  /** Read by the performance page only. */
  get environmentMode(): AccountMode | null {
    const environment = this.#environment.data;
    return environment ? (environment.tradingMode === TradingMode.LIVE ? 'live' : 'paper') : null;
  }

  /** Reads the list again and returns it; a failed read keeps, and returns, the last one. */
  refreshAccounts = async (): Promise<BrokerAccount[]> =>
    (await this.#accounts.refetch()).data ?? NO_ACCOUNTS;

  /** Replaces one account's row from a response that carries it whole, so the page is right before any refetch. */
  applyAccountUpdate = async (account: BrokerAccount): Promise<void> => {
    if (!account?.id) throw new Error('applyAccountUpdate: missing account.id');
    // A poll that left before this answer would put the old row back.
    await this.#queryClient.cancelQueries({ queryKey: ACCOUNTS_KEY });
    this.#queryClient.setQueryData<BrokerAccount[]>(ACCOUNTS_KEY, (accounts) =>
      accounts?.map((a) => (a.id === account.id ? account : a)),
    );
  };
}

const KEY = Symbol('account state');

/** Called by the signed-in layout, above the shell: a sheet's page renders outside any segment layout. */
export function provideAccountState(queryClient: QueryClient): AccountState {
  return setContext(KEY, new AccountState(queryClient));
}

export function useAccountState(): AccountState {
  const state = getContext<AccountState | undefined>(KEY);
  if (!state) throw new Error('useAccountState must be used under the signed-in layout');
  onMount(() => state.start());
  return state;
}
