import { h } from '../core/core.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { colorSwatches, saveRepoColor } from '../network/repo-color-picker.ts';
import { COLOR_KEY_ATTR, paintProjectColor, projectPalette } from './project-catalog.ts';

export type ColoredProject = {color_key: string, display_name: string, color_slot: number, color_hex: string | null};

export function projectColorDot(repo: ColoredProject) {
  const dot = h('span', { class: 'proj-color-dot', 'aria-hidden': 'true', [COLOR_KEY_ATTR]: repo.color_key });
  paintProjectColor(dot, projectPalette().colorOf(repo.color_slot, repo.color_hex));
  return dot;
}

export function projectColorPalette(repo: ColoredProject, onClose: () => void) {
  const group = h('div', {
    class: 'proj-color-palette',
    role: 'group',
    'aria-label': tp('net.repo_color_aria', { repo: repo.display_name }),
  });
  const swatches = colorSwatches({
    worn: repo.color_slot,
    label: (name) => tp('repos.color_swatch', { name }),
    onChoose: async (slot, b) => {
      try {
        await saveRepoColor(repo.color_key, slot);
        onClose();
      } catch (err) {
        const e = (err as {message?: string, body?: {why?: string}});
        b.classList.add('err');
        b.title = (e.body && e.body.why) || e.message || tp('net.color_err');
      }
    },
  });
  group.append(...swatches);
  group.addEventListener('keydown', (ev: KeyboardEvent) => {
    if (ev.key !== 'Escape') return;
    ev.stopPropagation();
    onClose();
  });
  return group;
}
