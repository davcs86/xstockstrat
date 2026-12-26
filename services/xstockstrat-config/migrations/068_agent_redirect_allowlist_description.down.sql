-- Migration: 068_agent_redirect_allowlist_description.down.sql
-- Service: xstockstrat-config, feature 407. Restores the earlier description text.

UPDATE config.config_values
SET description = 'Comma-separated exact redirect URIs; empty = require `https://` at registration only'
WHERE namespace = 'agent'
  AND key = 'oauth.allowed_redirect_uris'
  AND description = 'Comma-separated exact redirect URIs that may register; empty = registration is refused';
