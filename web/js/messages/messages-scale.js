/*
 * Odea v2 — messages-scale.js: scale reduction of the wide blocks of a message (a table, a
 * Mermaid diagram, a formula): the block is shrunk to its width, down to a floor, so that it fits.
 * Pure of the message stream: the element it receives is the only input.
 *
 * Native ES module, no build tool; wired by messages.js.
 */

const SCALE_MIN = { tableau: 0.55, figure: 0.45 };
/**
 * Shrinks the content of the wide block `el` (table, Mermaid SVG, formula) so it fits its
 * width, without going below its floor.
 * @param {HTMLElement} el
 */
export function adjustScale(el) {
  const table = el.classList.contains('table-wrap');
  /** @type {HTMLElement | SVGElement | null} */
  const target = table ? el.querySelector('table')
    : el.classList.contains('mermaid-block') ? el.querySelector('svg')
      // firstElementChild is typed Element; the target is used as an HTML or SVG element (style.zoom).
      : el.classList.contains('math-block') ? /** @type {HTMLElement | null} */ (el.firstElementChild) : null;
  if (!target) return;
  const min = table ? SCALE_MIN.tableau : SCALE_MIN.figure;
  target.style.zoom = '';
  let z = 1;
  for (let i = 0; i < 6 && el.scrollWidth > el.clientWidth + 1 && z > min; i++) {
    z = Math.max(min, z * (el.clientWidth / el.scrollWidth) - 0.005);
    target.style.zoom = String(z);
  }
}
