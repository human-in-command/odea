// @ts-check

import { $, ago, api, clear, doSessionName, errorBox, h, humanAgent, navigate, sessionAddress } from '../core/core.ts';
import { tp } from '../i18n/i18n-pure.js';
import { t } from '../i18n/i18n.js';
import { forYouSpaceBadge, ptState, showForYouToast } from './for-you-shared.js';
import { getCurrentUser, isPlatformAdmin } from '../shell/state.js';
import { choiceBlock } from './for-you-system-choices.js';
import { extraNodes, gatewayResult } from './for-you-system-parts.js';
import { reconnectZone } from './for-you-system-reconnect.js';
import { permissionParts, timeLeft } from './for-you-permission.js';
import { systemViews, viewSignature } from './for-you-system-pure.js';

/** @typedef {import('./for-you-system-pure.js').SystemView} SystemView */
/** @typedef {import('./for-you-frieze-pure.js').Row} Row */
/**
 * @typedef {object} SystemHooks
 * @property {(inFlight: boolean) => void} onFlight
 * @property {() => void} onSent
 * @property {() => void} onOver
 * @property {() => void} onResize
 * @property {() => void} onKeep
 * @property {() => void} onRefresh
 */
/**
 * @typedef {object} CardParts
 * @property {(() => void)|null} end
 * @property {(Node|null)[]} body
 * @property {HTMLElement|null} answers
 * @property {HTMLElement} side
 * @property {(() => HTMLElement|null)} chosen
 * @property {HTMLInputElement|null} [reason]
 */

const names = () => ({ session: doSessionName, agent: humanAgent,
  admin: getCurrentUser() !== null && isPlatformAdmin() });

export const views = () => systemViews(ptState.data, names());

/** @param {Row|null|undefined} row */
export const isSystemCard = (row) => !!row && (row.kind === 'permission' || row.card === true);

/** @type {WeakMap<HTMLElement, () => void>} */
const ends = new WeakMap();

/** @param {SystemView} view */
function screenLink(view) {
  const thread = view.threadId;
  const href = thread != null ? `/threads/${thread}` : view.screen.href;
  return h('a', { class: 'link pt-sys-go', href, title: thread != null ? view.threadSubject || null : null,
    text: thread != null ? tp('sys.open_thread') : view.screen.label,
    onclick: (/** @type {Event} */ ev) => { ev.preventDefault(); navigate(href); } });
}

/**
 * @param {SystemView} view
 * @param {SystemHooks} hooks
 * @returns {CardParts}
 */
function seenParts(view, hooks) {
  const stat = h('div', { class: 'pt-qstat' });
  const action = view.seen;
  const button = action ? h('button', { class: 'btn primary', type: 'button', text: action.label || tp('pt.seen') }) : null;
  button?.addEventListener('click', async () => {
    if (!action) return;
    button.disabled = true;
    clear(stat);
    hooks.onFlight(true);
    try {
      await api('POST', action.path, action.body);
    } catch (e) {
      hooks.onFlight(false);
      button.disabled = false;
      if (e.status !== 401) stat.appendChild(errorBox(e));
      return;
    }
    hooks.onFlight(false);
    hooks.onSent();
    hooks.onRefresh();
  });
  const link = view.link || (view.kind === 'handoff' && view.threadId != null ? view.screen : null);
  const more = link ? h('a', { class: button ? 'link' : 'btn primary', href: link.href, text: link.label,
    onclick: (/** @type {Event} */ ev) => { ev.preventDefault(); navigate(link.href); } }) : null;
  return { end: null, body: [], answers: null, chosen: () => null,
    side: h('div', { class: 'pt-sys-seen' }, button, more, stat) };
}

/** @type {Map<string, {id: string|null, reason: string}>} */
const choices = new Map();

/**
 * @param {SystemView} view
 * @param {SystemHooks} hooks
 * @returns {CardParts}
 */
function choiceParts(view, hooks) {
  let held = choices.get(view.key);
  if (!held) { held = { id: null, reason: '' }; choices.set(view.key, held); }
  const block = choiceBlock(view.choices, { held, send: async (choice, reason) => {
    hooks.onFlight(true);
    let answer;
    try {
      answer = await api('POST', choice.path, choice.reason ? { ...choice.body, [choice.reason.field]: reason || null } : choice.body);
    } finally {
      hooks.onFlight(false);
    }
    choices.delete(view.key);
    if (choice.toast) showForYouToast(choice.toast);
    if (choice.result === 'gateway') {
      hooks.onKeep();
      const card = block.side.closest('.pt-fr-sys');
      if (card) gatewayResult(/** @type {HTMLElement} */ (card), view, answer, hooks.onSent);
      return;
    }
    if (!choice.stays) hooks.onSent();
    hooks.onRefresh();
  } });
  return { end: null, body: [], answers: block.answers, side: block.side, chosen: block.chosen };
}

/** @param {SystemView} view */
function detailsNode(view) {
  if (!view.details.length) return null;
  return h('details', { class: 'pt-sys-details' }, h('summary', { text: tp('sys.details') }),
    h('dl', null, view.details.flatMap((d) => [h('dt', { text: d.label }), h('dd', { text: d.text })])));
}

/**
 * @param {SystemView} view
 * @param {SystemHooks} hooks
 */
function systemCard(view, hooks) {
  const permission = view.kind === 'permission' ? /** @type {Parameters<typeof permissionParts>[0]} */ (view.item) : null;
  const parts = permission && !view.seen ? permissionParts(permission, hooks)
    : view.kind === 'disconnection' ? { ...seenParts(view, hooks), side: reconnectZone(view.item, () => { hooks.onSent(); hooks.onRefresh(); }) }
      : view.choices.length ? choiceParts(view, hooks) : seenParts(view, hooks);
  const card = h('article', { class: 'pt-card pt-fr-sys' + (permission ? ' pt-fr-perm' : ''),
    'aria-label': view.title },
  h('div', { class: 'pt-cwho', title: permission ? sessionAddress(permission) : view.who },
    h('span', { class: 'pt-cfil', text: view.who }),
    view.project && view.project !== view.who ? h('b', { class: 'pt-cname', text: view.project }) : null,
    view.at ? h('span', { class: 'pt-cage', dataset: { at: view.at }, text: ago(view.at) }) : null,
    forYouSpaceBadge(view.item),
    screenLink(view)),
  h('h2', { class: 'pt-ctitle', text: view.title }),
  h('div', { class: 'pt-cbody pt-qtext deplie' }, view.lines.map((text) => h('p', { text })), extraNodes(view), parts.body,
    detailsNode(view)),
  parts.answers,
  parts.side);
  if (view.aid != null) card.dataset.aid = String(view.aid);
  if (parts.end) ends.set(card, parts.end);
  card.dataset.key = view.key;
  card.dataset.sig = viewSignature(view);
  card.addEventListener('keydown', (/** @type {KeyboardEvent} */ ev) => {
    const chosen = parts.chosen();
    if (ev.key !== 'Escape' || !chosen) return;
    ev.preventDefault();
    ev.stopPropagation();
    chosen.click();
  });
  card.querySelector('.pt-sys-details')?.addEventListener('toggle', () => hooks.onResize());
  return card;
}

/**
 * @param {HTMLElement} card
 * @param {SystemView} view
 */
function markOver(card, view) {
  if ($('.pt-perm-over', card)) return;
  ends.get(card)?.();
  for (const el of /** @type {NodeListOf<HTMLButtonElement|HTMLInputElement>} */ (card.querySelectorAll('.pt-copt, .pt-free input, .pt-free button, .pt-sys-seen button'))) {
    el.disabled = true;
  }
  const side = $('.pt-free', card) || $('.pt-sys-seen', card) || card;
  side.appendChild(h('p', { class: 'pt-perm-over', role: 'status',
    text: tp(view.kind === 'permission' ? 'perm.over' : 'sys.over') }));
}

/** @param {string} usual @param {number} decisions the questions and documents waiting here */
export function wholeTitle(usual, decisions) {
  if (!ptState.data) return usual;
  const n = decisions + views().filter((v) => v.asks && !ptState.sysSettled.has(v.key)).length;
  if (!n) return usual;
  return n === 1 ? t('pt.one_decision') : t('pt.n_decisions', { n });
}

/** @param {HTMLElement} h1 the only writer of the screen title */
function paintTitle(h1) {
  const { usual, waiting } = h1.dataset;
  if (!usual) return;
  const title = ptState.openInfo ? tp('sys.info_title') : wholeTitle(usual, Number(waiting) || 0);
  if (h1.textContent !== title) h1.textContent = title;
}

/**
 * @param {HTMLElement} h1
 * @param {string} usual the title when no decision waits
 * @param {number} decisions
 */
export function writeTitle(h1, usual, decisions) {
  h1.dataset.usual = usual;
  h1.dataset.waiting = String(decisions);
  paintTitle(h1);
}

/** @param {Row|undefined} open */
export function followTitle(open) {
  ptState.openInfo = !!open?.card && !views().find((v) => v.key === open.key)?.asks;
  const h1 = $('#view-pourtoi .pt-hero .pt-h1');
  if (h1) paintTitle(h1);
}

const OVER_MS = 3000;

/**
 * @typedef {object} PaneHooks
 * @property {() => Row | undefined} open
 * @property {(key: string) => string | null} nextFrom
 * @property {(key: string, wait?: number) => void} leave
 * @property {() => void} update
 * @property {() => void} show
 * @property {() => void} resized
 */

/**
 * @param {PaneHooks} list
 */
export function systemPane(list) {
  /** @type {Row | null} */
  let over = null;
  /** @type {SystemView | null} */
  let shown = null;
  /** @type {Row | null} an answered card still showing what the answer returned */
  let held = null;

  function overThenNext(/** @type {Row} */ row) {
    over = row;
    setTimeout(() => {
      if (over !== row) return;
      over = null;
      const key = list.nextFrom(row.key);
      ptState.sysSettled.add(row.key);
      if (key) list.leave(key);
      else list.update();
    }, OVER_MS);
  }

  function sent(/** @type {string} */ key) {
    if (held?.key === key) held = null;
    ptState.sysSettled.add(key);
    const next = list.nextFrom(key);
    if (next) list.leave(next, 450);
    else list.update();
  }

  /** @param {SystemView} view @param {HTMLElement} main */
  const build = (view, main) => systemCard(view, {
    onFlight: (on) => { if (on) ptState.sends.add(view.key); else ptState.sends.delete(view.key); },
    onSent: () => sent(view.key),
    onOver: () => {
      const row = list.open();
      if (row && row.key === view.key) { overThenNext(row); list.show(); }
    },
    onKeep: () => { const row = list.open(); if (row?.key === view.key) held = row; },
    onRefresh: () => { ptState.callbacks.refreshForYou?.('geste'); },
    onResize: () => { const card = $('.pt-fr-sys', main); if (card) delete card.dataset.holds; list.resized(); },
  });

  return {
    reset() { over = null; shown = null; held = null; choices.clear(); },
    kept: (/** @type {string | null} */ selected) => [over, held].find((r) => r && r.key === selected) || null,
    /**
     * @param {Row | undefined} row
     * @param {() => Row[]} read
     */
    watch(row, read) {
      if (row && isSystemCard(row) && over?.key !== row.key && held?.key !== row.key && !ptState.sysSettled.has(row.key)
        && !read().some((r) => r.key === row.key)) overThenNext(row);
    },
    /**
     * @param {HTMLElement} main
     * @param {HTMLElement} zone
     * @param {Row | undefined} row
     * @returns {boolean}
     */
    show(main, zone, row) {
      const wanted = row && isSystemCard(row) ? row.key : null;
      if (wanted) shown = views().find((v) => v.key === wanted) || shown;
      const view = wanted && shown?.key === wanted ? shown : null;
      let card = $('.pt-fr-sys', main);
      if (held && held.key !== wanted) held = null;
      if (card && (!view || card.dataset.key !== wanted || (held?.key !== wanted && card.dataset.sig !== viewSignature(view)))) { card.remove(); card = null; }
      if (!view || !wanted) return false;
      if (!card) {
        card = build(view, main);
        zone.before(card);
      }
      const age = $('.pt-cage', card);
      if (age && view.at) age.textContent = ago(view.at);
      if (view.kind === 'permission') timeLeft(card, /** @type {Parameters<typeof timeLeft>[1]} */ (view.item));
      if (over?.key === wanted) markOver(card, view);
      return true;
    },
  };
}
