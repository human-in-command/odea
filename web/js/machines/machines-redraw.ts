
import { restorable } from './machines-view-pure.ts';
const fieldsOf = (el: HTMLElement) => el.querySelectorAll(FIELDS) as NodeListOf<HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement>;
const detailsOf = (el: HTMLElement) => el.querySelectorAll('details[data-key]') as NodeListOf<HTMLDetailsElement>;
const boxesOf = (el: HTMLElement) => el.querySelectorAll('[data-keep-hidden][data-key]') as NodeListOf<HTMLElement>;
export const titleOf = (el: HTMLElement) => el.querySelector('h1');

export type SavedState = {value?: string, start?: number | null, end?: number | null, open?: boolean, hidden?: boolean};
const FIELDS = 'input:not([type=checkbox]):not([type=radio]), select, textarea';
const keyOf = (n: Element) => (n instanceof HTMLElement && n.dataset.key) || n.id || null;
export function typingIn(el: HTMLElement): boolean {
  // Focused element is any Element; only a field carries a value to poll.
  const a = (document.activeElement as HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement | null);
  return !!a && el.contains(a) && a.hasAttribute('data-poll-free') && a.value !== '';
}

export function captureView(el: HTMLElement) {
  const saved: Map<string, SavedState> = new Map();
  fieldsOf(el).forEach((n) => {
    const k = keyOf(n);
    if (!k) return;
    let start: number | null = null;
    let end: number | null = null;
    try { if ('selectionStart' in n) { start = n.selectionStart; end = n.selectionEnd; } } catch (e) { /* number: no caret */ }
    saved.set(`field|${k}`, { value: n.value, start, end });
  });
  detailsOf(el).forEach((n) => saved.set(`fold|${n.dataset.key}`, { open: n.open }));
  boxesOf(el).forEach((n) => saved.set(`box|${n.dataset.key}`, { hidden: n.hidden }));
  const a = document.activeElement;
  const focus = a && el.contains(a) && a !== el ? (a.matches(FIELDS) ? `field|${keyOf(a)}` : keyOf(a)) : null;
  return { saved, focus };
}

export function restoreView(el: HTMLElement, { saved, focus }: { saved: Map<string, SavedState>, focus: string | null }) {
  fieldsOf(el).forEach((n) => {
    const r = restorable(saved.get(`field|${keyOf(n)}`), 'field');
    if (!r || !('value' in r)) return;
    n.value = r.value;
    if (focus === `field|${keyOf(n)}`) {
      n.focus({ preventScroll: true });
      try { if ('setSelectionRange' in n) n.setSelectionRange(r.start, r.end); } catch (e) { /* no caret */ }
    }
  });
  detailsOf(el).forEach((n) => {
    const r = restorable(saved.get(`fold|${n.dataset.key}`), 'fold');
    if (r && 'open' in r) n.open = r.open;
  });
  boxesOf(el).forEach((n) => {
    const r = restorable(saved.get(`box|${n.dataset.key}`), 'box');
    if (r && 'hidden' in r) n.hidden = r.hidden;
  });
  if (focus && !focus.startsWith('field|')) {
    const n = [...el.querySelectorAll('[data-key], [id]')].find((x) => keyOf(x) === focus);
    if (n instanceof HTMLElement) n.focus({ preventScroll: true });
  }
}