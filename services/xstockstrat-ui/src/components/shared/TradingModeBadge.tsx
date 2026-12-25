'use client';

import React from 'react';
import { Badge } from '../ui/badge';
import { MODE_LABEL, type AccountMode } from '@/lib/tradingMode';

/** The mode of one account or order. Renders nothing while the mode is unknown. */
export function TradingModeBadge({
  mode,
  className = 'text-[10px] px-1 py-0 h-4',
}: {
  mode: AccountMode | null;
  className?: string;
}) {
  if (!mode) return null;
  return (
    <Badge variant={mode} className={className} data-testid="trading-mode-badge">
      {MODE_LABEL[mode]}
    </Badge>
  );
}
