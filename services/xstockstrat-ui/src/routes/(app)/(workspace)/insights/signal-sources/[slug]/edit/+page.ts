import type { PageLoad } from './$types';

// In a sheet `page.params` is the list's, so the source's slug comes from here.
export const load: PageLoad = ({ params }) => ({ slug: params.slug });
