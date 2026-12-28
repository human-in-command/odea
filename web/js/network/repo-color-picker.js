import { api, h } from '../core/core.ts';
import { SLOT_DISPLAY_ORDER } from '../core/tints-pure.ts';
import { COLOR_EVENT, projectPalette } from '../projects/project-catalog.ts';

/**
 * @param {{
 *   worn: number | null | undefined,
 *   label: (n: number) => string,
 *   onChoose: (slot: number, button: HTMLButtonElement) => void,
 * }} opts
 * @returns {HTMLButtonElement[]}
 */
export function colorSwatches({ worn, label, onChoose }) {
  const palette = projectPalette();
  const n = palette.slotCount;
  const current = worn == null || n === 0 ? -1 : ((worn % n) + n) % n;
  return SLOT_DISPLAY_ORDER.filter((i) => i < n).map((i) => {
    const text = label(i + 1);
    const b = /** @type {HTMLButtonElement} */ (h('button', {
      class: 'repo-color',
      type: 'button',
      title: text,
      'aria-label': text,
      'aria-pressed': i === current ? 'true' : 'false',
      style: `background:${palette.slotColor(i)}`,
    }));
    b.addEventListener('click', () => onChoose(i, b));
    return b;
  });
}

/**
 * @param {string} repo
 * @param {number} slot
 */
export async function saveRepoColor(repo, slot) {
  /** @type {import('../../../tests/front/types/api.generated.js').Reply<'PUT /api/v3/ui/network/color'>} */
  const saved = await api('PUT', '/api/v3/ui/network/color', { repo, slot });
  const color = saved && typeof saved.color === 'string' ? saved.color : null;
  window.dispatchEvent(new CustomEvent(COLOR_EVENT, { detail: { repo, slot, color } }));
  return saved;
}
