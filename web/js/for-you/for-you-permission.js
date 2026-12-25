// @ts-check

import { $, api, clear, doSessionName, errorBox, h, sessionAddress } from '../core/core.js';
import { currentAppLanguage, tp } from '../i18n/i18n-pure.js';
import { formatHourMinute } from '../core/formats-pure.js';
import { requestActions } from '../threads/thread-permission.js';
import { isRequest, minutesLeft, permissionSignature, threadInstruction } from '../threads/permission-pure.js';
import { forYouCorner, ptState } from './for-you-shared.js';

/** @typedef {import('../threads/permission-pure.js').PermissionCard & {id: number, repo?: string|null, spaces?: string[]|null, all_spaces?: boolean} & Parameters<typeof doSessionName>[0]} Permission */
/**
 * @typedef {object} PermissionHooks
 * @property {(inFlight: boolean) => void} onFlight
 * @property {() => void} onSent
 * @property {() => void} onOver
 * @property {() => void} onResize
 */

/** @type {Set<number>} */
const expanded = new Set();
/** @type {Map<number, string>} */
const done = new Map();
/** @type {WeakMap<HTMLElement, () => void>} */
const ends = new WeakMap();

const HELD = 'odea.pt-perm.';

/** @param {Permission} p @returns {{ d?: string|null, r?: string, sha?: string }} */
function readHeld(p) {
  try {
    const held = JSON.parse(sessionStorage.getItem(HELD + p.id) || '{}');
    return held.sha === (p.input_sha256 || '') ? held : {};
  } catch (e) { return {}; }
}

/** @param {Permission} p @param {{ d?: string|null, r?: string }} change */
function hold(p, change) {
  try {
    sessionStorage.setItem(HELD + p.id, JSON.stringify({ ...readHeld(p), ...change, sha: p.input_sha256 || '' }));
  } catch (e) { /* refused: the choice lives on the card */ }
}

/** @param {Permission} p */
export const permissionKey = (p) => `perm-${p.id}`;

/** @param {Permission} p */
const permissionSig = (p) => JSON.stringify(permissionSignature(p));

/** @param {Permission} p */
export function permissionTitle(p) {
  if (isRequest(p)) return tp('perm.ask_title');
  return p.tool ? tp('perm.wait_title_tool', { tool: p.tool }) : tp('perm.wait_title');
}

/** @param {string} letter @param {string} name @param {string} detail */
function answer(letter, name, detail) {
  const label = h('span', { class: 'pt-copt-l', text: name });
  const sub = h('span', { class: 'pt-copt-d', text: detail });
  const button = h('button', { class: 'pt-copt', type: 'button', 'aria-pressed': 'false' },
    h('span', { class: 'pt-k', text: letter }),
    h('span', { class: 'pt-copt-t' }, label, sub));
  return { button, label, hint: sub };
}

/**
 * @param {Permission} p
 * @param {PermissionHooks} hooks
 */
function request(p, hooks) {
  const allow = answer('A', tp('perm.allow'), tp('perm.allow_detail'));
  const deny = answer('B', tp('perm.deny'), tp('perm.deny_detail'));
  const send = h('button', { class: 'btn primary', type: 'button', text: tp('pt.send') });
  const held = readHeld(p);
  let chosen = held.d || null;
  const g = requestActions(p, expanded, done, {
    shownDesc: p.description || '',
    onToggle: () => hooks.onResize(),
    steps: {
      allow: allow.button, label: allow.label, hint: allow.hint, deny: deny.button, send,
      chosen: () => chosen,
      choose: (decision) => { chosen = decision; hold(p, { d: decision }); },
      onFlight: hooks.onFlight,
      onSent: hooks.onSent,
      onOver: hooks.onOver,
    },
  });
  g.reason.value = held.r || '';
  g.reason.addEventListener('input', () => hold(p, { r: g.reason.value }));
  const answerable = (p.options || []).length > 0;
  const instruction = p.instruction || threadInstruction(p);
  return {
    end: g.end,
    body: [p.description && p.description !== p.command ? h('p', { text: p.description }) : null,
      p.command ? h('pre', { class: 'pt-permission-cmd', text: p.command }) : null,
      h('p', { class: 'pt-perm-meta', text: [p.tool, p.machine].filter(Boolean).join(' · ') }),
      g.details],
    answers: answerable ? h('div', { class: 'pt-copts' }, allow.button, g.notice, deny.button) : null,
    side: h('div', { class: 'pt-free' }, answerable ? [g.reason, h('div', { class: 'pt-reply' }, send)] : null,
      h('p', { class: 'pt-perm-left' }),
      instruction ? h('p', { class: 'pt-perm-meta', text: instruction }) : null, g.stat),
    reason: g.reason,
    chosen: () => (chosen === 'allow' ? allow.button : chosen === 'deny' ? deny.button : null),
  };
}

/**
 * @param {Permission} p
 * @param {PermissionHooks} hooks
 */
function wait(p, hooks) {
  const stat = h('div', { class: 'pt-qstat' });
  const seen = h('button', { class: 'btn', type: 'button', text: tp('pt.seen') });
  seen.addEventListener('click', async () => {
    seen.disabled = true;
    try {
      await api('POST', `/api/v3/ui/actions/${p.id}/close`, { state: 'cancelled' });
    } catch (e) {
      seen.disabled = false;
      if (e.status !== 401) clear(stat).appendChild(errorBox(e));
      return;
    }
    hooks.onSent();
  });
  const what = p.description || p.tool;
  return {
    end: null,
    body: [what ? h('pre', { class: 'pt-permission-cmd', text: what }) : null,
      h('p', { text: p.instruction || '' })],
    answers: null,
    side: h('div', { class: 'pt-free' }, seen, stat),
    reason: null,
    chosen: () => null,
  };
}

/**
 * @param {Permission} p
 * @param {PermissionHooks} hooks
 * @returns {HTMLElement}
 */
function permissionCard(p, hooks) {
  const parts = isRequest(p) ? request(p, hooks) : wait(p, hooks);
  const since = p.since ? formatHourMinute(new Date(p.since), currentAppLanguage()) : '';
  const card = h('article', { class: 'pt-card pt-fr-perm', 'aria-label': tp('perm.card_aria') },
    h('div', { class: 'pt-cwho', title: sessionAddress(p) },
      h('span', { class: 'pt-cfil', text: doSessionName(p) }),
      p.repo ? h('b', { class: 'pt-cname', text: p.repo }) : null,
      forYouCorner(p, h('span', { class: 'pt-cage', text: since }))),
    h('h2', { class: 'pt-ctitle', text: permissionTitle(p) }),
    h('div', { class: 'pt-cbody pt-qtext deplie' }, parts.body),
    parts.answers,
    parts.side);
  if (parts.end) ends.set(card, parts.end);
  card.dataset.key = permissionKey(p);
  card.dataset.sig = permissionSig(p);
  card.addEventListener('keydown', (/** @type {KeyboardEvent} */ ev) => {
    const chosen = parts.chosen();
    if (ev.key !== 'Escape' || !chosen) return;
    ev.preventDefault();
    ev.stopPropagation();
    chosen.click();
  });
  timeLeft(card, p);
  return card;
}

/**
 * @param {HTMLElement} card
 * @param {Permission} p
 */
function timeLeft(card, p) {
  const line = $('.pt-perm-left', card);
  if (!line) return;
  const min = isRequest(p) ? minutesLeft(p, Date.now()) : null;
  const text = min === null ? '' : tp('perm.takes_over', { min });
  if (line.textContent !== text) line.textContent = text;
}

/**
 * @param {HTMLElement} card
 */
function markOver(card) {
  if ($('.pt-perm-over', card)) return;
  ends.get(card)?.();
  for (const el of /** @type {NodeListOf<HTMLButtonElement|HTMLInputElement>} */ (card.querySelectorAll('.pt-copt, .pt-free input, .pt-free button'))) {
    el.disabled = true;
  }
  const side = $('.pt-free', card) || card;
  side.appendChild(h('p', { class: 'pt-perm-over', role: 'status', text: tp('perm.over') }));
}

const OVER_MS = 3000;

/** @typedef {import('./for-you-frieze-pure.js').Row} Row */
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
export function permissionPane(list) {
  /** @type {Row | null} */
  let over = null;
  /** @type {Permission | null} */
  let shown = null;

  function overThenNext(/** @type {Row} */ row) {
    over = row;
    setTimeout(() => {
      if (over !== row) return;
      over = null;
      const key = list.nextFrom(row.key);
      ptState.permSettled.add(row.key);
      if (key) list.leave(key);
      else list.update();
    }, OVER_MS);
  }

  function sent(/** @type {string} */ key) {
    ptState.permSettled.add(key);
    const next = list.nextFrom(key);
    if (next) list.leave(next, 450);
    else list.update();
  }

  /** @param {Permission} p @param {string} key @param {HTMLElement} main */
  const build = (p, key, main) => permissionCard(p, {
    onFlight: (on) => { if (on) ptState.sends.add(key); else ptState.sends.delete(key); },
    onSent: () => sent(key),
    onOver: () => {
      const row = list.open();
      if (row && row.key === key) { overThenNext(row); list.show(); }
    },
    onResize: () => { const card = $('.pt-fr-perm', main); if (card) delete card.dataset.holds; list.resized(); },
  });

  return {
    reset() { over = null; shown = null; },
    kept: (/** @type {string | null} */ selected) => (over && over.key === selected ? over : null),
    /**
     * @param {Row | undefined} row
     * @param {() => Row[]} read
     */
    watch(row, read) {
      if (row && row.kind === 'permission' && over?.key !== row.key && !ptState.permSettled.has(row.key)
        && !read().some((r) => r.key === row.key)) overThenNext(row);
    },
    /**
     * @param {HTMLElement} main
     * @param {HTMLElement} zone
     * @param {Row | undefined} row
     * @returns {boolean}
     */
    show(main, zone, row) {
      const wanted = row && row.kind === 'permission' ? row.key : null;
      const all = /** @type {Permission[]} */ (/** @type {any} */ (ptState.data)?.permissions || []);
      if (wanted) shown = all.find((p) => permissionKey(p) === wanted) || shown;
      const p = wanted && shown && permissionKey(shown) === wanted ? shown : null;
      let card = $('.pt-fr-perm', main);
      if (card && (!p || card.dataset.key !== wanted || card.dataset.sig !== permissionSig(p))) { card.remove(); card = null; }
      if (!p || !wanted) return false;
      if (!card) {
        card = build(p, wanted, main);
        zone.before(card);
      }
      timeLeft(card, p);
      if (over?.key === wanted) markOver(card);
      return true;
    },
  };
}
