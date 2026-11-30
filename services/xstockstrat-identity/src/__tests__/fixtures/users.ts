// Canonical identity.users row (C-13); catalogued in ./INVENTORY.md.
import { SEED_ADMIN_PASSWORD_HASH } from '../../grpc/identityServiceImpl';

export const USER_ROW = {
  user_id: 'u1',
  email: 'u@example.com',
  password_hash: SEED_ADMIN_PASSWORD_HASH,
  roles: ['trader'],
  is_active: true,
  created_at: new Date('2026-01-01T00:00:00Z'),
};
