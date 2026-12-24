import type { PageLoad } from './$types';

// In a sheet `page.url` is the host page's, so the ticket's two parameters come from here.
export const load: PageLoad = ({ url }) => ({
  symbol: (url.searchParams.get('symbol') ?? '').toUpperCase(),
  fromSymbol: url.searchParams.get('from') === 'symbol',
});
