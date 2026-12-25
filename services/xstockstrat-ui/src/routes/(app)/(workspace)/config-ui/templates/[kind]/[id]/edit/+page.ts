import { error } from '@sveltejs/kit';
import { templateKindFromSlug } from '@/lib/templateForm';
import type { PageLoad } from './$types';

// In a sheet `page.params` is the list's, so the kind and the template's id come from here.
export const load: PageLoad = ({ params }) => {
  const kind = templateKindFromSlug(params.kind);
  if (kind === undefined) error(404, 'Not found');
  return { kind, templateId: params.id };
};
