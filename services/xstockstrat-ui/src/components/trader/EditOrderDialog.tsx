'use client';
import { useEffect, useRef, useState } from 'react';
import type { Order } from '@xstockstrat/proto/trading/v1/trading_pb';
import {
  OrderStatus,
  TimeInForce as PbTimeInForce,
} from '@xstockstrat/proto/trading/v1/trading_pb';
import { BrokerType } from '@xstockstrat/proto/common/v1/common_pb';
import { ConnectError } from '@connectrpc/connect';
import { useAccountContext } from '@/context/AccountContext';
import { useReplaceOrder } from '@/hooks/useReplaceOrder';
import { modeFromPb } from '@/lib/tradingMode';
import { Sheet, SheetContent, SheetHeader, SheetTitle } from '../ui/sheet';
import { Input } from '../ui/input';
import { Button } from '../ui/button';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '../ui/select';
import { TIF_LABEL } from './orderShared';
import { Alert, AlertDescription } from '../ui/alert';
import { TradingModeBadge } from '../shared/TradingModeBadge';
import { LiveConfirmDialog } from './LiveConfirmDialog';

type ReplaceOrderRequest = Parameters<ReturnType<typeof useReplaceOrder>['mutate']>[0];

interface EditOrderDialogProps {
  order: Order | null;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}

// Edits a working order's qty / limit price / stop price / TIF via ReplaceOrder. Broker-agnostic —
// the service routes by broker_type, so no Alpaca/IBKR branch here. A zero/empty field means "leave unchanged".
export function EditOrderDialog({ order, open, onOpenChange }: EditOrderDialogProps) {
  const { mutate: replaceOrder, isPending } = useReplaceOrder();
  const { accounts, liveBlockedReason } = useAccountContext();
  const [qty, setQty] = useState('');
  const [limitPrice, setLimitPrice] = useState('');
  const [stopPrice, setStopPrice] = useState('');
  // Always a concrete TIF (design constraint): pre-filled from the order's current value,
  // falling back to DAY for a legacy UNSPECIFIED. The select never offers UNSPECIFIED.
  const [timeInForce, setTimeInForce] = useState<PbTimeInForce>(PbTimeInForce.DAY);
  const [error, setError] = useState('');
  // The request shown in the live confirm dialog, frozen when the dialog opens.
  const [frozen, setFrozen] = useState<ReplaceOrderRequest | null>(null);
  // Guards the one send per confirmation against a double click on Confirm.
  const confirmSent = useRef(false);

  // Keyed on the order id, not the object: a value typed for one order must never reach another,
  // and a refreshed copy of the same order must not wipe what is being typed.
  const orderId = order?.orderId;
  const orderTif = order?.timeInForce;
  const typedFor = useRef<string | undefined>(undefined);
  useEffect(() => {
    if (!orderId || typedFor.current === orderId) return;
    typedFor.current = orderId;
    setQty('');
    setLimitPrice('');
    setStopPrice('');
    setError('');
    setFrozen(null);
    setTimeInForce(
      orderTif === undefined || orderTif === PbTimeInForce.UNSPECIFIED
        ? PbTimeInForce.DAY
        : orderTif,
    );
  }, [orderId, orderTif]);

  if (!order) return null;

  const isPartial = order.status === OrderStatus.PARTIALLY_FILLED;
  const accountName =
    accounts.find((a) => a.id === order.accountId)?.displayName ?? order.accountId;
  const orderMode = modeFromPb(order.tradingMode);
  // Only an order that is neither offline nor paper can spend real money: it takes the confirm step.
  const needsLiveConfirm = order.brokerType !== BrokerType.OFFLINE && orderMode !== 'paper';
  const blockedReason = orderMode === 'live' ? liveBlockedReason : null;

  const send = (request: ReplaceOrderRequest) => {
    setError('');
    replaceOrder(request, {
      onSuccess: () => {
        setQty('');
        setLimitPrice('');
        setStopPrice('');
        onOpenChange(false);
      },
      onError: (err) => {
        setError(
          err instanceof ConnectError ? (err as ConnectError).rawMessage : (err as Error).message,
        );
      },
    });
  };

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    if (blockedReason) return;
    const request: ReplaceOrderRequest = {
      orderId: order.orderId,
      qty: qty ? parseFloat(qty) : 0,
      limitPrice: limitPrice ? parseFloat(limitPrice) : 0,
      stopPrice: stopPrice ? parseFloat(stopPrice) : 0,
      // The dialog always sends a concrete TIF (pre-filled from the order); never UNSPECIFIED.
      timeInForce: timeInForce,
    };
    if (needsLiveConfirm) {
      confirmSent.current = false;
      setFrozen(request);
      return;
    }
    send(request);
  };

  const handleConfirm = () => {
    if (!frozen || confirmSent.current) return;
    confirmSent.current = true;
    send(frozen);
    setFrozen(null);
  };

  // Current → new for each field the frozen request changes.
  const changes: { label: string; from: string; to: string }[] = frozen
    ? [
        ...(Number(frozen.qty) > 0
          ? [{ label: 'Quantity', from: String(order.qty), to: String(frozen.qty) }]
          : []),
        ...(Number(frozen.limitPrice) > 0
          ? [
              {
                label: 'Limit price',
                from: order.limitPrice ? String(order.limitPrice) : '—',
                to: String(frozen.limitPrice),
              },
            ]
          : []),
        ...(Number(frozen.stopPrice) > 0
          ? [
              {
                label: 'Stop price',
                from: order.stopPrice ? String(order.stopPrice) : '—',
                to: String(frozen.stopPrice),
              },
            ]
          : []),
        ...(frozen.timeInForce !== undefined && frozen.timeInForce !== order.timeInForce
          ? [
              {
                label: 'Time in force',
                from: TIF_LABEL[order.timeInForce] ?? '—',
                to: TIF_LABEL[frozen.timeInForce] ?? '—',
              },
            ]
          : []),
      ]
    : [];

  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent>
        <SheetHeader>
          <SheetTitle>Edit order {order.symbol}</SheetTitle>
        </SheetHeader>
        <form onSubmit={handleSubmit} className="space-y-3 mt-4">
          <p className="flex items-center gap-2 text-sm" data-testid="edit-order-account">
            <span className="font-medium">{accountName}</span>
            <TradingModeBadge mode={orderMode} />
          </p>
          <p className="text-xs text-muted-foreground">
            Leave a field blank to keep its current value.
            {isPartial &&
              ' This order is partially filled — the quantity adjusts the remaining amount.'}
          </p>
          <label className="block text-xs font-medium text-muted-foreground">
            Quantity {`(current: ${order.qty})`}
            <Input
              type="number"
              min="0"
              step="any"
              placeholder="New quantity"
              value={qty}
              onChange={(e) => setQty(e.target.value)}
            />
          </label>
          <label className="block text-xs font-medium text-muted-foreground">
            Limit price {order.limitPrice ? `(current: ${order.limitPrice})` : ''}
            <Input
              type="number"
              min="0"
              step="any"
              placeholder="New limit price"
              value={limitPrice}
              onChange={(e) => setLimitPrice(e.target.value)}
            />
          </label>
          <label className="block text-xs font-medium text-muted-foreground">
            Stop price {order.stopPrice ? `(current: ${order.stopPrice})` : ''}
            <Input
              type="number"
              min="0"
              step="any"
              placeholder="New stop price"
              value={stopPrice}
              onChange={(e) => setStopPrice(e.target.value)}
            />
          </label>
          <label className="block text-xs font-medium text-muted-foreground">
            Time in force {`(current: ${TIF_LABEL[order.timeInForce] ?? '—'})`}
            <Select
              value={String(timeInForce)}
              onValueChange={(v) => setTimeInForce(Number(v) as PbTimeInForce)}
            >
              <SelectTrigger aria-label="Time in force">
                <SelectValue>{TIF_LABEL[timeInForce]}</SelectValue>
              </SelectTrigger>
              <SelectContent>
                <SelectItem value={String(PbTimeInForce.DAY)}>Day</SelectItem>
                <SelectItem value={String(PbTimeInForce.GTC)}>GTC</SelectItem>
                <SelectItem value={String(PbTimeInForce.IOC)}>IOC</SelectItem>
                <SelectItem value={String(PbTimeInForce.FOK)}>FOK</SelectItem>
                <SelectItem value={String(PbTimeInForce.OPG)}>OPG</SelectItem>
                <SelectItem value={String(PbTimeInForce.CLS)}>CLS</SelectItem>
              </SelectContent>
            </Select>
          </label>
          {error && (
            <Alert variant="destructive">
              <AlertDescription>{error}</AlertDescription>
            </Alert>
          )}
          <div className="flex gap-2 justify-end pt-2">
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              Cancel
            </Button>
            <Button type="submit" disabled={isPending || !!blockedReason}>
              {isPending ? 'Saving…' : 'Save changes'}
            </Button>
          </div>
          {blockedReason && (
            <p className="text-xs text-muted-foreground" data-testid="edit-blocked-reason">
              {blockedReason}
            </p>
          )}
        </form>
        <LiveConfirmDialog
          open={frozen !== null}
          title="Change live order?"
          accountName={accountName}
          pending={isPending}
          onConfirm={handleConfirm}
          onCancel={() => setFrozen(null)}
        >
          <p className="font-mono font-semibold text-foreground">{order.symbol}</p>
          {changes.length === 0 ? (
            <p>No field changes.</p>
          ) : (
            <ul className="space-y-1" data-testid="live-edit-changes">
              {changes.map((c) => (
                <li key={c.label}>
                  {c.label}: {c.from} → {c.to}
                </li>
              ))}
            </ul>
          )}
        </LiveConfirmDialog>
      </SheetContent>
    </Sheet>
  );
}
