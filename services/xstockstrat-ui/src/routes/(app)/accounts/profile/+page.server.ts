import { error, fail, redirect } from '@sveltejs/kit';
import { restCall } from '@/lib/server/restCall';
import { _GET, _PUT } from '../../../accounts/api/profile/+server';
import type { Actions, PageServerLoad } from './$types';

type Profile = {
  userId: string;
  email: string;
  phone: string | null;
  displayName: string | null;
  metadata: Record<string, unknown>;
};

const API = '/accounts/api/profile';

export const load: PageServerLoad = async (event) => {
  const profile = await restCall<Profile>(_GET, event, API);
  if (!profile.ok) error(profile.status, 'Failed to load profile');
  return { profile: profile.data };
};

export const actions: Actions = {
  default: async (event) => {
    const form = await event.request.formData();
    const text = (name: string) => String(form.get(name) ?? '');
    const values = {
      displayName: text('displayName'),
      phone: text('phone'),
      metadata: text('metadata'),
    };
    let metadata: Record<string, unknown> | undefined;
    if (values.metadata.trim()) {
      try {
        metadata = JSON.parse(values.metadata);
      } catch {
        return fail(400, {
          values,
          errors: [{ field: 'metadata', message: 'Metadata must be valid JSON' }],
          message: undefined,
        });
      }
    }
    const saved = await restCall<{ error?: string }>(_PUT, event, API, {
      method: 'PUT',
      json: {
        displayName: values.displayName || undefined,
        phone: values.phone || undefined,
        metadata,
      },
    });
    if (!saved.ok) {
      // A refusal has the service's own words; anything else is told by the kit's fixed ones.
      return fail(saved.status, {
        values,
        errors: [] as { field: string; message: string }[],
        message: saved.status < 500 ? (saved.data.error ?? 'Failed to save profile') : undefined,
      });
    }
    redirect(303, '/accounts/profile');
  },
};
