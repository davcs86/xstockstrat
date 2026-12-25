import { getContext, setContext } from 'svelte';
import { browser } from '$app/env';
import { TradingMode } from '@xstockstrat/proto/common/v1/common_pb';
import type { BrokerAccount } from '@xstockstrat/proto/trading/v1/trading_pb';
import { tradingClient } from '@/lib/browserClients/tradingClient';
import type { EnvironmentMode } from '@/lib/tradingMode';

/** The person's broker accounts, the one selected and the deployment's mode, for every /trader page and sheet. */
export class AccountState {
  accounts = $state<BrokerAccount[]>([]);
  selectedAccountId = $state<string | null>(null);
  /** Fixed per deployment; `null` until read, and never assumed to be paper. */
  environmentMode = $state<EnvironmentMode | null>(null);
  #started = false;

  /** Reads once, in the browser, when the first trader page or sheet asks. */
  start(): void {
    if (this.#started || !browser) return;
    this.#started = true;
    void this.refreshAccounts();
    void this.#readEnvironment();
  }

  refreshAccounts = async (): Promise<void> => {
    try {
      const { accounts } = await tradingClient.listBrokerAccounts({});
      this.accounts = accounts;
      this.selectedAccountId ??= accounts.find((account) => account.isActive)?.id ?? null;
    } catch {
      // Not fatal: what was read before stays.
    }
  };

  /** Replaces one account's row from a response that carries it whole, so the page is right before any refetch. */
  applyAccountUpdate = (account: BrokerAccount): void => {
    if (!account?.id) throw new Error('applyAccountUpdate: missing account.id');
    this.accounts = this.accounts.map((a) => (a.id === account.id ? account : a));
  };

  async #readEnvironment(): Promise<void> {
    try {
      const { tradingMode } = await tradingClient.getTradingEnvironment({});
      this.environmentMode = tradingMode === TradingMode.LIVE ? 'live' : 'paper';
    } catch {
      // Not fatal: the mode stays unknown.
    }
  }
}

const KEY = Symbol('account state');

/** Called by the signed-in layout, above the shell: a sheet's page renders outside any segment layout. */
export function provideAccountState(): AccountState {
  return setContext(KEY, new AccountState());
}

export function useAccountState(): AccountState {
  const state = getContext<AccountState | undefined>(KEY);
  if (!state) throw new Error('useAccountState must be used under the signed-in layout');
  state.start();
  return state;
}
