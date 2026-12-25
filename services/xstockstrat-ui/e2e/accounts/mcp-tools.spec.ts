import { expect } from '@playwright/test';
import { test } from '../helpers/test';
import { addAuthCookie, addCookieWithRoles } from '../helpers/auth';
import { SAMPLE_TOOLS } from '../fixtures/mcpTools';
import { MCP_TOOLS_UNREACHABLE } from '../fixtures/users';

/**
 * /accounts/mcp-tools (features 360 and 391). The page is loaded on the server: its catalog comes from the mock
 * agent (e2e/mock-agent.ts) through the real BFF, never from a page.route stub.
 */

const PAGE = '/accounts/mcp-tools';

test.describe('Accounts — MCP Tools', () => {
  test('unauthenticated visit redirects to /auth/login', async ({ page }) => {
    const res = await page.request.get(PAGE, { maxRedirects: 0 });
    expect(res.status()).toBe(303);
    expect(res.headers()['location']).toBe('/auth/login?redirect=%2Faccounts%2Fmcp-tools');
  });

  test('authenticated session renders the tool catalog', async ({ page }) => {
    await addAuthCookie(page);
    await page.goto(PAGE);

    await expect(page.getByRole('heading', { level: 1, name: 'MCP Tools' })).toBeVisible();
    await expect(page.getByText('http://127.0.0.1:9099')).toBeVisible();
    const tools = page.getByRole('list', { name: 'Available tools' });
    for (const tool of SAMPLE_TOOLS) {
      await expect(tools.getByText(tool.name, { exact: true })).toBeVisible();
      await expect(tools.getByText(tool.description)).toBeVisible();
    }
  });

  test('expanding a tool reveals its parameters', async ({ page }) => {
    await addAuthCookie(page);
    await page.goto(PAGE);
    const tools = page.getByRole('list', { name: 'Available tools' });
    await expect(tools.getByText('symbol', { exact: true })).toBeHidden();

    await tools.getByText('ingest_signal', { exact: true }).click();
    await expect(tools.getByText('symbol', { exact: true })).toBeVisible();
    await expect(tools.getByText("Ticker symbol e.g. 'NVDA'.")).toBeVisible();
    await expect(tools.getByText('required').first()).toBeVisible();

    await tools.getByText('emit_alert', { exact: true }).click();
    await expect(tools.getByText('No parameters.')).toBeVisible();
  });

  test('unreachable agent shows an empty-state message instead of an empty list', async ({
    page,
  }) => {
    await addCookieWithRoles(page, [], MCP_TOOLS_UNREACHABLE);
    await page.goto(PAGE);

    await expect(page.getByText('The agent is unreachable')).toBeVisible();
    await expect(page.getByRole('list', { name: 'Available tools' })).toHaveCount(0);
  });
});
