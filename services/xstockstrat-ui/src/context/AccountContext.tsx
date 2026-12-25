'use client';

import React from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { tradingClient } from '@/lib/browserClients/tradingClient';
import type { BrokerAccount } from '@xstockstrat/proto/trading/v1/trading_pb';
import { TradingMode } from '@xstockstrat/proto/common/v1/common_pb';
import { ACCOUNTS_REFETCH_MS } from '@/hooks/useAccountPortfolios';
import { useCanTrade } from '@/hooks/useLiveStrategies';
import { accountMode, liveBlockedReason, type AccountMode } from '@/lib/tradingMode';

export type { BrokerAccount };

export type EnvironmentMode = 'paper' | 'live';

/** `failed` means no list was ever loaded; a failed refresh keeps the last list and stays `ready`. */
export type AccountsStatus = 'loading' | 'failed' | 'ready';

/** Shown by a page that cannot read anything because no accounts list was ever loaded. */
export const ACCOUNTS_LOAD_ERROR = new Error('Failed to load accounts');

export type AccountContextValue = {
  accounts: BrokerAccount[];
  accountsStatus: AccountsStatus;
  selectedAccountId: string | null;
  setSelectedAccountId: (id: string | null) => void;
  /** The selected account as listed (active or not); undefined while it is not in the list. */
  selectedAccount: BrokerAccount | undefined;
  /** The selected account's own mode; `null` while no listed account is selected. */
  selectedMode: AccountMode | null;
  refreshAccounts: () => Promise<void>;
  /**
   * Optimistically replace one account's row from an authoritative response (e.g. ResumeAccount's
   * full account), so the UI clears in place even if the background refetch fails (feature 179).
   */
  applyAccountUpdate: (account: BrokerAccount) => void;
  /** The deployment's live switch; `null` while it is loading or could not be read. */
  liveTradingEnabled: boolean | null;
  /** Whether the session's role carries the trading scope. */
  canTrade: boolean;
  /** Why live actions are unavailable to this session, or `null`. */
  liveBlockedReason: string | null;
  // Read only by the insights PerformanceDashboard; no /trader code may read it.
  environmentMode: EnvironmentMode | null;
};

export const AccountContext = React.createContext<AccountContextValue | null>(null);

const ACCOUNTS_QUERY_KEY = ['broker-accounts'];
const NO_ACCOUNTS: BrokerAccount[] = [];

export function AccountProvider({ children }: { children: React.ReactNode }) {
  const queryClient = useQueryClient();
  const [selectedAccountId, setSelectedAccountId] = React.useState<string | null>(null);

  const accountsQuery = useQuery({
    queryKey: ACCOUNTS_QUERY_KEY,
    queryFn: async () => (await tradingClient.listBrokerAccounts({})).accounts,
    refetchInterval: ACCOUNTS_REFETCH_MS,
  });
  const environmentQuery = useQuery({
    queryKey: ['trading-environment'],
    queryFn: () => tradingClient.getTradingEnvironment({}),
  });
  const canTrade = useCanTrade().data;

  const loaded = accountsQuery.data;
  const accounts = loaded ?? NO_ACCOUNTS;
  const accountsStatus: AccountsStatus =
    loaded !== undefined ? 'ready' : accountsQuery.isError ? 'failed' : 'loading';

  // Only the first loaded list auto-selects: a later poll must never replace the user's selection.
  const autoSelected = React.useRef(false);
  React.useEffect(() => {
    if (autoSelected.current || loaded === undefined) return;
    autoSelected.current = true;
    setSelectedAccountId((prev) => prev ?? loaded.find((a) => a.isActive)?.id ?? null);
  }, [loaded]);

  const refreshAccounts = React.useCallback(
    () => queryClient.invalidateQueries({ queryKey: ACCOUNTS_QUERY_KEY }),
    [queryClient],
  );

  const applyAccountUpdate = React.useCallback(
    (account: BrokerAccount) => {
      if (!account?.id) throw new Error('applyAccountUpdate: missing account.id');
      queryClient.setQueryData<BrokerAccount[]>(ACCOUNTS_QUERY_KEY, (prev) =>
        prev?.map((a) => (a.id === account.id ? account : a)),
      );
    },
    [queryClient],
  );

  const environment = environmentQuery.data;
  const liveTradingEnabled = environment ? environment.liveTradingEnabled : null;
  const selectedAccount = accounts.find((a) => a.id === selectedAccountId);

  const value: AccountContextValue = {
    accounts,
    accountsStatus,
    selectedAccountId,
    setSelectedAccountId,
    selectedAccount,
    selectedMode: accountMode(selectedAccount),
    refreshAccounts,
    applyAccountUpdate,
    liveTradingEnabled,
    canTrade,
    liveBlockedReason: liveBlockedReason(liveTradingEnabled, canTrade),
    environmentMode: environment
      ? environment.tradingMode === TradingMode.LIVE
        ? 'live'
        : 'paper'
      : null,
  };

  return <AccountContext.Provider value={value}>{children}</AccountContext.Provider>;
}

export function useAccountContext(): AccountContextValue {
  const ctx = React.useContext(AccountContext);
  if (!ctx) throw new Error('useAccountContext must be used within AccountProvider');
  return ctx;
}
