import { h } from '../core/core.js';
import { tp } from '../i18n/i18n-pure.js';
import { colorSwatches, saveRepoColor } from '../network/repo-color-picker.js';
import { COLOR_KEY_ATTR, paintProjectColor, projectPalette } from './project-catalog.js';

/**
 * @typedef {{color_key: string, display_name: string, color_slot: number, color_hex: string | null}} ColoredProject
 */

/** @param {ColoredProject} repo */
export function projectColorDot(repo) {
  const dot = h('span', { class: 'proj-color-dot', 'aria-hidden': 'true', [COLOR_KEY_ATTR]: repo.color_key });
  paintProjectColor(dot, projectPalette().colorOf(repo.color_slot, repo.color_hex));
  return dot;
}

/**
 * @param {ColoredProject} repo
 * @param {() => void} onClose
 */
export function projectColorPalette(repo, onClose) {
  const group = h('div', {
    class: 'proj-color-palette',
    role: 'group',
    'aria-label': tp('net.repo_color_aria', { repo: repo.display_name }),
  });
  const swatches = colorSwatches({
    worn: repo.color_slot,
    label: (n) => tp('repos.color_swatch', { n }),
    onChoose: async (slot, b) => {
      try {
        await saveRepoColor(repo.color_key, slot);
        onClose();
      } catch (err) {
        const e = /** @type {{message?: string, body?: {why?: string}}} */ (err);
        b.classList.add('err');
        b.title = (e.body && e.body.why) || e.message || tp('net.color_err');
      }
    },
  });
  group.append(...swatches);
  group.addEventListener('keydown', (/** @type {KeyboardEvent} */ ev) => {
    if (ev.key !== 'Escape') return;
    ev.stopPropagation();
    onClose();
  });
  return group;
}
