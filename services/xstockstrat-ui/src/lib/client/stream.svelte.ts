import { untrack } from 'svelte';
import { errMessage } from '@/lib/errMessage';
import { STREAM_STABLE_MS, isRetryableStreamError, nextBackoffMs } from '@/lib/streamBackoff';

function sleep(ms: number, signal: AbortSignal): Promise<void> {
  return new Promise((resolve) => {
    if (signal.aborted) return resolve();
    const timer = setTimeout(resolve, ms);
    signal.addEventListener(
      'abort',
      () => {
        clearTimeout(timer);
        resolve();
      },
      { once: true },
    );
  });
}

/**
 * A server stream that reconnects with backoff. It subscribes again only when `key()` changes; an error that
 * cannot be retried stops it for good and is reported as `terminal`. Call it while a component is set up.
 */
export function reconnectingStream<T>(
  key: () => string,
  open: (signal: AbortSignal) => AsyncIterable<T>,
  onItem: (item: T) => void,
): { readonly disconnected: boolean; readonly terminal: string | null } {
  let disconnected = $state(false);
  let terminal = $state<string | null>(null);

  async function run(signal: AbortSignal): Promise<void> {
    let attempt = 0;
    while (!signal.aborted) {
      const stable = setTimeout(() => {
        disconnected = false;
        attempt = 0;
      }, STREAM_STABLE_MS);
      try {
        for await (const item of open(signal)) {
          disconnected = false;
          attempt = 0;
          onItem(item);
        }
      } catch (err) {
        if (signal.aborted) return;
        if (!isRetryableStreamError(err)) {
          terminal = errMessage(err);
          disconnected = true;
          return;
        }
      } finally {
        clearTimeout(stable);
      }
      if (signal.aborted) return;
      disconnected = true;
      await sleep(nextBackoffMs(attempt++), signal);
    }
  }

  $effect(() => {
    void key();
    const ctrl = new AbortController();
    // Only the key subscribes again: nothing `open` or `onItem` reads is a dependency.
    untrack(() => {
      terminal = null;
      void run(ctrl.signal);
    });
    return () => ctrl.abort();
  });

  return {
    get disconnected() {
      return disconnected;
    },
    get terminal() {
      return terminal;
    },
  };
}
