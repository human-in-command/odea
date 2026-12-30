import { api, h } from '../core/core.ts';
import { SLOT_DISPLAY_ORDER, SLOT_NAMES } from '../core/tints-pure.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { COLOR_EVENT, projectPalette } from '../projects/project-catalog.ts';

export function colorSwatches({ worn, label, onChoose }: {
  worn: number | null | undefined;
  label: (name: string) => string;
  onChoose: (slot: number, button: HTMLButtonElement) => void;
}): HTMLButtonElement[] {
  const palette = projectPalette();
  const n = palette.slotCount;
  const current = worn == null || n === 0 ? -1 : ((worn % n) + n) % n;
  return SLOT_DISPLAY_ORDER.filter((i) => i < n).map((i) => {
    const text = label(tp(`net.color_name.${SLOT_NAMES[i]}`));
    const b = h('button', {
      class: 'repo-color',
      type: 'button',
      title: text,
      'aria-label': text,
      'aria-pressed': i === current ? 'true' : 'false',
      style: `background:${palette.slotColor(i)}`,
    }) as HTMLButtonElement;
    b.addEventListener('click', () => onChoose(i, b));
    return b;
  });
}

export async function saveRepoColor(repo: string, slot: number) {
  const saved = await api('PUT', '/api/v3/ui/network/color', { repo, slot }) as import('../../../tests/front/types/api.generated.js').Reply<'PUT /api/v3/ui/network/color'>;
  const color = saved && typeof saved.color === 'string' ? saved.color : null;
  window.dispatchEvent(new CustomEvent(COLOR_EVENT, { detail: { repo, slot, color } }));
  return saved;
}
