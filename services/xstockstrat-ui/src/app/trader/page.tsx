'use client';
import { Suspense } from 'react';
import { AppShell } from '@/components/trader/AppShell';
import { OrderForm } from '@/components/trader/OrderForm';
import { OrderBook } from '@/components/trader/OrderBook';
import { PortfolioPanel } from '@/components/trader/PortfolioPanel';
import { ChartPanel } from '@/components/trader/ChartPanel';
import { LiveStrategiesPanel } from '@/components/trader/LiveStrategiesPanel';
import { useIsAdmin } from '@/hooks/useLiveStrategies';

export default function TradingDashboard() {
  const { data: isAdmin } = useIsAdmin();

  return (
    <AppShell>
      <div className="p-4 sm:p-6 space-y-4">
        <div className="grid grid-cols-1 md:grid-cols-12 gap-4">
          <div className="md:col-span-3">
            <PortfolioPanel />
          </div>
          <div className="md:col-span-4 order-3 md:order-none">
            {/* Suspense boundary: OrderForm reads useSearchParams (the ?symbol quick-trade
                deep link), which Next.js requires to be wrapped to keep the page prerenderable. */}
            <Suspense fallback={null}>
              <OrderForm />
            </Suspense>
          </div>
          <div className="md:col-span-5 order-2 md:order-none">
            <OrderBook />
          </div>
        </div>
        <ChartPanel />
        <LiveStrategiesPanel isAdmin={isAdmin ?? false} />
      </div>
    </AppShell>
  );
}
