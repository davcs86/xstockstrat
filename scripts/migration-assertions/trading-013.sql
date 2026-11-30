-- trading 013 deactivate_ownerless_broker_accounts (feature 379: AC-1, AC-4): run by migration-rerun.py after pass 3.
-- Fixtures live inside each BEGIN ... ROLLBACK, so nothing persists in the shared rerun DB.

-- Post-state: no active owner-less account survives the applied migration.
DO $$
DECLARE remaining INT;
BEGIN
  SELECT count(*) INTO remaining FROM trading.broker_accounts WHERE user_id = '' AND is_active;
  IF remaining > 0 THEN
    RAISE EXCEPTION 'trading 013: AC-1 post-state has % active user_id = '''' row(s)', remaining;
  END IF;
END $$;

-- AC-1: the up deactivates only the active owner-less row; a replay and the no-op down change nothing.
BEGIN;
INSERT INTO trading.broker_accounts (id, display_name, broker_type, is_paper, is_active, user_id, updated_at) VALUES
  ('6c9252af-393a-49a5-8af3-e36845249078', 'Alpaca 1', 1, TRUE, TRUE,  '',        '2026-05-31 00:00:00+00'),
  ('acct-owned-1',                         'Owned',    1, TRUE, TRUE,  'user-42', '2026-05-31 00:00:00+00'),
  ('acct-ownerless-old',                   'Old',      2, TRUE, FALSE, '',        '2026-05-31 00:00:00+00');
CREATE TEMP TABLE trading_013_before ON COMMIT DROP AS SELECT * FROM trading.broker_accounts;
\ir ../../services/xstockstrat-trading/migrations/013_deactivate_ownerless_broker_accounts.up.sql
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM trading.broker_accounts WHERE user_id = '' AND is_active) THEN
    RAISE EXCEPTION 'trading 013: AC-1 an active user_id = '''' row remains after the up';
  END IF;
  IF NOT EXISTS (SELECT 1 FROM trading.broker_accounts t JOIN trading_013_before b USING (id)
                  WHERE t.id = '6c9252af-393a-49a5-8af3-e36845249078'
                    AND NOT t.is_active AND t.user_id = ''
                    AND t.updated_at IS DISTINCT FROM b.updated_at
                    AND to_jsonb(t) - 'is_active' - 'updated_at' = to_jsonb(b) - 'is_active' - 'updated_at') THEN
    RAISE EXCEPTION 'trading 013: AC-1 6c9252af-... is not inactive with user_id '''', a new updated_at and every other column unchanged';
  END IF;
  IF EXISTS (SELECT 1 FROM trading.broker_accounts t FULL JOIN trading_013_before b USING (id)
              WHERE coalesce(t.id, b.id) <> '6c9252af-393a-49a5-8af3-e36845249078'
                AND to_jsonb(t) IS DISTINCT FROM to_jsonb(b)) THEN
    RAISE EXCEPTION 'trading 013: AC-1 the up changed a row other than 6c9252af-... (owned, already-inactive or non-fixture)';
  END IF;
END $$;
CREATE TEMP TABLE trading_013_after1 ON COMMIT DROP AS SELECT * FROM trading.broker_accounts;
\ir ../../services/xstockstrat-trading/migrations/013_deactivate_ownerless_broker_accounts.up.sql
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM trading.broker_accounts t FULL JOIN trading_013_after1 a USING (id)
              WHERE t.id IS NULL OR a.id IS NULL
                 OR t.is_active IS DISTINCT FROM a.is_active OR t.updated_at IS DISTINCT FROM a.updated_at) THEN
    RAISE EXCEPTION 'trading 013: AC-1 replaying the up changed a row''s is_active or updated_at';
  END IF;
END $$;
\ir ../../services/xstockstrat-trading/migrations/013_deactivate_ownerless_broker_accounts.down.sql
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM trading.broker_accounts t FULL JOIN trading_013_after1 a USING (id)
              WHERE to_jsonb(t) IS DISTINCT FROM to_jsonb(a)) THEN
    RAISE EXCEPTION 'trading 013: AC-1 the no-op down changed a row';
  END IF;
END $$;
ROLLBACK;

-- AC-4: with no matching row, an apply and a re-apply both succeed and change nothing.
BEGIN;
INSERT INTO trading.broker_accounts (id, display_name, broker_type, is_paper, is_active, user_id, updated_at) VALUES
  ('acct-owned-1',       'Owned', 1, TRUE, TRUE,  'user-42', '2026-05-31 00:00:00+00'),
  ('acct-ownerless-old', 'Old',   2, TRUE, FALSE, '',        '2026-05-31 00:00:00+00');
CREATE TEMP TABLE trading_013_ac4_before ON COMMIT DROP AS SELECT * FROM trading.broker_accounts;
\ir ../../services/xstockstrat-trading/migrations/013_deactivate_ownerless_broker_accounts.up.sql
\ir ../../services/xstockstrat-trading/migrations/013_deactivate_ownerless_broker_accounts.up.sql
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM trading.broker_accounts t FULL JOIN trading_013_ac4_before b USING (id)
              WHERE t.id IS NULL OR b.id IS NULL
                 OR t.is_active IS DISTINCT FROM b.is_active OR t.updated_at IS DISTINCT FROM b.updated_at) THEN
    RAISE EXCEPTION 'trading 013: AC-4 a no-match apply or re-apply changed a row''s is_active or updated_at';
  END IF;
END $$;
ROLLBACK;
