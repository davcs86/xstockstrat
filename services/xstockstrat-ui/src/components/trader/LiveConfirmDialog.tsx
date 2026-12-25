'use client';

import React from 'react';
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '../ui/alert-dialog';
import { TradingModeBadge } from '../shared/TradingModeBadge';

/**
 * The one confirmation step before a request that can spend real money (a live broker order or a
 * change to one). The caller freezes the request before opening and sends it once on confirm.
 */
export function LiveConfirmDialog({
  open,
  title,
  accountName,
  pending,
  onConfirm,
  onCancel,
  children,
}: {
  open: boolean;
  title: string;
  accountName: string;
  /** True while the confirmed request is in flight: Confirm cannot be pressed again. */
  pending: boolean;
  onConfirm: () => void;
  onCancel: () => void;
  /** What will be sent: side, quantity, symbol, type and price, or current → new values. */
  children: React.ReactNode;
}) {
  return (
    <AlertDialog
      open={open}
      onOpenChange={(next) => {
        if (!next) onCancel();
      }}
    >
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{title}</AlertDialogTitle>
          <AlertDialogDescription asChild>
            <div className="space-y-2">
              <div className="flex items-center gap-2">
                <TradingModeBadge mode="live" />
                <span className="font-medium text-foreground">{accountName}</span>
              </div>
              {children}
            </div>
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel disabled={pending}>Cancel</AlertDialogCancel>
          <AlertDialogAction
            disabled={pending}
            onClick={(e) => {
              e.preventDefault();
              onConfirm();
            }}
          >
            Confirm
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}
