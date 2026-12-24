<script lang="ts">
  import { onMount } from 'svelte';
  import { Alert, Switch } from '@hom3lab/tenant-kit-ui';
  import { notifyClient } from '@/lib/browserClients/notifyClient';

  // Web Push for this device (feature 165): permission, the Push API subscription, and its registration.
  let { vapidPublicKey }: { vapidPublicKey: string } = $props();

  type Support = 'unknown' | 'unsupported' | 'blocked' | 'ready';

  let support = $state<Support>('unknown');
  let enabled = $state(false);
  let busy = $state(false);
  let error = $state<string | null>(null);

  // pushManager.subscribe takes the base64url VAPID key as an ArrayBuffer.
  function urlBase64ToArrayBuffer(base64: string): ArrayBuffer {
    const padding = '='.repeat((4 - (base64.length % 4)) % 4);
    const raw = atob((base64 + padding).replace(/-/g, '+').replace(/_/g, '/'));
    const buffer = new ArrayBuffer(raw.length);
    const view = new Uint8Array(buffer);
    for (let i = 0; i < raw.length; i++) view[i] = raw.charCodeAt(i);
    return buffer;
  }

  // Support comes from feature detection alone: serviceWorker.ready can stay pending for ever (headless, CI).
  onMount(() => {
    if (!navigator.serviceWorker || !window.PushManager || typeof Notification === 'undefined') {
      support = 'unsupported';
      return;
    }
    if (Notification.permission === 'denied') {
      support = 'blocked';
      return;
    }
    support = 'ready';
    let cancelled = false;
    navigator.serviceWorker.ready
      .then((registration) => registration.pushManager.getSubscription())
      .then((subscription) => {
        if (!cancelled) enabled = !!subscription;
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  });

  async function enable() {
    busy = true;
    error = null;
    try {
      if (!vapidPublicKey) throw new Error('Push is not configured on the server yet.');
      const permission = await Notification.requestPermission();
      if (permission !== 'granted') {
        support = permission === 'denied' ? 'blocked' : 'ready';
        return;
      }
      const registration = await navigator.serviceWorker.ready;
      const subscription = await registration.pushManager.subscribe({
        userVisibleOnly: true,
        applicationServerKey: urlBase64ToArrayBuffer(vapidPublicKey),
      });
      const keys = subscription.toJSON().keys;
      // No user id: the BFF takes the owner from the session (the IDOR guard).
      await notifyClient.registerPushSubscription({
        endpoint: subscription.endpoint,
        p256dh: keys?.p256dh ?? '',
        auth: keys?.auth ?? '',
        userAgent: navigator.userAgent,
      });
      enabled = true;
    } catch (e) {
      error = e instanceof Error ? e.message : 'Failed to enable notifications.';
    } finally {
      busy = false;
    }
  }

  async function disable() {
    busy = true;
    error = null;
    try {
      const registration = await navigator.serviceWorker.ready;
      const subscription = await registration.pushManager.getSubscription();
      if (subscription) {
        const { endpoint } = subscription;
        await subscription.unsubscribe();
        await notifyClient.unregisterPushSubscription({ endpoint });
      }
      enabled = false;
    } catch (e) {
      error = e instanceof Error ? e.message : 'Failed to disable notifications.';
    } finally {
      busy = false;
    }
  }
</script>

{#if support === 'unknown'}
  <p class="text-(length:--font-size-secondary) text-muted-foreground">
    Checking notification support…
  </p>
{:else if support === 'unsupported'}
  <p class="font-(--control-weight)">Notifications aren't supported here</p>
  <p class="text-(length:--font-size-secondary) text-muted-foreground">
    This browser doesn't support push notifications. On iOS, add xstockstrat to your Home Screen
    first, then open it to enable them.
  </p>
{:else if support === 'blocked'}
  <Alert.Root variant="destructive">
    <Alert.Description>
      Notifications are blocked for this site. Allow them in your browser or OS settings, then
      reload this page.
    </Alert.Description>
  </Alert.Root>
{:else}
  <div class="flex flex-col gap-3">
    <div class="flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
      <div class="min-w-0 flex-1 basis-40">
        <p class="font-(--control-weight)">Push notifications</p>
        <p class="text-(length:--font-size-secondary) text-muted-foreground">
          {enabled
            ? 'Enabled on this device.'
            : 'Off — turn on to receive alerts when the app is closed.'}
        </p>
      </div>
      <div class="flex items-center gap-1">
        <!-- The switch shows what is stored, never the tap: a refused permission leaves it off. -->
        <Switch
          aria-label="Enable push notifications"
          disabled={busy}
          bind:checked={() => enabled, (next) => void (next ? enable() : disable())}
        />
        <span aria-hidden="true">{enabled ? 'On' : 'Off'}</span>
      </div>
    </div>
    {#if enabled}
      <Alert.Root>
        <Alert.Description>You'll receive alerts on this device.</Alert.Description>
      </Alert.Root>
    {/if}
    {#if error}
      <Alert.Root variant="destructive">
        <Alert.Description>{error}</Alert.Description>
      </Alert.Root>
    {/if}
  </div>
{/if}
