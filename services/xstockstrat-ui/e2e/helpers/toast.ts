import type { Locator, Page } from '@playwright/test';

/** The shell's toast that holds `text`. A toast is a list item of the "Notifications" region. */
export function toast(page: Page, text: string | RegExp): Locator {
  return page
    .getByRole('region', { name: /^Notifications/ })
    .getByRole('listitem')
    .filter({ hasText: text });
}
