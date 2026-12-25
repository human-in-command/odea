// @ts-check

import { clear, h } from '../core/core.js';
import { tp, currentAppLanguage } from '../i18n/i18n-pure.js';
import { tint } from './for-you-shape.js';
import { REQUESTS } from './for-you-frieze-pure.js';

/** @typedef {{ name: string, color: string | null, count: number }} Project */

/**
 * The requests of the system, then the waiting projects; those that do not fit go under "More".
 * As a `menu`, on narrow screens, they are all under one button that names the chosen one.
 * @param {HTMLElement} bar
 * @param {number} requests
 * @param {Project[]} projects
 * @param {string | null} chosen
 * @param {{ width: number, menu: boolean }} room the width of the list
 * @param {(name: string | null) => void} choose
 */
export function drawFilter(bar, requests, projects, chosen, { width, menu }, choose) {
  const fit = menu ? 0 : (width < 450 ? 3 : 4) - (requests ? 1 : 0);
  const sig = JSON.stringify([requests, projects, chosen, fit, menu, currentAppLanguage()]);
  if (bar.dataset.sig === sig) return;
  bar.dataset.sig = sig;
  const chip = (/** @type {string | null} */ name, /** @type {string} */ label, /** @type {string | null} */ color, /** @type {number} */ count) => h('button', {
    class: 'pt-fr-chip', type: 'button', 'aria-pressed': String(chosen === name), style: tint(color),
    onclick: () => choose(name) },
  name ? h('i', { 'aria-hidden': 'true' }) : null, label, name ? h('em', { text: String(count) }) : null);
  const chips = projects.map((p) => chip(p.name, p.name, p.color, p.count));
  const asked = requests ? [chip(REQUESTS, tp('frise.filter_requests'), null, requests)] : [];
  const all = chip(null, tp('frise.filter_all'), null, 0);
  if (menu) {
    const named = chosen === REQUESTS ? tp('frise.filter_requests') : chosen || tp('frise.filter_all');
    clear(bar).append(...projects.length || requests ? [h('details', { class: 'pt-fr-more' },
      h('summary', { text: named }), h('div', {}, all, ...asked, ...chips))] : []);
    return;
  }
  clear(bar).append(...projects.length || requests ? [all, ...asked, ...chips.slice(0, fit)] : []);
  if (chips.length > fit) {
    bar.appendChild(h('details', { class: 'pt-fr-more' }, h('summary', { text: tp('frise.filter_more') }), h('div', {}, chips.slice(fit))));
  }
}
