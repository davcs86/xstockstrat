'use client';

import { Unplug } from 'lucide-react';

import { Badge } from '@/components/ui/badge';

export const BROKER_UNREACHABLE_LABEL = 'Broker unreachable';

/** Marks an account the platform has blocked because its broker cannot be read (feature 390). */
export function BrokerUnreachableBadge({ iconOnly }: { iconOnly?: boolean }) {
  return (
    <Badge variant="warning" aria-label={BROKER_UNREACHABLE_LABEL} data-testid="broker-unreachable">
      <Unplug />
      {!iconOnly && BROKER_UNREACHABLE_LABEL}
    </Badge>
  );
}
