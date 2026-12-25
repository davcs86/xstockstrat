import { describe, expect, it } from 'vitest';
import { navModel } from '@hom3lab/tenant-kit-ui';
import { HOME_HREF, NAV, navFor } from './nav';

const current = (pathname: string, isAdmin = true) =>
  navModel(navFor(isAdmin), pathname)
    .side.filter((item) => item.kind === 'link' && item.current)
    .map((item) => item.label);

describe('nav', () => {
  it('keeps the five groups in order', () => {
    expect([...new Set(NAV.map((entry) => entry.group))]).toEqual([
      'Decide',
      'Discover',
      'Engine',
      'Book',
      'Settings',
    ]);
  });

  it('makes Opportunities, Exposure and Orders the phone tabs', () => {
    expect(navModel(navFor(false), HOME_HREF).tabs.map((tab) => tab.label)).toEqual([
      'Opportunities',
      'Exposure',
      'Orders',
    ]);
  });

  it('hides the admin entries from everyone else', () => {
    const labels = navFor(false).map((entry) => entry.label);
    expect(labels).not.toContain('Users');
    expect(labels).not.toContain('Backfills');
    expect(labels).not.toContain('Signal sources (admin)');
    expect(navFor(true)).toHaveLength(NAV.length);
  });

  it('marks one entry, the one whose section covers most of the path', () => {
    expect(current('/trader')).toEqual(['Trader home']);
    expect(current('/trader/positions/AAPL')).toEqual(['Exposure']);
    expect(current('/trader/orders/new')).toEqual(['Orders']);
    expect(current('/trader/accounts')).toEqual(['Accounts']);
    expect(current('/insights')).toEqual(['Insights home']);
    expect(current('/insights/strategies/abc/edit')).toEqual(['Strategies']);
    expect(current('/config-ui/trading')).toEqual(['Config']);
    expect(current('/config-ui/users')).toEqual(['Users']);
    expect(current('/accounts/notifications/a1')).toEqual(['Notifications']);
  });

  it('links to each page once', () => {
    const hrefs = NAV.map((entry) => entry.href);
    expect(new Set(hrefs).size).toBe(hrefs.length);
  });
});
