import { TradingMode as PbTradingMode } from '@xstockstrat/proto/common/v1/common_pb';

/** What an account trades with; unknown until its environment is read. */
export type EnvironmentMode = 'paper' | 'live';

/** An unknown environment (`null`) maps to UNSPECIFIED so the server resolves the mode, never PAPER. */
export function toPbTradingMode(mode: EnvironmentMode | null): PbTradingMode {
  return mode === 'live'
    ? PbTradingMode.LIVE
    : mode === 'paper'
      ? PbTradingMode.PAPER
      : PbTradingMode.UNSPECIFIED;
}
