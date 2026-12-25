// The design system's layout floor, measured in the page (carried over from the kit's generated tenant):
// every control at least 44 × 44 px, text at least 12 px, and no sideways scroll.
export const TARGETS = 'a, button, input, select, textarea, summary, [role=button]';
export const MIN_TARGET = 44;
export const MIN_TEXT = 12;
// Layout rounds to fractions of a pixel: 2.75rem is 44 px, never 43.99.
export const EPSILON = 0.01;

export type Floor = {
  root: Element | null;
  selector: string;
  minTarget: number;
  minText: number;
  epsilon: number;
};

/** The controls and text under root (the open sheet or dialog, else the page) that miss the floor. Runs in the page. */
export function measure({ root, selector, minTarget, minText, epsilon }: Floor) {
  const scope = root ?? document.body;
  // Off-screen until focused (a skip link, sr-only text) or hidden: neither a target nor visible text.
  const hidden = (el: Element) => {
    if (!el.checkVisibility({ visibilityProperty: true, opacityProperty: true })) return true;
    for (let a: Element | null = el; a; a = a.parentElement) {
      const style = getComputedStyle(a);
      if (style.clip !== 'auto' && style.position === 'absolute') return true;
      if (style.clipPath === 'inset(50%)') return true;
    }
    const box = el.getBoundingClientRect();
    return box.width <= 1 && box.height <= 1;
  };
  const describe = (el: Element) => {
    const type = el.getAttribute('type');
    const name =
      el.getAttribute('aria-label') ||
      (el.textContent ?? '').replace(/\s+/g, ' ').trim() ||
      el.getAttribute('name') ||
      '';
    return `<${el.tagName.toLowerCase()}${type ? ` type=${type}` : ''}> "${name.slice(0, 60)}"`;
  };
  const small: string[] = [];
  for (const el of [scope, ...scope.querySelectorAll(selector)]) {
    if (!el.matches(selector) || hidden(el)) continue;
    if (el instanceof HTMLInputElement && el.type === 'hidden') continue;
    // Not a pointer target: the platform's own input behind a custom checkbox, say.
    if (getComputedStyle(el).pointerEvents === 'none') continue;
    // A checkbox or radio inside its label: the whole row is the target.
    const label = el.closest('label');
    const labels = 'labels' in el ? (el.labels as NodeListOf<HTMLLabelElement> | null) : null;
    const target = label && labels && [...labels].includes(label) ? label : el;
    const box = target.getBoundingClientRect();
    if (box.width < minTarget - epsilon || box.height < minTarget - epsilon) {
      small.push(`${describe(el)} is ${+box.width.toFixed(2)} × ${+box.height.toFixed(2)} px`);
    }
  }
  const tiny: string[] = [];
  const walker = document.createTreeWalker(scope, NodeFilter.SHOW_TEXT);
  for (let node = walker.nextNode(); node; node = walker.nextNode()) {
    const text = (node.textContent ?? '').replace(/\s+/g, ' ').trim();
    const el = node.parentElement;
    if (!text || !el || hidden(el)) continue;
    const size = parseFloat(getComputedStyle(el).fontSize);
    if (size < minText - epsilon) tiny.push(`"${text.slice(0, 60)}" is ${size} px`);
  }
  return { small, tiny: [...new Set(tiny)] };
}

/**
 * How far the page, and the open sheet or dialog, scroll sideways; when either does, the innermost elements that
 * stick out, to name the cause. A table scrolls inside its own region, which is allowed. Runs in the page.
 */
export function overflow(root: Element | null) {
  const scroller = document.scrollingElement!;
  const page = Math.max(0, scroller.scrollWidth - innerWidth);
  const sheet = root ? Math.max(0, root.scrollWidth - root.clientWidth) : 0;
  const right = root ? Math.min(innerWidth, root.getBoundingClientRect().right) : innerWidth;
  const past =
    page + sheet === 0
      ? []
      : [...(root ?? document.body).querySelectorAll('*')]
          .filter((el) => el.getBoundingClientRect().right > right + 0.5 && el.checkVisibility())
          .filter((el, _, all) => !all.some((other) => other !== el && el.contains(other)))
          .slice(0, 5)
          .map(
            (el) => `<${el.tagName.toLowerCase()}> "${(el.textContent ?? '').trim().slice(0, 40)}"`,
          );
  return { page, ...(root ? { sheet } : {}), past };
}
