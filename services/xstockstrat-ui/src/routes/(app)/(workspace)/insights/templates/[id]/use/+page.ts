import type { PageLoad } from './$types';

// In a sheet `page.params` is the list's, so the template's id comes from here.
export const load: PageLoad = ({ params }) => ({ templateId: params.id });
