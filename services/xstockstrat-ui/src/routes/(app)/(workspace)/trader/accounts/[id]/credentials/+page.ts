import type { PageLoad } from './$types';

// In a sheet `page.params` is the list's, so the account's id comes from here.
export const load: PageLoad = ({ params }) => ({ accountId: params.id });
