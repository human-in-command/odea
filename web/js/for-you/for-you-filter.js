// @ts-check

import { clear, h } from '../core/core.js';
import { tp, currentAppLanguage } from '../i18n/i18n-pure.js';
import { tint } from './for-you-shape.js';
import { REQUESTS } from './for-you-frieze-pure.js';

/** @typedef {{ name: string, color: string | null, count: number }} Project */

/**
 * The requests of the system, then the waiting projects; those that do not fit go under "More".
 * @param {HTMLElement} bar
 * @param {number} requests
 * @param {Project[]} projects
 * @param {string | null} chosen
 * @param {number} width of the list
 * @param {(name: string | null) => void} choose
 */
export function drawFilter(bar, requests, projects, chosen, width, choose) {
  const fit = (width < 450 ? 3 : 4) - (requests ? 1 : 0);
  const sig = JSON.stringify([requests, projects, chosen, fit, currentAppLanguage()]);
  if (bar.dataset.sig === sig) return;
  bar.dataset.sig = sig;
  const chip = (/** @type {string | null} */ name, /** @type {string} */ label, /** @type {string | null} */ color, /** @type {number} */ count) => h('button', {
    class: 'pt-fr-chip', type: 'button', 'aria-pressed': String(chosen === name), style: tint(color),
    onclick: () => choose(name) },
  name ? h('i', { 'aria-hidden': 'true' }) : null, label, name ? h('em', { text: String(count) }) : null);
  const chips = projects.map((p) => chip(p.name, p.name, p.color, p.count));
  const asked = requests ? [chip(REQUESTS, tp('frise.filter_requests'), null, requests)] : [];
  clear(bar).append(...projects.length || requests ? [chip(null, tp('frise.filter_all'), null, 0), ...asked, ...chips.slice(0, fit)] : []);
  if (chips.length > fit) {
    bar.appendChild(h('details', { class: 'pt-fr-more' }, h('summary', { text: tp('frise.filter_more') }), h('div', {}, chips.slice(fit))));
  }
}
