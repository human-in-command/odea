// @ts-check

import { $, doSessionName, h } from '../core/core.js';
import { tp } from '../i18n/i18n-pure.js';
import { requestActions } from '../threads/thread-permission.js';
import { isRequest, minutesLeft, threadInstruction } from '../threads/permission-pure.js';
import { answerable } from './for-you-system-pure.js';

/** @typedef {import('./for-you-system-pure.js').Permission & Parameters<typeof doSessionName>[0]} Permission */
/** @typedef {import('./for-you-system-card.js').SystemHooks} PermissionHooks */
/** @typedef {import('./for-you-system-card.js').CardParts} CardParts */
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
 * @returns {CardParts}
 */
export function permissionParts(p, hooks) {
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
  const canAnswer = answerable(p);
  // A request whose options offer neither choice is answered in the terminal, never by a lone "Send".
  const instruction = p.instruction || threadInstruction(canAnswer ? p : Object.assign({}, p, { options: [] }));
  return {
    end: g.end,
    body: [p.command ? h('pre', { class: 'pt-permission-cmd', text: p.command }) : null, g.details],
    answers: canAnswer ? h('div', { class: 'pt-copts' }, allow.button, g.notice, deny.button) : null,
    side: h('div', { class: 'pt-free' }, canAnswer ? [g.reason, h('div', { class: 'pt-reply' }, send)] : null,
      h('p', { class: 'pt-perm-left' }),
      instruction ? h('p', { class: 'pt-perm-meta', text: instruction }) : null, g.stat),
    reason: g.reason,
    chosen: () => (chosen === 'allow' ? allow.button : chosen === 'deny' ? deny.button : null),
  };
}

/**
 * @param {HTMLElement} card
 * @param {Permission} p
 */
export function timeLeft(card, p) {
  const line = $('.pt-perm-left', card);
  if (!line) return;
  const min = isRequest(p) ? minutesLeft(p, Date.now()) : null;
  const text = min === null ? '' : tp('perm.takes_over', { min });
  if (line.textContent !== text) line.textContent = text;
}
