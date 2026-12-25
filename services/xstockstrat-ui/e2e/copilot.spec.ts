import { expect } from '@playwright/test';
import { test } from './helpers/test';
import { addAuthCookie } from './helpers/auth';
import { COPILOT_NOTE_TEXT } from './fixtures';

/**
 * The copilot rail (feature 083, step 27 / FR-4, FR-19). It is the shell's, off until toggled from the header.
 * It shows two templated reads made in the browser (the queue summary and the concentration flag; no LLM),
 * replays an append-only note thread from the ledger, and ends with the beta, read-only line. Nothing in it
 * edits, deletes or clears (append-only precondition, F-06).
 */
test.describe('Copilot rail', () => {
  test.beforeEach(async ({ page }) => {
    await addAuthCookie(page);
    await page.goto('/trader');
    // The accounts are read by the browser: once one is selected, the shell's buttons act.
    await expect(page.getByRole('combobox', { name: 'Account' })).not.toHaveValue('');
  });

  test('is off by default and toggles from the header', async ({ page }) => {
    const toggle = page.getByTestId('copilot-toggle');
    await expect(toggle).toHaveAttribute('aria-pressed', 'false');
    await expect(page.getByTestId('copilot-rail')).toBeHidden();

    await toggle.click();
    await expect(page.getByTestId('copilot-rail')).toBeVisible();
    await expect(toggle).toHaveAttribute('aria-pressed', 'true');

    await toggle.click();
    await expect(page.getByTestId('copilot-rail')).toBeHidden();
  });

  test('shows the queue read, the concentration flag and the read-only beta line', async ({
    page,
  }) => {
    await page.getByTestId('copilot-toggle').click();
    const rail = page.getByTestId('copilot-rail');
    await expect(rail).toBeVisible();

    await expect(page.getByTestId('copilot-queue-summary')).not.toHaveText('Reading the queue…', {
      timeout: 10000,
    });
    await expect(page.getByTestId('copilot-concentration')).toBeVisible();
    await expect(page.getByTestId('copilot-footer')).toContainText('read-only unless you confirm');
    await expect(rail.getByRole('button', { name: /edit|delete|clear/i })).toHaveCount(0);
  });

  test('saves a note to the append-only thread and replays it', async ({ page }) => {
    await page.getByTestId('copilot-toggle').click();
    await expect(page.getByTestId('copilot-rail')).toBeVisible();

    await page.getByLabel('Copilot note').fill(COPILOT_NOTE_TEXT);
    await page.getByRole('button', { name: 'Save note' }).click();

    // The note comes back in the thread read from the ledger mock.
    await expect(
      page.getByTestId('copilot-message').filter({ hasText: COPILOT_NOTE_TEXT }),
    ).toBeVisible({ timeout: 10000 });
    await expect(page.getByLabel('Copilot note')).toHaveValue('');
  });
});
