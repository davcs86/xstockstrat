'use client';
import { useMemo, useState } from 'react';
import Link from 'next/link';
import type { ColumnDef } from '@tanstack/react-table';
import { AppShell } from '@/components/trader/AppShell';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Badge } from '@/components/ui/badge';
import { StatTile } from '@/components/shared/StatTile';
import { CardNotice } from '@/components/shared/CardNotice';
import { Eyebrow } from '@/components/shared/Eyebrow';
import { DataTable } from '@/components/ui/data-table';
import { useAccountContext } from '@/context/AccountContext';
import { usePortfolios, usePositions } from '@/hooks/usePortfolio';
import { brokerLabel } from '@/lib/brokers';
import { BrokerType } from '@xstockstrat/proto/common/v1/common_pb';
import { fmtUsd, fmtSignedUsd, fmtPct, pnlClass } from '@/lib/money';
import {
  PNL_UNAVAILABLE_LABEL,
  groupPortfoliosByMode,
  sumPortfolioTotals,
} from '@/lib/portfolioTotals';

/**
 * Book → Portfolio: a read-only mirror of what the brokers report — the brokers own the ledger and
 * P&L; xstockstrat never writes to it. Balances per mode + one card per account + the broker-reported
 * positions table, polled at 10s. The valuation source is the broker-authoritative one shared with Exposure.
 */
export default function PortfolioPage() {
  const { accounts, selectedAccountId, selectedMode: mode } = useAccountContext();
  // Every account (null → no account filter), shown grouped by mode.
  const { data: portfoliosData, isLoading, error } = usePortfolios(null);
  const portfolios = portfoliosData?.portfolios ?? [];
  // Broker-reported positions for the selected account (full Position columns).
  const { data: positionsData } = usePositions(mode, selectedAccountId);
  const positions = positionsData?.positions ?? [];

  const [exportError, setExportError] = useState<string | null>(null);

  const accountName = (accountId: string) =>
    accounts.find((a) => a.id === accountId)?.displayName ?? accountId;

  // Paper and live money are never added together: one set of totals per mode.
  const groups = groupPortfoliosByMode(portfolios).map((group) => ({
    ...group,
    totals: sumPortfolioTotals(
      group.portfolios,
      (accountId) => accounts.find((a) => a.id === accountId)?.brokerType === BrokerType.OFFLINE,
    ),
  }));

  type PositionRow = (typeof positions)[number];

  const columns = useMemo<ColumnDef<PositionRow>[]>(
    () => [
      {
        accessorKey: 'symbol',
        header: 'Symbol',
        meta: { className: 'font-mono font-semibold' },
        cell: ({ row }) => (
          <Link
            href={`/trader/positions/${encodeURIComponent(row.original.symbol)}`}
            className="hover:underline"
          >
            {row.original.symbol}
          </Link>
        ),
      },
      {
        id: 'account',
        header: 'Account',
        accessorFn: (p) => accountName(p.accountId),
        meta: { className: 'hidden sm:table-cell text-muted-foreground' },
      },
      {
        accessorKey: 'qty',
        header: 'Qty',
        meta: { className: 'text-right tabular-nums' },
      },
      {
        accessorKey: 'avgEntryPrice',
        header: 'Avg cost',
        meta: { className: 'text-right tabular-nums hidden md:table-cell' },
        cell: ({ row }) => fmtUsd(row.original.avgEntryPrice),
      },
      {
        accessorKey: 'marketValue',
        header: 'Mkt value',
        meta: { className: 'text-right tabular-nums' },
        cell: ({ row }) => fmtUsd(row.original.marketValue),
      },
      {
        accessorKey: 'unrealizedPnl',
        header: 'Unrealized',
        meta: { className: 'text-right tabular-nums' },
        cell: ({ row }) => (
          <span className={pnlClass(row.original.unrealizedPnl)}>
            {fmtSignedUsd(row.original.unrealizedPnl)}
          </span>
        ),
      },
      {
        accessorKey: 'dayPnl',
        header: 'Day P&L',
        meta: { className: 'text-right tabular-nums hidden sm:table-cell' },
        cell: ({ row }) =>
          row.original.offlineStateUnavailable ? (
            <span className="text-muted-foreground">{PNL_UNAVAILABLE_LABEL}</span>
          ) : (
            <span className={pnlClass(row.original.dayPnl)}>
              {fmtSignedUsd(row.original.dayPnl)}
            </span>
          ),
      },
    ],
    [accountName],
  );

  // Export the caller's ledger events (last 90 days). Goes through fetch() (not a bare <a href>) so
  // the session-cookie refresh interceptor applies; the blob feeds a transient download link.
  const onExportEvents = async () => {
    setExportError(null);
    try {
      const end = new Date();
      const start = new Date(end.getTime() - 90 * 24 * 60 * 60 * 1000);
      const qs = new URLSearchParams({ start: start.toISOString(), end: end.toISOString() });
      const res = await fetch(`/trader/api/ledger/export?${qs.toString()}`);
      if (!res.ok) {
        setExportError(`Export failed (HTTP ${res.status})`);
        return;
      }
      const blob = await res.blob();
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = 'ledger-events.ndjson';
      document.body.appendChild(a);
      a.click();
      a.remove();
      URL.revokeObjectURL(url);
    } catch (e) {
      setExportError(`Export failed: ${(e as Error).message}`);
    }
  };

  return (
    <AppShell>
      <div className="mx-auto max-w-6xl px-4 py-6 sm:px-6 space-y-5">
        <div className="flex items-center justify-between flex-wrap gap-3">
          <div>
            <h1 className="text-xl font-bold tracking-tight">Portfolio</h1>
            <p className="text-sm text-muted-foreground mt-1">
              A read-only mirror of what your brokers report — the broker owns the ledger and the
              P&amp;L.
            </p>
          </div>
          <div className="flex items-center gap-2">
            <Button variant="outline" size="sm" onClick={onExportEvents}>
              Export events
            </Button>
            <Button asChild variant="outline" size="sm">
              <Link href="/trader/positions">See risk in Exposure →</Link>
            </Button>
          </div>
        </div>

        {isLoading && <CardNotice>Loading portfolio…</CardNotice>}
        {error && <CardNotice variant="error">Portfolio unavailable</CardNotice>}
        {exportError && <CardNotice variant="error">{exportError}</CardNotice>}

        {!isLoading && !error && portfolios.length > 0 && (
          <>
            {groups.map(({ key, label, portfolios: grouped, totals }) => (
              <section key={key} className="space-y-2" data-testid={`portfolio-group-${key}`}>
                <Eyebrow as="p">{label}</Eyebrow>
                <div className="grid grid-cols-2 overflow-hidden rounded-md border border-border sm:grid-cols-5">
                  <StatTile
                    label="Equity"
                    value={fmtUsd(totals.equity)}
                    sub={`${grouped.length} account${grouped.length === 1 ? '' : 's'}`}
                  />
                  <StatTile
                    label="Cash"
                    value={fmtUsd(totals.cash)}
                    sub={`${((totals.equity ? totals.cash / totals.equity : 0) * 100).toFixed(0)}% of equity`}
                  />
                  <StatTile label="Buying power" value={fmtUsd(totals.buyingPower)} />
                  <StatTile
                    label="Day P&L"
                    value={totals.incomplete ? PNL_UNAVAILABLE_LABEL : fmtSignedUsd(totals.dayPnl)}
                    tone={totals.incomplete ? undefined : totals.dayPnl >= 0 ? 'gain' : 'loss'}
                    sub="blended"
                  />
                  <StatTile
                    label="Total P&L"
                    value={
                      totals.incomplete ? PNL_UNAVAILABLE_LABEL : fmtSignedUsd(totals.totalPnl)
                    }
                    tone={totals.incomplete ? undefined : totals.totalPnl >= 0 ? 'gain' : 'loss'}
                    sub="open + realized"
                  />
                </div>
              </section>
            ))}

            <div className="grid gap-4 md:grid-cols-2">
              {portfolios.map((p) => {
                const acct = accounts.find((a) => a.id === p.accountId);
                // Offline accounts have no account_balances row, so Cash / Buying power / Day P&L /
                // Total P&L would misrepresent as $0 — show only the meaningful fields on their card.
                const isOffline = acct?.brokerType === BrokerType.OFFLINE;
                const pnlUnavailable = p.offlineStateUnavailable;
                return (
                  <Card key={p.portfolioId || p.accountId}>
                    <CardContent className="pt-5 space-y-3">
                      <div className="flex items-center justify-between">
                        <span className="font-semibold">{accountName(p.accountId)}</span>
                        {acct && (
                          <Badge variant="secondary" className="text-[10px]">
                            {brokerLabel(acct.brokerType)}
                          </Badge>
                        )}
                      </div>
                      <dl className="grid grid-cols-2 gap-x-6 gap-y-2 text-sm">
                        <Field label="Equity" value={fmtUsd(p.equity)} />
                        {!isOffline && (
                          <>
                            <Field label="Cash" value={fmtUsd(p.cash)} />
                            <Field
                              label="Buying power"
                              value={p.buyingPower ? fmtUsd(p.buyingPower) : '—'}
                            />
                          </>
                        )}
                        <Field
                          label="Day P&L"
                          value={
                            pnlUnavailable
                              ? PNL_UNAVAILABLE_LABEL
                              : `${fmtSignedUsd(p.dayPnl)} (${fmtPct(p.dayPnlPct)})`
                          }
                          valueClass={pnlUnavailable ? 'text-muted-foreground' : pnlClass(p.dayPnl)}
                        />
                        <Field
                          label="Total P&L"
                          value={
                            pnlUnavailable
                              ? PNL_UNAVAILABLE_LABEL
                              : p.totalPnlPct !== undefined
                                ? `${fmtSignedUsd(p.totalPnl)} (${fmtPct(p.totalPnlPct)})`
                                : fmtSignedUsd(p.totalPnl)
                          }
                          valueClass={
                            pnlUnavailable ? 'text-muted-foreground' : pnlClass(p.totalPnl)
                          }
                        />
                        <Field
                          label="Positions"
                          value={
                            p.positions.length > 0 ? `${p.positions.length} open` : 'flat today'
                          }
                        />
                      </dl>
                    </CardContent>
                  </Card>
                );
              })}
            </div>

            <div>
              <Eyebrow as="p" className="mb-2">
                Positions · reported by broker
              </Eyebrow>
              {positions.length === 0 ? (
                <CardNotice>No open positions in the selected account.</CardNotice>
              ) : (
                <DataTable
                  columns={columns}
                  data={positions}
                  getRowId={(p) => `${p.accountId}-${p.symbol}`}
                />
              )}
            </div>
          </>
        )}

        <p className="text-xs text-muted-foreground" data-testid="ledger-disclaimer">
          Balances refresh every 10s from the broker · xstockstrat never writes to the ledger — the
          broker is the source of truth for positions and P&amp;L.
        </p>
      </div>
    </AppShell>
  );
}

function Field({
  label,
  value,
  valueClass,
}: {
  label: string;
  value: string;
  valueClass?: string;
}) {
  return (
    <div className="flex flex-col">
      <Eyebrow as="dt">{label}</Eyebrow>
      <dd className={`tabular-nums ${valueClass ?? ''}`}>{value}</dd>
    </div>
  );
}
