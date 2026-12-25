'use client';

import { useEffect, useState } from 'react';
import { useAccountContext } from '@/context/AccountContext';
import { EmptyState } from '@/components/shared/EmptyState';
import { Skeleton } from '@/components/ui/skeleton';
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group';
import { MODE_LABEL, type AccountMode } from '@/lib/tradingMode';

/**
 * A page's Paper/Live selection: Live when any active account is live, else Paper. It stays `null`
 * (so no result query runs) until an accounts list has loaded or the user chooses by hand.
 */
export function useInsightsMode(): [AccountMode | null, (mode: AccountMode) => void] {
  const { accounts, accountsStatus } = useAccountContext();
  const [mode, setMode] = useState<AccountMode | null>(null);
  useEffect(() => {
    if (accountsStatus !== 'ready') return;
    setMode((prev) => prev ?? (accounts.some((a) => a.isActive && !a.isPaper) ? 'live' : 'paper'));
  }, [accounts, accountsStatus]);
  return [mode, setMode];
}

/** The one Paper/Live control of the /insights pages; results are never shown for both at once. */
export function TradingModeToggle({
  value,
  onChange,
}: {
  value: AccountMode | null;
  onChange: (mode: AccountMode) => void;
}) {
  return (
    <ToggleGroup
      type="single"
      variant="outline"
      aria-label="Trading mode"
      value={value ?? ''}
      onValueChange={(v) => {
        if (v === 'paper' || v === 'live') onChange(v);
      }}
    >
      <ToggleGroupItem value="paper">{MODE_LABEL.paper}</ToggleGroupItem>
      <ToggleGroupItem value="live">{MODE_LABEL.live}</ToggleGroupItem>
    </ToggleGroup>
  );
}

/** Stands in for a page's results while no mode is selected. */
export function TradingModePrompt() {
  const { accountsStatus } = useAccountContext();
  if (accountsStatus === 'loading') return <Skeleton className="h-24 w-full" />;
  return (
    <EmptyState
      title="Choose Paper or Live"
      description="Results are shown for one trading mode at a time."
    />
  );
}
