// @ts-check

import { $, h } from '../core/core.js';
import { tp } from '../i18n/i18n-pure.js';
import { t } from '../i18n/i18n.js';

/** @typedef {import('./for-you-frieze-pure.js').Row} Row */

/** @type {WeakMap<HTMLElement, { parent: Node, next: Node | null }>} */
const sysOrigins = new WeakMap();

/** @param {HTMLElement | null} el */
const isSysHome = (el) => {
  const p = el?.parentElement;
  return !!p && (p.classList.contains('pt-steps') || p.classList.contains('pt-sides')
    || (p.classList.contains('pt-main') && (el.classList.contains('pt-assemblages') || el.classList.contains('pt-pinv-list'))));
};

/** @param {Row} row */
export function sysSectionOf(row) {
  if (!row.target) return null;
  const sel = `#view-pourtoi ${row.target}`;
  const all = /** @type {HTMLElement[]} */ ([...document.querySelectorAll(sel)]);
  const matches = all.length ? all : [/** @type {HTMLElement | null} */ ($(sel))].filter((x) => !!x);
  for (const t of matches) {
    for (let cur = /** @type {HTMLElement | null} */ (t); cur; cur = cur.parentElement) if (isSysHome(cur)) return cur;
  }
  for (const t of matches) {
    const shown = /** @type {HTMLElement | null} */ (t.closest('.pt-fr-shown'));
    if (shown && shown.parentElement?.classList.contains('p2-carousel-stage')) return shown;
  }
  return null;
}

/** @param {HTMLElement} node */
export function unshowSysSection(node) {
  node.classList.remove('pt-fr-shown', 'pt-oc', 'p2-card');
  for (const nav of node.querySelectorAll(':scope > .p2-sys-nav')) nav.remove();
  const origin = sysOrigins.get(node);
  sysOrigins.delete(node);
  if (!origin) return;
  const { parent, next } = origin;
  node.remove();
  if (/** @type {{ isConnected?: boolean }} */ (parent).isConnected === false
    || (!/** @type {HTMLElement} */ (parent).classList?.contains('pt-main') && !/** @type {HTMLElement} */ (parent).closest?.('.pt-main'))) return;
  if (next && next.parentNode === parent) /** @type {ChildNode} */ (next).before(node);
  else parent.appendChild(node);
}

/**
 * @param {HTMLElement} section
 * @param {{ hasPrev: boolean, hasNext: boolean }} bounds
 * @param {number} trackLen
 * @param {(step: number) => void} onMove
 * @param {HTMLElement} [stage]
 * @param {HTMLElement} [zone]
 */
export function syncSysNav(section, bounds, trackLen, onMove, stage, zone) {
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

/** @param {HTMLElement | null | undefined} stage */
export function restoreSysSections(stage) {
  if (!stage) return;
  for (const node of [...stage.children]) {
    if (node.classList.contains('pt-fr-shown')) unshowSysSection(/** @type {HTMLElement} */ (node));
  }
}
