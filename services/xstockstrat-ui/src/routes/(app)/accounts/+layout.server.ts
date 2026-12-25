import type { LayoutServerLoad } from './$types';

// Runtime values for the browser. Only the VAPID public key crosses: the private key stays with notify.
export const load: LayoutServerLoad = () => ({
  agentUrl: process.env.AGENT_PUBLIC_URL ?? '',
  vapidPublicKey: process.env.VAPID_PUBLIC_KEY ?? '',
});
