import { expect, type Locator, type Page } from '@playwright/test';
import { test } from '../helpers/test';
import { addAuthCookie } from '../helpers/auth';
import { toast } from '../helpers/toast';
import { mockWatchlists, MOCK_UNSERVABLE, type MockWatchlist } from '../helpers/watchlistMock';

/**
 * Watchlists (insights) — feature 058/098, per-symbol `(symbol, strategy)` bindings by feature 097.
 * The transient whole-list readiness strategy picker is replaced by an inline per-symbol strategy
 * Select; readiness evaluates each symbol against its own bound strategy (unbound → not evaluated).
 */
async function createList(page: Page, name: string) {
  // The header's link; an empty page shows a second one in its empty state.
  await page.getByRole('link', { name: 'New watchlist' }).first().click();
  const sheet = page.getByRole('dialog', { name: 'New watchlist' });
  await sheet.getByLabel('Watchlist name').fill(name);
  await sheet.getByRole('button', { name: 'Create' }).click();
  await expect(sheet).toBeHidden();
  await expect(page.getByRole('heading', { name })).toBeVisible({ timeout: 5000 });
}

/** Opens "Add symbols" over the watchlist; `strategy` picks the add-time strategy by its name. */
async function addSymbols(page: Page, entry: string, strategy?: string) {
  await page.getByRole('link', { name: 'Add symbols' }).click();
  const sheet = page.getByRole('dialog', { name: 'Add symbols' });
  await sheet.getByLabel('Symbols', { exact: true }).fill(entry);
  if (strategy)
    await sheet.getByLabel('Strategy for new symbols').selectOption({ label: strategy });
  await sheet.getByRole('button', { name: 'Add', exact: true }).click();
  await expect(sheet).toBeHidden();
}

const chosen = (select: Locator) => select.locator('option:checked');

/** Binds a symbol's strategy in its row and waits until the row shows the stored binding. */
async function bindStrategy(page: Page, symbol: string, optionName = 'Live Test Strategy') {
  const select = page.getByTestId(`readiness-row-${symbol}`).getByLabel(`Strategy for ${symbol}`);
  await select.selectOption({ label: optionName });
  await expect(chosen(select)).toHaveText(optionName, { timeout: 5000 });
}

test.describe('Watchlists (insights)', () => {
  test('create a list, add two symbols, remove one, delete the list', async ({ page }) => {
    await addAuthCookie(page);
    await mockWatchlists(page);
    await page.goto('/insights/watchlists');

    await expect(page.getByRole('heading', { name: 'Watchlists' })).toBeVisible({ timeout: 5000 });
    await createList(page, 'My List');

    // Add two symbols (lowercase input proves server-side uppercase via the mock).
    await addSymbols(page, 'aapl msft');
    await expect(page.getByTestId('readiness-row-AAPL')).toBeVisible({ timeout: 5000 });
    await expect(page.getByTestId('readiness-row-MSFT')).toBeVisible({ timeout: 5000 });

    // Remove one.
    await page.getByRole('button', { name: 'Remove AAPL' }).click();
    await expect(page.getByTestId('readiness-row-AAPL')).toHaveCount(0, { timeout: 5000 });
    await expect(page.getByTestId('readiness-row-MSFT')).toBeVisible();

    // Delete asks first (feature 121, FR-4), with its question kept.
    await page.getByRole('button', { name: 'Delete My List' }).click();
    const question = page.getByRole('alertdialog', { name: 'Delete watchlist' });
    await expect(question).toContainText('Delete watchlist "My List"? This cannot be undone.');
    await question.getByRole('button', { name: 'Confirm' }).click();
    await expect(page.getByRole('heading', { name: 'My List' })).toHaveCount(0, { timeout: 5000 });
    await expect(
      page.getByText('No watchlists yet. Use “New watchlist” to create one.'),
    ).toBeVisible({
      timeout: 5000,
    });
  });

  test('per-symbol strategy binding drives that symbol’s readiness and persists (feature 097)', async ({
    page,
  }) => {
    await addAuthCookie(page);
    await mockWatchlists(page);
    await page.goto('/insights/watchlists');

    await createList(page, 'Ready List');
    await addSymbols(page, 'AAPL');

    const readiness = page.getByTestId('watchlist-readiness');
    await expect(readiness).toBeVisible({ timeout: 5000 });
    // Unbound until a strategy is chosen — never a fabricated binding (P-03).
    await expect(page.getByTestId('unbound-AAPL')).toBeVisible();

    // Bind AAPL to a strategy → EvaluateReadiness runs for AAPL against that strategy.
    await bindStrategy(page, 'AAPL');
    await expect(readiness.getByTestId('readiness-row-AAPL')).toBeVisible({ timeout: 5000 });
    // 2 of 3 conditions pass → "1 away"; AAPL is on the opportunity queue → "in queue".
    await expect(readiness.getByText('1 away')).toBeVisible();
    await expect(readiness.getByTestId('in-queue')).toBeVisible();

    // Relocated row controls (FR-1/FR-2) must render visibly, not clipped by the row's
    // fixed-width columns (design.md round-4: the w-32 Select width is an estimate to verify).
    const row = readiness.getByTestId('readiness-row-AAPL');
    await expect(row.getByLabel('Strategy for AAPL')).toBeVisible();
    await expect(row.getByLabel('Remove AAPL')).toBeVisible();
    const box = await row.boundingBox();
    expect(box).not.toBeNull();

    // Alignment regression guard: the "in queue" badge on this row must NOT push the row's
    // controls (the select and Remove) past the right edge of the readiness list.
    const cardBox = await readiness.boundingBox();
    const removeBox = await row.getByLabel('Remove AAPL').boundingBox();
    expect(cardBox).not.toBeNull();
    expect(removeBox).not.toBeNull();
    expect(removeBox!.x + removeBox!.width).toBeLessThanOrEqual(cardBox!.x + cardBox!.width + 1);

    // The binding is persisted: a reload re-fetches it (the Select keeps its strategy, still evaluated).
    await page.reload();
    await expect(readiness.getByTestId('readiness-row-AAPL')).toBeVisible({ timeout: 8000 });
    await expect(page.getByTestId('unbound-AAPL')).toHaveCount(0);
  });

  test('add-time strategy picker binds a new symbol in one call (FR-3, AC-2)', async ({ page }) => {
    await addAuthCookie(page);
    await mockWatchlists(page);
    await page.goto('/insights/watchlists');

    await createList(page, 'Picker List');

    // Bound add: the strategy is chosen in the form, so the symbol lands already evaluated by one call.
    await addSymbols(page, 'AAPL', 'Live Test Strategy');
    await expect(page.getByTestId('readiness-row-AAPL')).toBeVisible({ timeout: 5000 });
    await expect(page.getByTestId('unbound-AAPL')).toHaveCount(0);

    // The form opens on "Unbound" each time: an add without a choice is unbound.
    await page.getByRole('link', { name: 'Add symbols' }).click();
    const sheet = page.getByRole('dialog', { name: 'Add symbols' });
    await expect(chosen(sheet.getByLabel('Strategy for new symbols'))).toHaveText('Unbound');
    await sheet.getByLabel('Symbols', { exact: true }).fill('MSFT');
    await sheet.getByRole('button', { name: 'Add', exact: true }).click();
    await expect(page.getByTestId('unbound-MSFT')).toBeVisible({ timeout: 5000 });
  });

  test('rename in a sheet + watchlist-switch resets local state (FR-4, AC-3)', async ({ page }) => {
    await addAuthCookie(page);
    await mockWatchlists(page);
    await page.goto('/insights/watchlists');

    await createList(page, 'Original Name');
    await addSymbols(page, 'AAPL');
    await bindStrategy(page, 'AAPL');

    // A rename is a masked name-only update: stored bindings are never resent or dropped.
    await page.getByRole('link', { name: /^Rename /i }).click();
    const sheet = page.getByRole('dialog', { name: 'Rename watchlist' });
    const nameField = sheet.getByLabel('Watchlist name', { exact: true });
    await expect(nameField).toHaveValue('Original Name');
    await nameField.fill('Renamed List');
    const renameReqP = page.waitForRequest((r) => r.url().endsWith('/UpdateWatchlist'));
    await nameField.press('Enter');
    const renameBody = JSON.parse((await renameReqP).postData() ?? '{}');
    expect(renameBody.updateMask).toBe('name');
    expect(renameBody.bindings).toBeUndefined();
    await expect(sheet).toBeHidden();
    await expect(page.getByRole('heading', { name: 'Renamed List' })).toBeVisible({
      timeout: 5000,
    });
    await expect(page.getByTestId('readiness-row-AAPL')).toBeVisible();

    // Cancel: open the form again, type another name, press Escape: nothing is written.
    let renames = 0;
    page.on('request', (r) => {
      if (r.url().endsWith('/UpdateWatchlist')) renames += 1;
    });
    await page.getByRole('link', { name: /^Rename /i }).click();
    await sheet.getByLabel('Watchlist name', { exact: true }).fill('Should Not Save');
    await page.keyboard.press('Escape');
    await expect(sheet).toBeHidden();
    await expect(page.getByRole('heading', { name: 'Renamed List' })).toBeVisible();
    await expect(page.getByRole('heading', { name: 'Should Not Save' })).toHaveCount(0);
    expect(renames).toBe(0);

    // Switch-reset: in a second list (opened by its creation) a strategy is chosen in "Add symbols"
    // without adding; back in the first list no form is open and "Add symbols" starts at "Unbound".
    await createList(page, 'Second List');
    await page.getByRole('link', { name: 'Add symbols' }).click();
    const add = page.getByRole('dialog', { name: 'Add symbols' });
    await add.getByLabel('Strategy for new symbols').selectOption({ label: 'Live Test Strategy' });
    await add.getByRole('button', { name: 'Cancel' }).click();
    await expect(add).toBeHidden();

    const master = page.getByTestId('watchlist-master');
    await master.getByRole('link', { name: /Renamed List/ }).click();
    await expect(page.getByRole('heading', { name: 'Renamed List' })).toBeVisible({
      timeout: 5000,
    });
    await expect(page.getByRole('link', { name: /^Rename /i })).toBeVisible();
    await expect(page.getByRole('dialog')).toHaveCount(0);
    await page.getByRole('link', { name: 'Add symbols' }).click();
    await expect(chosen(add.getByLabel('Strategy for new symbols'))).toHaveText('Unbound');
  });

  test('concurrency guard disables controls while a write is in flight (Layers 1 and 2)', async ({
    page,
  }) => {
    await addAuthCookie(page);
    await mockWatchlists(page);
    await page.goto('/insights/watchlists');

    await createList(page, 'Concurrency List');
    await addSymbols(page, 'AAPL');
    // A second list to exercise Layer 2 against — the master-list's *other* button.
    await createList(page, 'Other List');

    // Register the delaying override AFTER mockWatchlists so it wins interception order.
    let releaseResponse: () => void = () => {};
    const delayed = new Promise<void>((resolve) => {
      releaseResponse = resolve;
    });
    // feature 167: a per-symbol rebind now uses UpdateWatchlistBinding (not UpdateWatchlist), so hold
    // THAT response to observe the in-flight guard. updated_at is a Timestamp → RFC3339 string.
    await page.route(
      '**/xstockstrat.portfolio.v1.PortfolioService/UpdateWatchlistBinding',
      async (route) => {
        await delayed;
        const req = JSON.parse(route.request().postData() ?? '{}');
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: JSON.stringify({
            binding: { symbol: req.symbol, strategyId: req.strategyId },
            updatedAt: new Date(0).toISOString(),
          }),
        });
      },
    );

    const master = page.getByTestId('watchlist-master');
    await master.getByRole('link', { name: /Concurrency List/ }).click();
    await expect(page.getByRole('heading', { name: 'Concurrency List' })).toBeVisible();

    // Layer 1: trigger a rebind (without waiting for its answer): while the request is held, the
    // "Add symbols" link and the bound row's remove button must both be disabled.
    const select = page.getByTestId('readiness-row-AAPL').getByLabel('Strategy for AAPL');
    await select.selectOption({ label: 'Live Test Strategy' });

    const addLink = page.getByRole('link', { name: 'Add symbols' });
    await expect(addLink).toBeDisabled();
    await expect(page.getByLabel('Remove AAPL')).toBeDisabled();

    // Layer 2: the *other* watchlist's link must also be disabled while the write settles: the page
    // sees it, though it is never built again.
    const otherButton = master.getByRole('link', { name: /Other List/ });
    await expect(otherButton).toBeDisabled();

    // Release the delayed response — both layers must re-enable once the write and its refetch
    // (the isFetching clause) resolve.
    releaseResponse();
    await expect(addLink).toBeEnabled({ timeout: 5000 });
    await expect(page.getByLabel('Remove AAPL')).toBeEnabled();
    await expect(otherButton).toBeEnabled({ timeout: 5000 });
  });

  test('strategy binding picker excludes non-live strategies (disabled strategies must not be usable)', async ({
    page,
  }) => {
    await addAuthCookie(page);
    await mockWatchlists(page);
    await page.goto('/insights/watchlists');

    await createList(page, 'Filtered List');
    await addSymbols(page, 'AAPL');

    const select = page.getByTestId('readiness-row-AAPL').getByLabel('Strategy for AAPL');
    await expect(select.locator('option', { hasText: 'Live Test Strategy' })).toHaveCount(1);
    // "Inactive Strategy" (liveEnabled: false in the fixture) must not be a selectable option.
    await expect(select.locator('option', { hasText: 'Inactive Strategy' })).toHaveCount(0);
  });

  test('master-detail: selecting a list swaps the detail pane (feature 098)', async ({ page }) => {
    await addAuthCookie(page);
    await mockWatchlists(page);
    await page.goto('/insights/watchlists');
    await expect(page.getByRole('heading', { name: 'Watchlists' })).toBeVisible({ timeout: 5000 });

    await createList(page, 'Alpha');
    await createList(page, 'Beta'); // create auto-selects the newest

    // The master column lists both; selecting Alpha swaps the detail heading back.
    const master = page.getByTestId('watchlist-master');
    await master.getByRole('link', { name: /Alpha/ }).click();
    await expect(page.getByRole('heading', { name: 'Alpha' })).toBeVisible({ timeout: 5000 });

    // "Build from screener" resolves to the registered same-segment route (C-10(a)).
    await expect(page.getByTestId('build-from-screener')).toHaveAttribute(
      'href',
      '/insights/screener',
    );
  });

  test('readiness rollup buckets sum to the bound symbol count (feature 098, AC-6)', async ({
    page,
  }) => {
    await addAuthCookie(page);
    await mockWatchlists(page);
    await page.goto('/insights/watchlists');

    // One symbol per bucket (ready / watching / quiet / no-data) via the mock bucket overrides.
    await createList(page, 'Buckets');
    await addSymbols(page, 'READY1 WATCH1 QUIET1 NODATA1');
    // Bind all four to the same strategy so they enter the readiness roll-up.
    for (const sym of ['READY1', 'WATCH1', 'QUIET1', 'NODATA1']) {
      await bindStrategy(page, sym);
    }

    const readiness = page.getByTestId('watchlist-readiness');
    const rollup = readiness.getByTestId('readiness-rollup');
    // 1 ready · 1 watching · 1 quiet · 1 no-data — the four counts sum to the 4 bound symbols.
    await expect(rollup).toContainText('1 ready', { timeout: 5000 });
    await expect(rollup).toContainText('1 watching');
    await expect(rollup).toContainText('1 quiet');
    await expect(rollup).toContainText('1 no-data');
    // The un-evaluable symbol renders "no data", never "0 away".
    await expect(readiness.getByText('no data')).toBeVisible();
  });

  test('no LAST / CHG / Quotes livestream UI is present (feature 098, AC-8 — deferred to 099)', async ({
    page,
  }) => {
    await addAuthCookie(page);
    await mockWatchlists(page);
    await page.goto('/insights/watchlists');
    await createList(page, 'NoQuotes');

    // The live-quote surfaces (LAST/CHG columns, a Quotes tab) belong to 099-watchlist-live-quotes.
    await expect(page.getByRole('columnheader', { name: 'LAST' })).toHaveCount(0);
    await expect(page.getByRole('columnheader', { name: /CHG/ })).toHaveCount(0);
    await expect(page.getByRole('tab', { name: 'Quotes' })).toHaveCount(0);
  });

  // feature 127 — a system-managed signals watchlist is delete-protected (AC-7 UI half) and its
  // agent/signal-sourced entries carry a provenance badge; manual entries do not (AC-8).
  test('system-managed watchlist: no delete affordance, signal-provenance badge (AC-7/AC-8)', async ({
    page,
  }) => {
    await addAuthCookie(page);
    await mockWatchlists(page, [
      {
        watchlistId: 'wl-sys',
        userId: 'test-user-001',
        name: 'Signals',
        description: '',
        symbols: ['NVDA', 'MSFT'],
        systemManaged: true,
        bindings: [
          { symbol: 'NVDA', strategyId: '', source: 2 }, // WATCHLIST_ENTRY_SOURCE_SIGNAL
          { symbol: 'MSFT', strategyId: '', source: 1 }, // WATCHLIST_ENTRY_SOURCE_MANUAL
        ],
      },
    ]);
    await page.goto('/insights/watchlists');
    await expect(page.getByRole('heading', { name: 'Watchlists' })).toBeVisible({ timeout: 5000 });

    // Select the seeded system list from the master column.
    await page
      .getByTestId('watchlist-master')
      .getByRole('link', { name: /Signals/ })
      .click();
    await expect(page.getByRole('heading', { name: 'Signals' })).toBeVisible({ timeout: 5000 });

    // AC-7 (UI half): the destructive delete affordance is absent, while rename + add-symbol +
    // per-row remove stay available (an empty system list is fine; only delete is protected).
    await expect(page.getByRole('button', { name: 'Delete Signals' })).toHaveCount(0);
    await expect(page.getByRole('link', { name: /^Rename /i })).toBeVisible();
    await expect(page.getByRole('link', { name: 'Add symbols' })).toBeEnabled();
    await expect(page.getByTestId('readiness-row-NVDA').getByLabel('Remove NVDA')).toBeEnabled();

    // AC-8: the SIGNAL-sourced NVDA row shows the provenance badge; the MANUAL MSFT row does not.
    await expect(
      page.getByTestId('readiness-row-NVDA').getByTestId('signal-source-badge'),
    ).toBeVisible();
    await expect(
      page.getByTestId('readiness-row-MSFT').getByTestId('signal-source-badge'),
    ).toHaveCount(0);
  });

  // feature 281 — expiry pruning may empty the system list; it must stay selectable and undeletable (AC-2).
  test('system-managed watchlist emptied by expiry pruning: renders "No symbols", no delete affordance (AC-2)', async ({
    page,
  }) => {
    await addAuthCookie(page);
    await mockWatchlists(page, [
      {
        watchlistId: 'wl-sys',
        userId: 'test-user-001',
        name: 'Signals',
        description: '',
        symbols: [],
        systemManaged: true,
        bindings: [],
      },
    ]);
    await page.goto('/insights/watchlists');
    await expect(page.getByRole('heading', { name: 'Watchlists' })).toBeVisible({ timeout: 5000 });

    await page
      .getByTestId('watchlist-master')
      .getByRole('link', { name: /Signals/ })
      .click();
    await expect(page.getByRole('heading', { name: 'Signals' })).toBeVisible({ timeout: 5000 });

    await expect(page.getByText('No symbols')).toBeVisible();
    await expect(page.getByRole('button', { name: 'Delete Signals' })).toHaveCount(0);
    await expect(page.getByRole('link', { name: /^Rename /i })).toBeVisible();
    await expect(page.getByRole('link', { name: 'Add symbols' })).toBeEnabled();
  });

  // feature 155 (FR-1/FR-2) — color + icon state cues, the in-queue cue, and the firing-row jump.
  test('readiness rows show icon + color + text state cues (AC-1/2/4)', async ({ page }) => {
    await addAuthCookie(page);
    await mockWatchlists(page);
    await page.goto('/insights/watchlists');

    await createList(page, 'Cues');
    await addSymbols(page, 'READY1 WATCH1 QUIET1 NODATA1');
    for (const sym of ['READY1', 'WATCH1', 'QUIET1', 'NODATA1']) {
      await bindStrategy(page, sym);
    }

    const readiness = page.getByTestId('watchlist-readiness');

    // AC-1 firing (3/3): buy/green cue icon + "firing" text (icon never the sole differentiator).
    const ready = readiness.getByTestId('readiness-row-READY1');
    await expect(ready.getByTestId('readiness-cue-firing')).toBeVisible({ timeout: 5000 });
    await expect(ready.getByTestId('readiness-cue-firing').locator('svg')).toBeVisible();
    await expect(ready.getByTestId('readiness-cue-firing')).toContainText('firing');

    // AC-2 watching (1/3): paper/amber cue icon + the dynamic "2 away" text.
    const watch = readiness.getByTestId('readiness-row-WATCH1');
    await expect(watch.getByTestId('readiness-cue-watching')).toBeVisible();
    await expect(watch.getByTestId('readiness-cue-watching')).toContainText('2 away');

    // AC-4 quiet (0/3): FIX B — a 0-passing evaluated row now reads "quiet" (icon + text), not
    // "N away", so watching and quiet are distinguishable by text, not only icon/color.
    const quiet = readiness.getByTestId('readiness-row-QUIET1');
    await expect(quiet.getByTestId('readiness-cue-quiet')).toBeVisible();
    await expect(quiet.getByTestId('readiness-cue-quiet')).toContainText('quiet');
    await expect(quiet.getByTestId('readiness-cue-quiet').locator('svg')).toBeVisible();

    // AC-4 no-data (0/0): cue icon + "no data" text.
    const nodata = readiness.getByTestId('readiness-row-NODATA1');
    await expect(nodata.getByTestId('readiness-cue-nodata')).toBeVisible();
    await expect(nodata.getByTestId('readiness-cue-nodata')).toContainText('no data');
  });

  test('in-queue rows carry the shared in-queue cue icon (AC-3)', async ({ page }) => {
    await addAuthCookie(page);
    await mockWatchlists(page);
    await page.goto('/insights/watchlists');

    await createList(page, 'Queue');
    await addSymbols(page, 'AAPL'); // AAPL is on the opportunity queue (OPPORTUNITIES fixture)
    await bindStrategy(page, 'AAPL');

    const badge = page
      .getByTestId('watchlist-readiness')
      .getByTestId('readiness-row-AAPL')
      .getByTestId('in-queue');
    await expect(badge).toBeVisible({ timeout: 5000 });
    await expect(badge).toContainText('in queue');
    // Same IN_QUEUE_CUE render the Opportunities surface uses (Step 6) — the icon is present.
    await expect(badge.locator('svg')).toBeVisible();
  });

  test('firing row jumps to the symbol detail; non-firing does not (AC-5/6)', async ({ page }) => {
    await addAuthCookie(page);
    await mockWatchlists(page);
    await page.goto('/insights/watchlists');

    await createList(page, 'Jump');
    await addSymbols(page, 'READY1 WATCH1');
    await bindStrategy(page, 'READY1');
    await bindStrategy(page, 'WATCH1');

    const readiness = page.getByTestId('watchlist-readiness');

    // AC-5: the firing READY1 row exposes a jump straight to its order/position detail.
    const jump = readiness.getByTestId('readiness-row-READY1').getByTestId('jump-READY1');
    await expect(jump).toBeVisible({ timeout: 5000 });
    await expect(jump).toHaveAttribute('href', '/trader/positions/READY1?strategy=strat-live-001');

    // AC-6: the non-firing WATCH1 row shows no jump.
    await expect(
      readiness.getByTestId('readiness-row-WATCH1').getByTestId('jump-WATCH1'),
    ).toHaveCount(0);
  });

  // feature 167 — a single-symbol rebind patches only the changed row and does NOT refetch the
  // whole list (the ['watchlists'] key is not invalidated).
  test('rebinding one symbol patches only that row without a full-list refetch (feature 167, AC-6)', async ({
    page,
  }) => {
    await addAuthCookie(page);
    // A big list "loaded with 200 symbols in the query cache". Only AAPL/MSFT are bound (so exactly
    // two rows evaluate); the 198 filler symbols are unbound — they still populate the cached list a
    // full refetch would have to re-pull, without triggering 198 EvaluateReadiness calls.
    const filler = Array.from({ length: 198 }, (_, i) => ({ symbol: `SYM${i}`, strategyId: '' }));
    await mockWatchlists(page, [
      {
        watchlistId: 'wl-1',
        userId: 'test-user-001',
        name: 'Big List',
        description: '',
        symbols: ['AAPL', 'MSFT', ...filler.map((b) => b.symbol)],
        bindings: [
          { symbol: 'AAPL', strategyId: 'strat-live-001' },
          { symbol: 'MSFT', strategyId: 'strat-live-001' },
          ...filler,
        ],
      },
    ]);

    // Count the two RPCs before navigating so the initial ListWatchlists is captured too.
    // The connect path is `…xstockstrat.portfolio.v1.PortfolioService/<Method>` — a DOT precedes
    // `PortfolioService`, so match on the `/<Method>` segment (both method names are unique).
    let listCalls = 0;
    let bindCalls = 0;
    page.on('request', (r) => {
      if (r.url().includes('/ListWatchlists')) listCalls += 1;
      if (r.url().includes('/UpdateWatchlistBinding')) bindCalls += 1;
    });

    await page.goto('/insights/watchlists');
    // Generous: the 200-row list renders + AAPL/MSFT evaluate readiness; on the dev server the route
    // also cold-compiles on first hit. CI's production build is far faster.
    await expect(page.getByTestId('readiness-row-MSFT')).toBeVisible({ timeout: 30000 });
    // Both bound rows show their initial strategy.
    const msftSelect = page.getByTestId('readiness-row-MSFT').getByLabel('Strategy for MSFT');
    const aaplSelect = page.getByTestId('readiness-row-AAPL').getByLabel('Strategy for AAPL');
    await expect(chosen(msftSelect)).toHaveText('Live Test Strategy', { timeout: 5000 });
    await expect(chosen(aaplSelect)).toHaveText('Live Test Strategy');
    const baseline = listCalls;

    // Rebind MSFT to the OTHER live strategy via the targeted single-row RPC.
    await bindStrategy(page, 'MSFT', 'Deny List Strategy');

    // The MSFT row shows the new strategy…
    await expect(chosen(msftSelect)).toHaveText('Deny List Strategy');
    // …via exactly one UpdateWatchlistBinding request…
    expect(bindCalls).toBe(1);
    // …with NO ListWatchlists refetch after the rebind (the cache was patched, not invalidated)…
    expect(listCalls).toBe(baseline);
    // …and a sampled other row is untouched.
    await expect(chosen(aaplSelect)).toHaveText('Live Test Strategy');
  });

  // ── feature 170: bulk operations + default strategy ─────────────────────────

  const seedMomentum = {
    watchlistId: 'wl-b1',
    userId: 'test-user-001',
    name: 'Momentum',
    description: '',
    symbols: ['AAPL', 'MSFT', 'NVDA', 'TSLA'],
    bindings: [
      { symbol: 'AAPL', strategyId: '' },
      { symbol: 'MSFT', strategyId: '' },
      { symbol: 'NVDA', strategyId: '' },
      { symbol: 'TSLA', strategyId: '' },
    ],
  };
  const openList = async (page: Page, name: string) => {
    await page
      .getByTestId('watchlist-master')
      .getByRole('link', { name: new RegExp(name) })
      .click();
    await expect(page.getByRole('heading', { name })).toBeVisible({ timeout: 5000 });
  };

  test('bulk-remove selected symbols in one action (feature 170, AC-1)', async ({ page }) => {
    await addAuthCookie(page);
    await mockWatchlists(page, [seedMomentum]);
    await page.goto('/insights/watchlists');
    await openList(page, 'Momentum');
    await expect(page.getByTestId('readiness-row-AAPL')).toBeVisible({ timeout: 5000 });

    await page.getByTestId('select-MSFT').check();
    await page.getByTestId('select-TSLA').check();
    await expect(page.getByTestId('bulk-selection-count')).toHaveText('2 selected');

    const reqP = page.waitForRequest((r) => r.url().endsWith('/RemoveWatchlistSymbols'));
    await page.getByTestId('bulk-remove').click();
    const body = JSON.parse((await reqP).postData() ?? '{}');
    expect((body.symbols ?? []).slice().sort()).toEqual(['MSFT', 'TSLA']);

    await expect(page.getByTestId('readiness-row-MSFT')).toHaveCount(0, { timeout: 5000 });
    await expect(page.getByTestId('readiness-row-TSLA')).toHaveCount(0);
    await expect(page.getByTestId('readiness-row-AAPL')).toBeVisible();
    await expect(page.getByTestId('readiness-row-NVDA')).toBeVisible();
    // Selection cleared → the bulk bar is gone (AC-1).
    await expect(page.getByTestId('bulk-action-bar')).toHaveCount(0);
  });

  test('bulk-assign one strategy across the selection atomically (feature 170, AC-2)', async ({
    page,
  }) => {
    await addAuthCookie(page);
    await mockWatchlists(page, [seedMomentum]);
    await page.goto('/insights/watchlists');
    await openList(page, 'Momentum');

    await page.getByTestId('select-AAPL').check();
    await page.getByTestId('select-MSFT').check();
    await page
      .getByLabel('Strategy for selected symbols')
      .selectOption({ label: 'Live Test Strategy' });

    const reqP = page.waitForRequest((r) => r.url().endsWith('/UpdateWatchlistBindings'));
    await page.getByTestId('bulk-apply-strategy').click();
    const body = JSON.parse((await reqP).postData() ?? '{}');
    // One atomic call carrying the whole selection and the chosen strategy.
    expect((body.symbols ?? []).slice().sort()).toEqual(['AAPL', 'MSFT']);
    expect(body.strategyId).toBe('strat-live-001');
    await expect(page.getByTestId('bulk-action-bar')).toHaveCount(0);
  });

  test('bulk-assign the unbound sentinel clears strategy on the selection (feature 170, AC-3)', async ({
    page,
  }) => {
    await addAuthCookie(page);
    await mockWatchlists(page, [seedMomentum]);
    await page.goto('/insights/watchlists');
    await openList(page, 'Momentum');

    await page.getByTestId('select-AAPL').check();
    await page.getByTestId('select-MSFT').check();
    // The bulk Select defaults to "Unbound"; pick it explicitly to prove the sentinel → '' path.
    await page.getByLabel('Strategy for selected symbols').selectOption({ label: 'Unbound' });

    const reqP = page.waitForRequest((r) => r.url().endsWith('/UpdateWatchlistBindings'));
    await page.getByTestId('bulk-apply-strategy').click();
    const body = JSON.parse((await reqP).postData() ?? '{}');
    expect((body.symbols ?? []).slice().sort()).toEqual(['AAPL', 'MSFT']);
    // Connect-JSON omits an empty string field, so strategyId is either '' or absent — both = unbind.
    expect(body.strategyId ?? '').toBe('');
  });

  test('set/read the watchlist default strategy via a masked update; a rename is masked to name only (feature 170, AC-6)', async ({
    page,
  }) => {
    await addAuthCookie(page);
    await mockWatchlists(page, [seedMomentum]);
    await page.goto('/insights/watchlists');
    await openList(page, 'Momentum');

    const control = page.getByTestId('default-strategy-control');
    await expect(control).toContainText('None');
    await control.getByRole('link', { name: 'Change the default strategy' }).click();
    const sheet = page.getByRole('dialog', { name: 'Default strategy' });
    await sheet
      .getByLabel('Default strategy for new symbols')
      .selectOption({ label: 'Live Test Strategy' });
    const defReqP = page.waitForRequest((r) => r.url().endsWith('/UpdateWatchlist'));
    await sheet.getByRole('button', { name: 'Save' }).click();
    const defBody = JSON.parse((await defReqP).postData() ?? '{}');
    // A masked partial update: FieldMask serializes to a canonical comma-joined camelCase STRING.
    expect(typeof defBody.updateMask).toBe('string');
    expect(defBody.updateMask).toContain('defaultStrategyId');
    expect(defBody.defaultStrategyId).toBe('strat-live-001');
    expect(defBody.bindings).toBeUndefined();
    // After the round-trip the control reflects the persisted default.
    await expect(sheet).toBeHidden();
    await expect(control).toContainText('Live Test Strategy', { timeout: 5000 });

    // A rename is masked to name only: it carries neither bindings nor defaultStrategyId.
    await page.getByRole('link', { name: /^Rename / }).click();
    const nameInput = page
      .getByRole('dialog', { name: 'Rename watchlist' })
      .getByLabel('Watchlist name');
    await nameInput.fill('Momentum 2');
    const renameReqP = page.waitForRequest((r) => r.url().endsWith('/UpdateWatchlist'));
    await nameInput.press('Enter');
    const renameBody = JSON.parse((await renameReqP).postData() ?? '{}');
    expect(renameBody.updateMask).toBe('name');
    expect(renameBody.bindings).toBeUndefined();
    expect(renameBody.defaultStrategyId).toBeUndefined();
  });

  test('switching the active watchlist clears the pending selection (feature 170, AC-13)', async ({
    page,
  }) => {
    await addAuthCookie(page);
    await mockWatchlists(page, [
      seedMomentum,
      {
        watchlistId: 'wl-b2',
        userId: 'test-user-001',
        name: 'Breakouts',
        description: '',
        symbols: ['GOOG', 'AMZN'],
        bindings: [
          { symbol: 'GOOG', strategyId: '' },
          { symbol: 'AMZN', strategyId: '' },
        ],
      },
    ]);
    await page.goto('/insights/watchlists');
    await openList(page, 'Momentum');
    await page.getByTestId('select-AAPL').check();
    await page.getByTestId('select-MSFT').check();
    await expect(page.getByTestId('bulk-action-bar')).toBeVisible();

    // Switch to the other list — the detail remounts (key={watchlistId}), so selection resets.
    await openList(page, 'Breakouts');
    await expect(page.getByTestId('readiness-row-GOOG')).toBeVisible({ timeout: 5000 });
    await expect(page.getByTestId('bulk-action-bar')).toHaveCount(0);
    await expect(page.getByTestId('select-GOOG')).not.toBeChecked();
    await expect(page.getByTestId('select-AMZN')).not.toBeChecked();
  });

  test('remount within staleTime does not refetch readiness (feature 177 FR-2, AC-3)', async ({
    page,
  }) => {
    // A staleTime of 30s (the feature-181 GetWatchlistReadiness query) must let a detail-pane
    // remount reuse the cache. The page clock advances 10s — past the 5s QueryClient default (which
    // would refetch, the pre-FR-2 behavior), within the 30s per-query window (which must not).
    await page.clock.install();
    await addAuthCookie(page);
    await mockWatchlists(page, [
      {
        watchlistId: 'wl-fresh',
        userId: 'test-user-001',
        name: 'Fresh',
        description: '',
        symbols: ['AAPL'],
        bindings: [{ symbol: 'AAPL', strategyId: 'strat-live-001' }],
      },
      {
        watchlistId: 'wl-other',
        userId: 'test-user-001',
        name: 'Other',
        description: '',
        symbols: [],
        bindings: [],
      },
    ]);

    // Route counter for the feature-181 GetWatchlistReadiness decoration call (a scenario one-off).
    let readinessCalls = 0;
    page.on('request', (r) => {
      if (r.url().includes('/GetWatchlistReadiness')) readinessCalls += 1;
    });

    await page.goto('/insights/watchlists');
    const readiness = page.getByTestId('watchlist-readiness');
    await openList(page, 'Fresh');
    await expect(readiness.getByTestId('readiness-row-AAPL')).toBeVisible({ timeout: 5000 });
    await page.waitForTimeout(300); // let the first readiness request settle
    const callsAfterFirstRender = readinessCalls;
    expect(callsAfterFirstRender).toBeGreaterThanOrEqual(1);

    // Switch away (detail remounts on key={watchlistId}), advance within the staleTime, switch back.
    await openList(page, 'Other');
    await page.clock.fastForward(10_000);
    await openList(page, 'Fresh');
    await expect(readiness.getByTestId('readiness-row-AAPL')).toBeVisible({ timeout: 5000 });
    await page.waitForTimeout(300); // give any (unwanted) refetch time to fire

    // Within the 30s staleTime the remount serves from cache — no second GetWatchlistReadiness.
    expect(readinessCalls).toBe(callsAfterFirstRender);
  });

  // ── feature 282: unservable symbols are refused, never dropped by a rename ──

  const seedCore = (symbols: string[]): MockWatchlist => ({
    watchlistId: 'wl-core',
    userId: 'test-user-001',
    name: 'Core Holdings',
    description: '',
    symbols,
    bindings: symbols.map((symbol) => ({ symbol, strategyId: '' })),
  });

  test('adding an unservable symbol lists it with its reason; the servable one is added (feature 282, AC-20)', async ({
    page,
  }) => {
    await addAuthCookie(page);
    await mockWatchlists(page, [seedCore([])], {}, MOCK_UNSERVABLE);
    await page.goto('/insights/watchlists');
    await openList(page, 'Core Holdings');

    await addSymbols(page, 'CRTD MSFT');
    await expect(page.getByTestId('readiness-row-MSFT')).toBeVisible({ timeout: 5000 });
    await expect(page.getByTestId('readiness-row-CRTD')).toHaveCount(0);
    const notice = page.getByTestId('watchlist-refused-notice');
    await expect(notice).toContainText('CRTD');
    await expect(notice).toContainText('over-the-counter symbol');
    await expect(notice).not.toContainText('MSFT');
  });

  test('renaming keeps a stored unservable symbol and refuses nothing (feature 282, AC-21)', async ({
    page,
  }) => {
    await addAuthCookie(page);
    await mockWatchlists(page, [seedCore(['CRTD', 'MSFT'])], {}, MOCK_UNSERVABLE);
    await page.goto('/insights/watchlists');
    await openList(page, 'Core Holdings');

    await page.getByRole('link', { name: /^Rename / }).click();
    const nameField = page
      .getByRole('dialog', { name: 'Rename watchlist' })
      .getByLabel('Watchlist name', { exact: true });
    await nameField.fill('Core Renamed');
    const renameReqP = page.waitForRequest((r) => r.url().endsWith('/UpdateWatchlist'));
    await nameField.press('Enter');
    const renameBody = JSON.parse((await renameReqP).postData() ?? '{}');
    expect(renameBody.updateMask).toBe('name');
    expect(renameBody.bindings).toBeUndefined();

    await expect(page.getByRole('heading', { name: 'Core Renamed' })).toBeVisible({
      timeout: 5000,
    });
    await expect(page.getByTestId('readiness-row-CRTD')).toBeVisible();
    await expect(page.getByTestId('readiness-row-MSFT')).toBeVisible();
    await expect(page.getByTestId('watchlist-refused-notice')).toHaveCount(0);
  });

  // ── feature 352: a flagged (delisted) binding shows a marker instead of readiness ──

  const DELISTED_NOT_TRADABLE = {
    reason: 'UNSERVABLE_REASON_NOT_TRADABLE',
    firstUnservableDate: '2026-11-09',
  } as const;
  const seedTech = (bindings: MockWatchlist['bindings']): MockWatchlist => ({
    watchlistId: 'wl-tech',
    userId: 'test-user-001',
    name: 'Tech',
    description: '',
    symbols: bindings.map((b) => b.symbol),
    bindings,
  });
  const countReadinessRequests = (page: Page) => {
    const calls = { n: 0 };
    page.on('request', (r) => {
      if (r.url().endsWith('/GetWatchlistReadiness')) calls.n += 1;
    });
    return calls;
  };

  test('a delisted bound symbol shows the marker with reason and date, no readiness (feature 352, AC-15)', async ({
    page,
  }) => {
    await addAuthCookie(page);
    await mockWatchlists(
      page,
      [
        seedTech([
          { symbol: 'AAPL', strategyId: 'strat-live-001' },
          { symbol: 'ROKU', strategyId: 'strat-live-001', delisted: DELISTED_NOT_TRADABLE },
        ]),
      ],
      { ROKU: 'pending' },
    );
    await page.goto('/insights/watchlists');
    await openList(page, 'Tech');

    const roku = page.getByTestId('readiness-row-ROKU');
    await expect(roku.getByTestId('delisted-badge-ROKU')).toBeVisible({ timeout: 5000 });
    await expect(roku).toContainText('not an active, tradable US equity');
    await expect(roku).toContainText('2026-11-09');
    // The forced PENDING readiness row is never rendered for a flagged binding.
    await expect(roku.getByTestId('readiness-loading-ROKU')).toHaveCount(0);
    await expect(roku.getByTestId('jump-ROKU')).toHaveCount(0);

    const aapl = page.getByTestId('readiness-row-AAPL');
    await expect(aapl.getByTestId('readiness-cue-watching')).toBeVisible({ timeout: 5000 });
    await expect(aapl.getByTestId('delisted-badge-AAPL')).toHaveCount(0);

    // The roll-up counts AAPL only: ROKU is not a "no-data" symbol.
    const rollup = page.getByTestId('readiness-rollup');
    await expect(rollup).toContainText('1 watching');
    await expect(rollup).not.toContainText('no-data');

    await roku.getByLabel('Remove ROKU').click();
    await expect(page.getByTestId('readiness-row-ROKU')).toHaveCount(0, { timeout: 5000 });
    await expect(page.getByTestId('readiness-row-AAPL')).toBeVisible();
  });

  test('a delisted unbound symbol shows the marker in place of "not evaluated" (feature 352, AC-15)', async ({
    page,
  }) => {
    await addAuthCookie(page);
    await mockWatchlists(page, [
      seedTech([
        { symbol: 'AAPL', strategyId: '' },
        { symbol: 'ROKU', strategyId: '', delisted: DELISTED_NOT_TRADABLE },
      ]),
    ]);
    await page.goto('/insights/watchlists');
    await openList(page, 'Tech');

    const roku = page.getByTestId('readiness-row-ROKU');
    await expect(roku.getByTestId('delisted-badge-ROKU')).toBeVisible({ timeout: 5000 });
    await expect(roku).toContainText('not an active, tradable US equity');
    await expect(roku).toContainText('2026-11-09');
    await expect(page.getByTestId('unbound-ROKU')).toHaveCount(0);
    await expect(page.getByTestId('unbound-AAPL')).toBeVisible();
    await expect(roku.getByLabel('Remove ROKU')).toBeEnabled();
  });

  test('a list whose only bound binding is delisted issues no readiness request (feature 352, AC-15)', async ({
    page,
  }) => {
    await addAuthCookie(page);
    await mockWatchlists(page, [
      seedTech([{ symbol: 'ROKU', strategyId: 'strat-live-001', delisted: DELISTED_NOT_TRADABLE }]),
    ]);
    const readinessCalls = countReadinessRequests(page);
    await page.goto('/insights/watchlists');
    await openList(page, 'Tech');

    await expect(page.getByTestId('delisted-badge-ROKU')).toBeVisible({ timeout: 5000 });
    await expect(page.getByTestId('readiness-rollup')).toHaveCount(0);
    await page.waitForTimeout(500); // give any (unwanted) readiness request time to fire
    expect(readinessCalls.n).toBe(0);
  });

  test('a fully delisted first page still pages to the next bound rows (feature 352, AC-15)', async ({
    page,
  }) => {
    const flagged = Array.from({ length: 25 }, (_, i) => ({
      symbol: `DL${String(i + 1).padStart(2, '0')}`,
      strategyId: 'strat-live-001',
      delisted: DELISTED_NOT_TRADABLE,
    }));
    await addAuthCookie(page);
    await mockWatchlists(page, [
      seedTech([...flagged, { symbol: 'ZLAST', strategyId: 'strat-live-001' }]),
    ]);
    const readinessCalls = countReadinessRequests(page);
    await page.goto('/insights/watchlists');
    await openList(page, 'Tech');

    await expect(page.locator('[data-testid^="delisted-badge-"]')).toHaveCount(25, {
      timeout: 5000,
    });
    await expect(page.getByTestId('readiness-rollup')).toHaveCount(0);
    const next = page.getByRole('button', { name: 'Next page of watchlist rows' });
    await expect(next).toBeEnabled({ timeout: 5000 });
    await page.waitForTimeout(500); // a poll for the flagged page would show up as a second request
    expect(readinessCalls.n).toBe(1);

    await next.click();
    const last = page.getByTestId('readiness-row-ZLAST');
    await expect(last.getByTestId('readiness-cue-watching')).toBeVisible({ timeout: 5000 });
    await expect(page.locator('[data-testid^="delisted-badge-"]')).toHaveCount(0);
  });

  // ── feature 391: the forms are pages of their own, opened in a sheet over the list ──

  test('@AC-18 New watchlist opens in a sheet over the list, and is a page in a new tab', async ({
    page,
    context,
  }) => {
    await addAuthCookie(page);
    await mockWatchlists(page, [seedMomentum]);
    await page.goto('/insights/watchlists');
    await expect(page.getByRole('heading', { name: 'Momentum' })).toBeVisible({ timeout: 5000 });

    await page.getByRole('link', { name: 'New watchlist' }).click();
    const sheet = page.getByRole('dialog', { name: 'New watchlist' });
    await expect(sheet).toBeVisible();
    await expect(page).toHaveURL('/insights/watchlists/new');
    // The list is still under the sheet.
    await expect(page.getByTestId('watchlist-master')).toBeAttached();
    await expect(page.getByTestId('readiness-row-AAPL')).toBeAttached();
    await sheet.getByRole('button', { name: 'Cancel' }).click();
    await expect(sheet).toBeHidden();
    await expect(page).toHaveURL('/insights/watchlists');

    const tab = await context.newPage();
    await tab.goto('/insights/watchlists/new');
    await expect(tab.getByRole('heading', { level: 1, name: 'New watchlist' })).toBeVisible();
    await expect(tab.getByLabel('Watchlist name')).toBeVisible();
    await expect(tab.getByRole('button', { name: 'Create' })).toBeVisible();
  });

  test('a new watchlist is the open one after it is created, and its address says so', async ({
    page,
  }) => {
    await addAuthCookie(page);
    await mockWatchlists(page, [seedMomentum]);
    await page.goto('/insights/watchlists');
    await expect(page.getByRole('heading', { name: 'Momentum' })).toBeVisible({ timeout: 5000 });

    await createList(page, 'Fresh List');
    await expect(page).toHaveURL(/\/insights\/watchlists\?list=wl-2$/);
    const master = page.getByTestId('watchlist-master');
    await expect(master.getByRole('link', { name: /Fresh List/ })).toHaveAttribute(
      'aria-current',
      'true',
    );
    await expect(master.getByRole('link', { name: /Momentum/ })).not.toHaveAttribute(
      'aria-current',
    );
    await expect(toast(page, 'Watchlist created')).toBeVisible();
  });

  test('a form without what it needs is not sent and says what is missing', async ({ page }) => {
    await addAuthCookie(page);
    await mockWatchlists(page, [seedMomentum]);
    let writes = 0;
    page.on('request', (r) => {
      if (/\/(CreateWatchlist|AddWatchlistSymbols)$/.test(r.url())) writes += 1;
    });
    await page.goto('/insights/watchlists');

    await page.getByRole('link', { name: 'New watchlist' }).click();
    const create = page.getByRole('dialog', { name: 'New watchlist' });
    await create.getByRole('button', { name: 'Create' }).click();
    await expect(create.getByText('Enter a name')).toBeVisible();
    await create.getByRole('button', { name: 'Cancel' }).click();
    await expect(create).toBeHidden();

    await page.getByRole('link', { name: 'Add symbols' }).click();
    const add = page.getByRole('dialog', { name: 'Add symbols' });
    await add.getByRole('button', { name: 'Add', exact: true }).click();
    await expect(add.getByText('Enter at least one symbol')).toBeVisible();
    expect(writes).toBe(0);
  });

  test('a failed save stays in the sheet with the reason and keeps what was typed', async ({
    page,
  }) => {
    await addAuthCookie(page);
    await mockWatchlists(page, [seedMomentum]);
    await page.route('**/xstockstrat.portfolio.v1.PortfolioService/CreateWatchlist', (route) =>
      route.fulfill({
        status: 409,
        contentType: 'application/json',
        body: JSON.stringify({ code: 'already_exists', message: 'watchlist name already in use' }),
      }),
    );
    await page.goto('/insights/watchlists');
    await page.getByRole('link', { name: 'New watchlist' }).click();
    const sheet = page.getByRole('dialog', { name: 'New watchlist' });
    await sheet.getByLabel('Watchlist name').fill('Momentum');
    await sheet.getByRole('button', { name: 'Create' }).click();
    await expect(sheet.getByRole('alert')).toContainText('watchlist name already in use');
    await expect(sheet.getByLabel('Watchlist name')).toHaveValue('Momentum');
  });

  test('the address opens the watchlist it names; an unknown one opens the first', async ({
    page,
  }) => {
    await addAuthCookie(page);
    await mockWatchlists(page, [
      seedMomentum,
      { ...seedMomentum, watchlistId: 'wl-b2', name: 'Breakouts' },
    ]);
    await page.goto('/insights/watchlists?list=wl-b2');
    await expect(page.getByRole('heading', { name: 'Breakouts' })).toBeVisible({ timeout: 5000 });
    // A sheet over the list leaves the open watchlist as it is.
    await page.getByRole('link', { name: 'Rename Breakouts' }).click();
    const sheet = page.getByRole('dialog', { name: 'Rename watchlist' });
    await expect(sheet.getByLabel('Watchlist name')).toHaveValue('Breakouts');
    await expect(page.locator('h2', { hasText: 'Breakouts' })).toBeAttached();
    await expect(page.locator('h2', { hasText: 'Momentum' })).toHaveCount(0);
    await sheet.getByRole('button', { name: 'Cancel' }).click();
    await expect(page).toHaveURL('/insights/watchlists?list=wl-b2');
    await page.goto('/insights/watchlists?list=gone');
    await expect(page.getByRole('heading', { name: 'Momentum' })).toBeVisible({ timeout: 5000 });
  });
});
