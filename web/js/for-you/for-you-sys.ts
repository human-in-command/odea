import { $, h } from '../core/core.ts';
import { tp } from '../i18n/i18n-pure.js';
import { t } from '../i18n/i18n.js';

export type Row = import('./for-you-frieze-pure.ts').Row;

const sysOrigins: WeakMap<HTMLElement, { parent: Node, next: Node | null }> = new WeakMap();

const isSysHome = (el: HTMLElement | null) => {
  const p = el?.parentElement;
  return !!p && p.classList.contains('pt-main') && !!el?.classList.contains('pt-assemblages');
};

export function sysSectionOf(row: Row) {
  if (!row.target) return null;
  const sel = `#view-pourtoi ${row.target}`;
  const all = ([...document.querySelectorAll(sel)] as HTMLElement[]);
  const matches = all.length ? all : [($(sel) as HTMLElement | null)].filter((x) => !!x);
  for (const t of matches) {
    for (let cur = (t as HTMLElement | null); cur; cur = cur.parentElement) if (isSysHome(cur)) return cur;
  }
  for (const t of matches) {
    const shown = (t.closest('.pt-fr-shown') as HTMLElement | null);
    if (shown && shown.parentElement?.classList.contains('p2-carousel-stage')) return shown;
  }
  return null;
}

export function unshowSysSection(node: HTMLElement) {
  node.classList.remove('pt-fr-shown', 'pt-oc', 'p2-card');
  for (const nav of node.querySelectorAll(':scope > .p2-sys-nav')) nav.remove();
  const origin = sysOrigins.get(node);
  sysOrigins.delete(node);
  if (!origin) return;
  const { parent, next } = origin;
  node.remove();
  if ((parent as { isConnected?: boolean }).isConnected === false
    || (!(parent as HTMLElement).classList?.contains('pt-main') && !(parent as HTMLElement).closest?.('.pt-main'))) return;
  if (next && next.parentNode === parent) (next as ChildNode).before(node);
  else parent.appendChild(node);
}

export function syncSysNav(section: HTMLElement, bounds: { hasPrev: boolean, hasNext: boolean }, trackLen: number, onMove: (step: number) => void, stage?: HTMLElement, zone?: HTMLElement) {
  if (stage && zone && section.parentElement !== stage) {
    if (section.parentNode) sysOrigins.set(section, { parent: section.parentNode, next: section.nextSibling });
    section.remove();
    zone.before(section);
  }
  section.classList.add('pt-fr-shown', 'pt-oc', 'p2-card');
  for (const old of section.querySelectorAll(':scope > .p2-sys-nav')) old.remove();
  if (trackLen < 2) return;
  section.appendChild(h('div', { class: 'pt-actions p2-sys-nav' },
    h('button', { class: 'pt-g prec', type: 'button', disabled: !bounds.hasPrev || null, onclick: () => onMove(-1) },
      h('span', { text: tp('visio.prev_img') })),
    h('button', { class: 'pt-g suiv', type: 'button', disabled: !bounds.hasNext || null, onclick: () => onMove(1) },
      h('span', { text: t('pt.next_card') }))));
}

export function restoreSysSections(stage: HTMLElement | null | undefined) {
  if (!stage) return;
  for (const node of [...stage.children]) {
    if (node.classList.contains('pt-fr-shown')) unshowSysSection((node as HTMLElement));
  }
}
