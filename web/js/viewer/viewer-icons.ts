import { h } from '../core/core.ts';

const NS = 'http://www.w3.org/2000/svg';

function trace(...paths: string[]): SVGSVGElement {
  const svg = document.createElementNS(NS, 'svg') as SVGSVGElement;
  for (const [k, v] of [['viewBox', '0 0 16 16'], ['width', '20'], ['height', '20'],
    ['aria-hidden', 'true']]) svg.setAttribute(k, v);
  for (const d of paths) {
    const p = document.createElementNS(NS, 'path');
    for (const [k, v] of [['d', d], ['fill', 'none'], ['stroke', 'currentColor'],
      ['stroke-width', '1.4'], ['stroke-linecap', 'round'], ['stroke-linejoin', 'round']]) {
      p.setAttribute(k, v);
    }
    svg.appendChild(p);
  }
  return svg;
}

export const ICONS: Record<string, () => Element> = {
  fermer: () => trace('M3.5 3.5l9 9', 'M12.5 3.5l-9 9'),
  prec: () => trace('M10 3l-5 5 5 5'),
  suiv: () => trace('M6 3l5 5-5 5'),
  plus: () => trace('M8 3v10', 'M3 8h10'),
  moins: () => trace('M3 8h10'),
  ajuster: () => trace('M2.5 6V2.5H6', 'M10 2.5h3.5V6', 'M13.5 10v3.5H10', 'M6 13.5H2.5V10'),
  repondre: () => trace('M6.5 3L2.5 7l4 4', 'M2.5 7h7a4 4 0 014 4v1.5'),
  telecharger: () => trace('M8 2.5v8', 'M4.8 7.3l3.2 3.2 3.2-3.2', 'M2.5 13.5h11'),
  envoi: () => trace('M8 12.7V3.3', 'M4 7.3l4-4 4 4'),
};

export function button(cssClass: string, icon: string, label: string, onclick: () => void, text?: string): HTMLElement {
  const b = h('button', { class: `video-b ${cssClass}`, type: 'button', 'aria-label': label,
    title: label });
  b.appendChild(ICONS[icon]());
  if (text) b.appendChild(h('span', { class: 'video-b-t', text: text }));
  b.addEventListener('click', (ev: Event) => { ev.stopPropagation(); onclick(); });
  return b;
}
