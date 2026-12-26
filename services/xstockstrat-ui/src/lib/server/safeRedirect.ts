// Only allow redirects back into a known basePath or to the OAuth approval page (open-redirect guard).
export function safeRedirect(target: string | null): string {
  if (
    target &&
    (target.startsWith('/trader') ||
      target.startsWith('/insights') ||
      target.startsWith('/config-ui') ||
      target.startsWith('/auth/oauth-approve?'))
  ) {
    return target;
  }
  return '/trader';
}
