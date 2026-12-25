import { expect, type Locator, type Page } from '@playwright/test';

/** The row of a config key in the namespace table, by its FQN. */
export function configRow(page: Page, fqn: string): Locator {
  return page.locator('tr', { hasText: fqn });
}

/** The trigger of a config row's menu. */
export function configRowMenu(page: Page, fqn: string): Locator {
  return page.getByRole('button', { name: `Actions for ${fqn}`, exact: true });
}

/** Opens a key's Edit form from its row menu; answers the sheet. */
export async function openConfigEdit(page: Page, fqn: string): Promise<Locator> {
  await configRowMenu(page, fqn).click();
  await page.getByRole('menuitem', { name: 'Edit' }).click();
  const sheet = page.getByRole('dialog', { name: `Edit ${fqn}` });
  await expect(sheet.getByLabel('Value')).toBeVisible();
  return sheet;
}
