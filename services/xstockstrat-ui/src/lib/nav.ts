import type { NavEntry } from '@hom3lab/tenant-kit-ui';
import Activity from '@lucide/svelte/icons/activity';
import AppWindow from '@lucide/svelte/icons/app-window';
import Bell from '@lucide/svelte/icons/bell';
import BookOpen from '@lucide/svelte/icons/book-open';
import Briefcase from '@lucide/svelte/icons/briefcase';
import ChartLine from '@lucide/svelte/icons/chart-line';
import ChartPie from '@lucide/svelte/icons/chart-pie';
import Database from '@lucide/svelte/icons/database';
import DatabaseBackup from '@lucide/svelte/icons/database-backup';
import FileStack from '@lucide/svelte/icons/file-stack';
import Gauge from '@lucide/svelte/icons/gauge';
import History from '@lucide/svelte/icons/history';
import KeyRound from '@lucide/svelte/icons/key-round';
import LayoutDashboard from '@lucide/svelte/icons/layout-dashboard';
import ListChecks from '@lucide/svelte/icons/list-checks';
import Radio from '@lucide/svelte/icons/radio';
import ReceiptText from '@lucide/svelte/icons/receipt-text';
import ScanSearch from '@lucide/svelte/icons/scan-search';
import Search from '@lucide/svelte/icons/search';
import Settings from '@lucide/svelte/icons/settings';
import Sigma from '@lucide/svelte/icons/sigma';
import Target from '@lucide/svelte/icons/target';
import TrendingUp from '@lucide/svelte/icons/trending-up';
import User from '@lucide/svelte/icons/user';
import Users from '@lucide/svelte/icons/users';
import Wallet from '@lucide/svelte/icons/wallet';
import Wrench from '@lucide/svelte/icons/wrench';

export const HOME_HREF = '/insights/opportunities';

/** An entry only an admin sees. Presentation: the BFF decides on every call. */
export const ADMIN = 'admin';

const DECIDE = 'Decide';
const DISCOVER = 'Discover';
const ENGINE = 'Engine';
const BOOK = 'Book';
const SETTINGS = 'Settings';

// The one navigation model: the side nav, the phone's tabs (`primary`) and More all read it.
export const NAV: NavEntry[] = [
  { group: DECIDE, href: HOME_HREF, label: 'Opportunities', icon: Target, primary: true },
  { group: DISCOVER, href: '/insights/watchlists', label: 'Watchlists', icon: ListChecks },
  { group: DISCOVER, href: '/insights/screener', label: 'Screener', icon: Search },
  { group: ENGINE, href: '/insights/strategies', label: 'Strategies', icon: Gauge },
  { group: ENGINE, href: '/insights/formulas', label: 'Formulas', icon: Sigma },
  { group: ENGINE, href: '/insights/templates', label: 'Templates', icon: FileStack },
  { group: ENGINE, href: '/insights/pnl-patterns', label: 'P&L Patterns', icon: TrendingUp },
  { group: ENGINE, href: '/insights/attribution', label: 'Attribution', icon: ChartPie },
  { group: ENGINE, href: '/insights/performance', label: 'Performance', icon: ChartLine },
  { group: ENGINE, href: '/insights/data-explorer', label: 'Data Explorer', icon: Database },
  { group: ENGINE, href: '/insights/signal-sources', label: 'Signal sources', icon: Radio },
  {
    group: ENGINE,
    href: '/insights/backfills',
    label: 'Backfills',
    icon: DatabaseBackup,
    permission: ADMIN,
  },
  { group: BOOK, href: '/trader/positions', label: 'Exposure', icon: BookOpen, primary: true },
  { group: BOOK, href: '/trader/portfolio', label: 'Portfolio', icon: Briefcase },
  { group: BOOK, href: '/trader/orders', label: 'Orders', icon: ReceiptText, primary: true },
  { group: SETTINGS, href: '/accounts/profile', label: 'Profile', icon: User },
  { group: SETTINGS, href: '/accounts/notifications', label: 'Notifications', icon: Bell },
  { group: SETTINGS, href: '/trader', label: 'Trader home', icon: LayoutDashboard },
  { group: SETTINGS, href: '/insights', label: 'Insights home', icon: Activity },
  { group: SETTINGS, href: '/trader/accounts', label: 'Accounts', icon: Wallet },
  { group: SETTINGS, href: '/config-ui', label: 'Config', icon: Settings },
  { group: SETTINGS, href: '/config-ui/users', label: 'Users', icon: Users, permission: ADMIN },
  {
    group: SETTINGS,
    href: '/config-ui/templates',
    label: 'Templates',
    icon: FileStack,
    permission: ADMIN,
  },
  {
    group: SETTINGS,
    href: '/config-ui/sources',
    label: 'Signal sources (admin)',
    icon: Radio,
    permission: ADMIN,
  },
  { group: SETTINGS, href: '/config-ui/audit', label: 'Audit log', icon: History },
  {
    group: SETTINGS,
    href: '/config-ui/fundamentals-scan',
    label: 'Fundamentals Scan',
    icon: ScanSearch,
  },
  { group: SETTINGS, href: '/accounts/authorized-apps', label: 'Authorized apps', icon: AppWindow },
  { group: SETTINGS, href: '/accounts/sso', label: 'Single sign-on', icon: KeyRound },
  { group: SETTINGS, href: '/accounts/mcp-tools', label: 'MCP tools', icon: Wrench },
];

/** The entries a person sees. */
export function navFor(isAdmin: boolean): NavEntry[] {
  return NAV.filter((entry) => entry.permission === undefined || isAdmin);
}
