-- Migration: 068_agent_redirect_allowlist_description.up.sql
-- Service: xstockstrat-config, feature 407. Description only; stored keys are namespace-relative (045 CHECK).

UPDATE config.config_values
SET description = 'Comma-separated exact redirect URIs that may register; empty = registration is refused'
WHERE namespace = 'agent'
  AND key = 'oauth.allowed_redirect_uris'
  AND description = 'Comma-separated exact redirect URIs; empty = require `https://` at registration only';
