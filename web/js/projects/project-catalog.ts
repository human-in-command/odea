export type ProjectPalette = {
  colorOf: (slot: number | null | undefined, hex: string | null | undefined) => string,
  slotCount: number,
  slotColor: (slot: number) => string,
};

export const COLOR_KEY_ATTR = 'data-proj-color-key';
export const COLOR_EVENT = 'odea:project-color';

let palette: ProjectPalette = { colorOf: () => '', slotCount: 0, slotColor: () => '' };
let listening = false;

export function setProjectPalette(registered: ProjectPalette) {
  palette = registered;
}

export function projectPalette(): ProjectPalette {
  return palette;
}

export function paintProjectColor(el: unknown, color: string) {
  const node = (el as {style?: {setProperty?: (name: string, value: string) => void}});
  if (node && node.style && typeof node.style.setProperty === 'function') {
    node.style.setProperty('--proj-color', color);
  }
}

export function applyProjectColor(key: string, slot: number | null, hex: string | null) {
  const color = palette.colorOf(slot, hex);
  for (const el of document.querySelectorAll(`[${COLOR_KEY_ATTR}]`)) {
    if (el.getAttribute(COLOR_KEY_ATTR) === key) paintProjectColor(el, color);
  }
}

export function listenProjectColor() {
  if (listening) return;
  listening = true;
  window.addEventListener(COLOR_EVENT, (ev) => {
    const d = (ev as CustomEvent<{repo: string, slot: number | null, color: string | null}>).detail;
    if (d && typeof d.repo === 'string') applyProjectColor(d.repo, d.slot, d.color);
  });
}
