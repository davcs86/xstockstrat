'use client';
import React from 'react';
import { PlatformHeader, PLATFORM_SUBNAV } from '../shared/PlatformHeader';
import { AccountSelector } from './AccountSelector';

interface AppShellProps {
  children: React.ReactNode;
}

export function AppShell({ children }: AppShellProps) {
  return (
    <div className="min-h-screen bg-background">
      <PlatformHeader
        segment="trader"
        subNav={PLATFORM_SUBNAV.trader}
        actions={
          <div className="flex items-center gap-2">
            <AccountSelector />
          </div>
        }
      />
      <main tabIndex={-1} className="flex-1 pb-20 sm:pb-0 outline-none">
        {children}
      </main>
    </div>
  );
}
