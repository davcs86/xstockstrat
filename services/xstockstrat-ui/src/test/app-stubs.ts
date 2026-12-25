// SvelteKit's $app modules exist only inside the app. A server module that reads a constant from the kit's main
// entry loads its components too, and those import these; the unit tests give them something inert to import.
export const page = {
  url: new URL('http://localhost/'),
  state: {},
  form: null,
  data: {},
  params: {},
};
export const navigating = { complete: null };
export const updated = { current: false, check: async () => false };
export const browser = false;
export const dev = false;
export const building = false;
const never = async (): Promise<never> => {
  throw new Error('$app is not available in a unit test');
};
export const goto = never;
export const invalidate = never;
export const invalidateAll = never;
export const refreshAll = never;
export const preloadData = never;
export const pushState = never;
export const replaceState = never;
export const afterNavigate = () => {};
export const beforeNavigate = () => {};
export const onNavigate = () => {};
export const applyAction = never;
export const deserialize = JSON.parse;
export const enhance = () => ({ destroy() {} });
