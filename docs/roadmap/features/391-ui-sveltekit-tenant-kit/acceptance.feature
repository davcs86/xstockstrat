Feature: ui-sveltekit-tenant-kit
  As the platform owner, I want xstockstrat-ui built on the tenant kit's SvelteKit design system with our palette
  ported to it, so that the trading UI looks and behaves like the rest of the homelab's apps and is restyled by its
  palette alone.

  @AC-1 @FR-1
  Scenario: The UI depends on the kit at one exact version and on no React stack
    Given the file services/xstockstrat-ui/package.json
    When its dependencies and devDependencies are read
    Then "@hom3lab/tenant-kit-ui" and "@hom3lab/tenant-kit-server" are both pinned to exactly "1.8.0"
    And none of "next", "react", "react-dom", "shadcn", "radix-ui", "@base-ui/react", "recharts" is listed

  @AC-2 @FR-2
  Scenario Outline: A page path of today still serves its page (sample; the full list of 41 is the e2e page list)
    Given a person signed in with the admin scope
    When they open "<path>"
    Then the response status is 200
    And the page's one h1 reads "<title>"

    Examples:
      | path                       | title          |
      | /trader                    | Trade          |
      | /trader/accounts           | Broker Accounts |
      | /trader/orders             | Orders         |
      | /trader/positions          | Exposure       |
      | /trader/portfolio          | Portfolio      |
      | /insights/opportunities    | Opportunities  |
      | /insights/watchlists       | Watchlists     |
      | /insights/screener         | Screener       |
      | /insights/strategies       | Strategies     |
      | /insights/formulas         | Formulas       |
      | /insights/backfills        | Backfills      |
      | /config-ui                 | Configuration  |
      | /config-ui/users           | Users          |
      | /config-ui/audit           | Audit log      |
      | /accounts/profile          | My Profile     |
      | /accounts/notifications    | Notifications  |

  @AC-3 @FR-2
  Scenario: The address the kit's patterns link to leads to the sign-in page with its query kept
    Given no session cookie
    When a browser requests "/login?redirect=%2Ftrader%2Forders"
    Then the response is a 303 redirect to "/auth/login?redirect=%2Ftrader%2Forders"

  @AC-4 @FR-3
  Scenario: A Connect call keeps its URL, its JSON shape and its scope gate
    Given a person signed in with the trader scope (0x0B)
    When the browser POSTs "{}" as application/json to "/trader/api/xstockstrat.trading.v1.TradingService/ListOrders"
    Then the response status is 200 and its body is the Connect JSON of ListOrdersResponse
    When the same person POSTs to "/config-ui/api/xstockstrat.identity.v1.IdentityService/ListUsers"
    Then the response status is 403 with Connect code "permission_denied"

  @AC-5 @FR-3
  Scenario: Health and metadata paths answer without a session
    Given no session cookie
    When a client GETs "/trader/health", "/insights/api/health" and "/manifest.webmanifest"
    Then each response status is 200
    And none of them is a redirect to "/auth/login"

  @AC-6 @FR-4
  Scenario: A page request without a session goes to sign-in with the return path
    Given no "access_token" and no "refresh_token" cookie
    When a browser requests "/insights/strategies/abc"
    Then the response is a 303 redirect to "/auth/login?redirect=%2Finsights%2Fstrategies%2Fabc"

  @AC-7 @FR-4
  Scenario: A session within 60 seconds of expiry is refreshed on the request that carries it
    Given an "access_token" that expires in 30 seconds and a valid "refresh_token"
    When a browser requests "/trader"
    Then identity's RefreshToken is called once
    And the response sets a new "access_token" and a new "refresh_token" cookie, both HttpOnly and SameSite=Lax
    And the page is served with status 200
    When the same cookies are sent on a POST to "/trader/api/xstockstrat.trading.v1.TradingService/ListOrders"
    Then the response status is 200, not Connect code "unauthenticated", and it sets the cookies once

  @AC-8 @FR-4
  Scenario: Identity headers a client sends never reach a handler
    Given a signed-in person whose user id is "u-1"
    When their browser sends "x-user-id: u-2" and "x-access-scope: 15" on a Connect call
    Then the backend call carries "x-user-id: u-1" and the scope of their own token
    And it carries an "x-trace-id" header

  @AC-9 @FR-5
  Scenario Outline: Each build theme's palette passes the kit's contrast pairs in light and dark
    Given the UI built with UI_THEME="<theme>"
    When "/auth/login" is opened with the theme cookie "tenantkit_theme=<mode>"
    Then every one of the kit's 22 palette tokens resolves to a colour
    And every pair of the kit's CONTRAST_PAIRS meets its minimum (4.5 for text, 3 for a border or the focus ring)
    And every kit fixed token equals the kit's own value

    Examples:
      | theme      | mode  |
      | staging    | light |
      | staging    | dark  |
      | production | light |
      | production | dark  |

  @AC-10 @FR-5
  Scenario: The UI's own hue tokens pass on the surfaces they are drawn on, in both modes
    Given the UI built with UI_THEME="staging"
    When "--buy", "--sell", "--paper", "--warning" and "--info" are measured as text on "--background" and on "--card"
    Then each ratio is at least 4.5 in light and in dark
    And each of "--series-1" to "--series-12" is at least 3 against "--card" and against "--background" in light and in dark

  @AC-11 @FR-5
  Scenario: The build theme is chosen at build time and cannot be mixed
    Given a build with UI_THEME="production" made in a tree that last built UI_THEME="staging"
    When the emitted CSS is read
    Then "--primary" in the dark block is the production value and the staging value appears nowhere
    And a build with UI_THEME="blue" fails with a message that names "staging" and "production"

  @AC-12 @FR-6
  Scenario: Light, Dark and Auto are applied before first paint and remembered
    Given a person on a device that prefers dark, with no stored choice
    When they open "/auth/login"
    Then the page is drawn dark, with "data-resolved" set to "dark" before any stylesheet loads
    When they choose "Light" in Change theme and reload
    Then the root element has data-theme="light" and the cookie "tenantkit_theme" is "light"

  @AC-13 @FR-6
  Scenario: An open chart follows a theme change
    Given the symbol page "/trader/positions/AAPL" open in the dark theme with its chart drawn
    When the person chooses "Light" in Change theme
    Then the chart's candles are redrawn in the light values of "--buy" and "--sell" without a reload

  @AC-14 @FR-7
  Scenario: The side nav shows five named groups and hides admin entries from a non-admin
    Given a person signed in with the trader scope (0x0B) at a 1280 px wide window
    When they open "/insights/opportunities"
    Then the Primary navigation has the groups "Decide", "Discover", "Engine", "Book" and "Settings", in that order
    And it has no entry "Users" or "Backfills"
    And the entry "Opportunities" has aria-current="page"

  @AC-15 @FR-7
  Scenario: A phone has three tabs and More
    Given a signed-in person at a 390 px wide window
    When they open "/trader/orders"
    Then the Primary navigation shows "Opportunities", "Exposure", "Orders" and "More"
    And "Orders" has aria-current="page"

  @AC-16 @FR-8
  Scenario: A workspace page is fluid and every panel on it is a card
    Given a signed-in person at a 1920 px wide window
    When they open "/trader"
    Then the page's content is as wide as the main area less its padding
    And every direct block of its grid has data-slot="card" and a heading that names it

  @AC-17 @FR-8
  Scenario: A settings page keeps the kit's form width
    Given a signed-in person at a 980 px wide window
    When they open "/accounts/profile"
    Then the page's content is 448 px wide

  @AC-18 @FR-8
  Scenario: Adding a record opens in a sheet over its own page
    Given a signed-in person on "/insights/watchlists" with JavaScript on
    When they activate "New watchlist"
    Then a dialog named "New watchlist" opens over the list and the address is "/insights/watchlists/new"
    When they open "/insights/watchlists/new" in a new tab
    Then the same form is a page with the h1 "New watchlist"

  @AC-19 @FR-9
  Scenario: The symbol chart is one image with a summary, zoom buttons and its data as a table
    Given 200 daily bars for "AAPL" and a strategy with the indicators "rsi" and "macd"
    When a signed-in person opens "/trader/positions/AAPL"
    Then there is an image named "AAPL price" with a text summary
    And the buttons "Zoom in", "Zoom out" and "Show all" are each 48 px square
    And "Chart data" opens a table with a row per bar and the columns "AAPL open", "AAPL high", "AAPL low", "AAPL close"
    And an indicator value that is unset at a bar is "—" in the table, never "0"

  @AC-20 @FR-9
  Scenario: Buy and sell are told apart without colour
    Given an order book with one buy order and one sell order
    When a signed-in person opens "/trader/orders"
    Then the buy order's badge reads "Buy" and the sell order's badge reads "Sell" as text
    And the "Buy" badge's text is the colour of "--buy" and the "Sell" badge's the colour of "--sell"

  @AC-21 @FR-10
  Scenario: Sign-in works with JavaScript off
    Given a browser with JavaScript off and the valid credentials "alice@example.com" / "correct horse battery staple"
    When the person submits the sign-in form on "/auth/login?redirect=%2Ftrader%2Forders" with "Remember me" checked
    Then the response sets the "access_token" cookie with Max-Age 1209600 and redirects to "/trader/orders"
    And with a wrong password the page shows "Incorrect username or password"

  @AC-22 @FR-10
  Scenario: A workspace page says it needs JavaScript
    Given a signed-in person with JavaScript off
    When they open "/trader"
    Then the page shows the notice "This screen needs JavaScript" and no empty panel

  @AC-23 @FR-11
  Scenario: A Connect call still produces its span, metric and log
    Given OTEL_ENABLED=true and a backend that answers ListOrders with code "unavailable"
    When a signed-in person calls "/trader/api/xstockstrat.trading.v1.TradingService/ListOrders"
    Then one SERVER span named for the method is exported
    And "ui.bff.requests" is incremented with the method and the outcome "unavailable"
    And a WARN log "bff upstream error" is emitted

  @AC-24 @FR-12
  Scenario: The image listens on port 3000 and names its theme
    Given the image built from services/xstockstrat-ui/Dockerfile with UI_THEME="production"
    When it is started with HOSTNAME="0.0.0.0" and inspected
    Then "GET http://<container>:3000/insights/api/health" answers 200
    And its label "io.xstockstrat.ui-theme" is "production"

  @AC-25 @FR-12
  Scenario: The CI script contract is intact
    Given services/xstockstrat-ui/package.json
    When its scripts are read
    Then "lint", "typecheck", "test:coverage" and "test:e2e" are all defined

  @AC-26 @FR-13
  Scenario Outline: Every page passes the kit's verification matrix
    Given a signed-in admin, the "<mode>" theme and a window <width> px wide
    When each page of the page list is opened with its fixture data
    Then axe reports 0 violations for wcag2a, wcag2aa, wcag21aa and best-practice
    And at 390 px every link, button, input, select, textarea and summary is at least 44 by 44 px
    And no text is smaller than 12 px except chart ticks at 11 px
    And the document does not scroll sideways, also at 200 % text

    Examples:
      | mode  | width |
      | light | 390   |
      | light | 980   |
      | light | 1280  |
      | dark  | 390   |
      | dark  | 980   |
      | dark  | 1280  |

  @AC-27 @FR-14
  Scenario: The config-wiring scan reads Svelte sources
    Given a ".svelte" file under services/xstockstrat-ui/src that reads the config key "ui.chart.indicator_history_bars"
    When scripts/check-config-wiring.mjs runs
    Then that read is reported in its inventory, and removing the key's seed makes the script fail naming the key

  @AC-28 @FR-14
  Scenario: Guards that name UI files point at files that exist
    Given packages/otel/produced-signals.tsv, scripts/config-wiring.json and the agent's test_tools_endpoint.py
    When each UI path they name is resolved from the repository root
    Then every path exists

  @AC-29 @FR-15
  Scenario: No durable document describes the UI as Next.js
    Given the root CLAUDE.md, services/xstockstrat-ui/CLAUDE.md, docs/patterns and the durable acceptance suites
    When they are searched for "Next.js", "next.config", "NextResponse", ".next/" and "shadcn"
    Then the only matches are in historical notes marked as removed or superseded by feature 391

  @AC-30 @FR-4 @FR-10
  Scenario: A save on an account page after the session ended is not reported as saved
    Given a person on "/accounts/profile" whose access token has expired and whose refresh token is revoked
    When they change "Display name" to "Dana" and choose Save
    Then no toast says the profile was saved
    And the form still shows "Dana" and offers a link "Sign in"
    And the action's result was a redirect with status 303 to "/login?redirect=%2Faccounts%2Fprofile"

  @AC-31 @FR-10
  Scenario: Sign out works with JavaScript off
    Given a signed-in person with JavaScript off on "/accounts/profile"
    When they choose "Sign out" in the navigation
    Then the "access_token" and "refresh_token" cookies are cleared
    And the browser lands on "/auth/login", not on a page of JSON

  @AC-32 @FR-8
  Scenario: A record form never puts what was typed in the address
    Given a signed-in trader on "/trader/accounts/new" before the page's scripts have run
    When they fill "API key" with "PK123" and press Enter
    Then no request is sent whose URL contains "PK123"

