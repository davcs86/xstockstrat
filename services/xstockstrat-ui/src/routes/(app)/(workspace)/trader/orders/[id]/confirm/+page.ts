import type { PageLoad } from './$types';

// In a sheet `page.params` is the list's, so the order's id comes from here.
export const load: PageLoad = ({ params }) => ({ orderId: params.id });
