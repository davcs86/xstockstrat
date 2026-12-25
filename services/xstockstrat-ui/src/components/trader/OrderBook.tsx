'use client';
import { useMemo } from 'react';
import Link from 'next/link';
import type { ColumnDef } from '@tanstack/react-table';
import type { Order } from '@xstockstrat/proto/trading/v1/trading_pb';
import { ACCOUNTS_LOAD_ERROR, useAccountContext } from '@/context/AccountContext';
import type { AccountMode } from '@/lib/tradingMode';
import { useOrders } from '@/hooks/useOrders';
import { usePortfolio } from '@/hooks/usePortfolio';
import { Card, CardHeader, CardTitle, CardContent } from '../ui/card';
import { DataTable } from '../ui/data-table';
import { Stat } from '../shared/Stat';
import { CardNotice } from '../shared/CardNotice';
import { QueryStateMessages } from '../shared/QueryStateMessages';
import { OrderSideBadge, OrderStatusBadge, formatUsd } from './orderShared';
import { PNL_UNAVAILABLE_LABEL } from '@/lib/portfolioTotals';

// ── OrderBook ──────────────────────────────────────────────────────────────
export function OrderBook() {
  const { selectedAccountId, selectedMode: mode, accountsStatus } = useAccountContext();
  const orders = useOrders(mode, selectedAccountId);
  const { data } = orders;
  const isLoading = orders.isLoading || accountsStatus === 'loading';
  const error = orders.error ?? (accountsStatus === 'failed' ? ACCOUNTS_LOAD_ERROR : null);

  // Referentially-stable `data`/`columns` per TanStack Table's requirement (ledger fails.md
  // 2026-08-08); no other consumer mutates `data.orders` in place, but `useOrders` returns a
  // fresh object on every poll, so the columns array is memoized independently.
  const columns = useMemo<ColumnDef<Order>[]>(
    () => [
      {
        id: 'symbol',
        header: 'Symbol',
        meta: { className: 'font-mono font-semibold' },
        cell: ({ row }) => (
          <Link href={`/trader/orders/${row.original.orderId}`} className="hover:underline">
            {row.original.symbol}
          </Link>
        ),
      },
      {
        id: 'side',
        header: 'Side',
        cell: ({ row }) => <OrderSideBadge side={row.original.side} />,
      },
      {
        accessorKey: 'qty',
        header: 'Qty',
        meta: { className: 'text-right' },
      },
      {
        id: 'filled',
        header: 'Filled',
        accessorFn: (o) => o.filledQty ?? 0,
        meta: { className: 'text-right text-muted-foreground' },
      },
      {
        id: 'avgPrice',
        header: 'Avg Price',
        accessorFn: (o) => o.filledAvgPrice,
        meta: { className: 'text-right hidden sm:table-cell' },
        cell: ({ row }) => formatUsd(row.original.filledAvgPrice),
      },
      {
        id: 'status',
        header: 'Status',
        cell: ({ row }) => (
          <OrderStatusBadge status={row.original.status} intentState={row.original.intentState} />
        ),
      },
    ],
    [],
  );

  return (
    <Card>
      <CardHeader>
        <CardTitle>Orders</CardTitle>
      </CardHeader>
      <CardContent>
        <QueryStateMessages isLoading={isLoading} error={error} errorText="Failed to load orders" />
        {data?.orders && (
          <>
            <DataTable
              columns={columns}
              data={data.orders}
              getRowId={(order) => order.orderId}
              rowClassName={() => 'cursor-pointer hover:bg-accent/40'}
              tableTestId="order-book-table"
            />
            {data.orders.length === 0 && (
              <p className="text-sm text-muted-foreground text-center py-6">
                No {mode ? `${mode} ` : ''}orders
              </p>
            )}
          </>
        )}
      </CardContent>
    </Card>
  );
}

// ── PortfolioSummary ───────────────────────────────────────────────────────
export function PortfolioSummary({ mode }: { mode: AccountMode | null }) {
  const { selectedAccountId } = useAccountContext();
  const { data, isLoading, error } = usePortfolio(mode, selectedAccountId);

  if (isLoading) return <CardNotice>Loading portfolio…</CardNotice>;
  if (error || !data) return <CardNotice variant="error">Portfolio unavailable</CardNotice>;

  const pnlPositive = data.dayPnl >= 0;
  const pnlUnavailable = data.offlineStateUnavailable;

  return (
    <Card>
      <CardHeader>
        <CardTitle>Portfolio</CardTitle>
      </CardHeader>
      <CardContent className="space-y-4">
        <div className="space-y-2">
          <Stat
            label="Equity"
            value={`$${Number(data.equity).toLocaleString('en-US', { minimumFractionDigits: 2 })}`}
          />
          <Stat
            label="Cash"
            value={`$${Number(data.cash).toLocaleString('en-US', { minimumFractionDigits: 2 })}`}
          />
          <Stat
            label="Buying Power"
            value={`$${Number(data.buyingPower).toLocaleString('en-US', { minimumFractionDigits: 2 })}`}
          />
          <Stat
            label="Day P&L"
            value={
              pnlUnavailable
                ? PNL_UNAVAILABLE_LABEL
                : `${pnlPositive ? '+' : ''}$${Number(data.dayPnl).toFixed(2)} (${Number(data.dayPnlPct * 100).toFixed(2)}%)`
            }
            valueClass={
              pnlUnavailable
                ? 'text-muted-foreground'
                : pnlPositive
                  ? 'text-buy'
                  : 'text-destructive'
            }
          />
          <Stat
            label="Total P&L"
            value={pnlUnavailable ? PNL_UNAVAILABLE_LABEL : `$${Number(data.totalPnl).toFixed(2)}`}
          />
        </div>

        {data.positions?.length > 0 && (
          <div>
            <div className="flex items-center justify-between mb-2">
              <p className="text-xs font-semibold text-muted-foreground uppercase tracking-wider">
                Positions
              </p>
              <Link href="/trader/positions" className="text-xs text-primary hover:underline">
                View all →
              </Link>
            </div>
            <div className="space-y-1.5">
              {data.positions.map((pos) => (
                <div key={pos.symbol} className="flex justify-between text-xs">
                  <span className="font-mono font-semibold">{pos.symbol}</span>
                  <span className={pos.unrealizedPnl >= 0 ? 'text-buy' : 'text-destructive'}>
                    {pos.unrealizedPnl >= 0 ? '+' : ''}${Number(pos.unrealizedPnl).toFixed(2)}
                  </span>
                </div>
              ))}
            </div>
          </div>
        )}
      </CardContent>
    </Card>
  );
}
