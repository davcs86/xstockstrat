import { BrokerType, TradingMode as PbTradingMode } from '@xstockstrat/proto/common/v1/common_pb';

/** What an account trades with: real money or not. A property of the account, never of the deployment. */
export type AccountMode = 'paper' | 'live';

/** An unknown mode (`null`) maps to UNSPECIFIED so the server resolves or refuses it, never PAPER. */
export function toPbTradingMode(mode: AccountMode | null): PbTradingMode {
  return mode === 'live'
    ? PbTradingMode.LIVE
    : mode === 'paper'
      ? PbTradingMode.PAPER
      : PbTradingMode.UNSPECIFIED;
}

export function accountMode(account: { isPaper: boolean } | undefined): AccountMode | null {
  return account ? (account.isPaper ? 'paper' : 'live') : null;
}

/** What the insights pages open on: live as soon as one active account trades live. */
export function defaultResultsMode(
  accounts: readonly { isPaper: boolean; isActive: boolean }[],
): AccountMode {
  return accounts.some((account) => account.isActive && !account.isPaper) ? 'live' : 'paper';
}

/** The mode a stored order or portfolio states; `null` when it states none, which is never read as paper. */
export function orderMode(tradingMode: PbTradingMode): AccountMode | null {
  return tradingMode === PbTradingMode.LIVE
    ? 'live'
    : tradingMode === PbTradingMode.PAPER
      ? 'paper'
      : null;
}

/** From the order, else from its account; an order that neither can tell is treated as a broker's. */
export function orderIsOffline(
  order: { brokerType: BrokerType },
  account: { brokerType: BrokerType } | undefined,
): boolean {
  return (order.brokerType || account?.brokerType) === BrokerType.OFFLINE;
}

// The first sentence is the service's own refusal.
export const LIVE_OFF_REASON = 'Live trading is not enabled on this deployment';
export const ROLE_REASON = 'Your role cannot trade live accounts';
export const CHECKING_LIVE_REASON = 'Checking whether live trading is available…';

/** Why the deployment blocks a live control. `undefined` is a read not answered yet; a failed one is `false`. */
export function switchBlockedReason(liveTradingEnabled: boolean | undefined): string | null {
  if (liveTradingEnabled === undefined) return CHECKING_LIVE_REASON;
  return liveTradingEnabled ? null : LIVE_OFF_REASON;
}

/** Why the deployment or the person's role blocks a live control. */
export function liveBlockedReason(
  liveTradingEnabled: boolean | undefined,
  canTrade: boolean | undefined,
): string | null {
  const reason = switchBlockedReason(liveTradingEnabled);
  if (reason) return reason;
  if (canTrade === undefined) return CHECKING_LIVE_REASON;
  return canTrade ? null : ROLE_REASON;
}
