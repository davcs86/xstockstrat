import { TradingMode as PbTradingMode } from '@xstockstrat/proto/common/v1/common_pb';

/** Paper or live is a property of each broker account (feature 390), never of the deployment. */
export type AccountMode = 'paper' | 'live';

/** An unknown mode (`null`) maps to UNSPECIFIED so the server resolves it, never PAPER. */
export function toPbTradingMode(mode: AccountMode | null): PbTradingMode {
  return mode === 'live'
    ? PbTradingMode.LIVE
    : mode === 'paper'
      ? PbTradingMode.PAPER
      : PbTradingMode.UNSPECIFIED;
}

/** The mode a broker account was registered in; `null` when no account is given. */
export function accountMode(account: { isPaper: boolean } | null | undefined): AccountMode | null {
  return account ? (account.isPaper ? 'paper' : 'live') : null;
}

/** The mode stored on an order or portfolio; `null` when the server did not state one. */
export function modeFromPb(mode: PbTradingMode | undefined): AccountMode | null {
  return mode === PbTradingMode.LIVE ? 'live' : mode === PbTradingMode.PAPER ? 'paper' : null;
}

export const MODE_LABEL: Record<AccountMode, string> = { paper: 'Paper', live: 'Live' };

export const LIVE_OFF_REASON = 'Live trading is not enabled on this deployment';
export const LIVE_ROLE_REASON = 'Your role cannot trade live accounts';

/** Why live actions are unavailable, or `null`. An unknown switch (`null`) reads as off. */
export function liveBlockedReason(
  liveTradingEnabled: boolean | null,
  canTrade: boolean,
): string | null {
  if (liveTradingEnabled !== true) return LIVE_OFF_REASON;
  return canTrade ? null : LIVE_ROLE_REASON;
}
