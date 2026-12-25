'use client';

import React from 'react';
import Link from 'next/link';
import { Settings, AlertTriangle } from 'lucide-react';
import { useAccountContext } from '@/context/AccountContext';
import { CredentialStatusBadge } from './CredentialStatusBadge';
import { HaltBadge } from './HaltBadge';
import { BrokerUnreachableBadge } from './BrokerUnreachableBadge';
import { TradingModeBadge } from '../shared/TradingModeBadge';
import { accountMode } from '@/lib/tradingMode';
import { CredentialStatus } from '@xstockstrat/proto/trading/v1/trading_pb';
import { brokerLabel } from '@/lib/brokers';
import { Badge } from '../ui/badge';
import { Button } from '../ui/button';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '../ui/select';

export function AccountSelector() {
  const { accounts, selectedAccountId, setSelectedAccountId } = useAccountContext();
  const activeAccounts = accounts.filter((a) => a.isActive);

  // Surface a warning on the manage-accounts button when any account needs attention — bad keys,
  // halted or blocked — so the user notices without opening the panel, even when collapsed.
  const hasAccountIssue = activeAccounts.some(
    (a) =>
      a.credentialStatus === CredentialStatus.INVALID ||
      a.credentialStatus === CredentialStatus.UNKNOWN ||
      a.halted === true ||
      a.brokerUnreachable === true,
  );
  const selected = activeAccounts.find((a) => a.id === selectedAccountId);

  return (
    <div className="flex items-center gap-1">
      <Select
        value={selectedAccountId ?? ''}
        onValueChange={(id) => setSelectedAccountId(id || null)}
      >
        <SelectTrigger className="w-[120px] sm:w-[180px] h-8 text-xs">
          <SelectValue placeholder="Select account" />
        </SelectTrigger>
        <SelectContent>
          {activeAccounts.map((account) => (
            <SelectItem key={account.id} value={account.id}>
              <span className="flex items-center gap-1">
                {account.credentialStatus === CredentialStatus.INVALID && (
                  <AlertTriangle className="h-3 w-3 text-destructive" />
                )}
                {account.halted === true && <HaltBadge iconOnly reason={account.haltReason} />}
                {account.displayName}
                <Badge variant="secondary" className="text-[10px] px-1 py-0 h-4">
                  {brokerLabel(account.brokerType)}
                </Badge>
                <TradingModeBadge mode={accountMode(account)} />
                {account.brokerUnreachable === true && <BrokerUnreachableBadge />}
              </span>
            </SelectItem>
          ))}
        </SelectContent>
      </Select>

      {selected && <CredentialStatusBadge status={selected.credentialStatus} />}

      {/* Gear is desktop-only — on mobile accounts are reached via the nav → Accounts to keep the
          header from overflowing the phone frame. */}
      <Button
        variant="ghost"
        size="icon"
        className="hidden sm:inline-flex h-8 w-8 relative"
        asChild
        aria-label="Manage accounts"
      >
        <Link href="/trader/accounts">
          <Settings className="h-4 w-4" />
          {hasAccountIssue && (
            // no clean shadcn-primitive fit — Badge's box model is sized for padded text
            <span className="absolute -top-0.5 -right-0.5 h-2 w-2 rounded-full bg-destructive" />
          )}
        </Link>
      </Button>
    </div>
  );
}
