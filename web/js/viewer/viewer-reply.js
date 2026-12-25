// @ts-check

import { clear, h } from '../core/core.js';
import { tp } from '../i18n/i18n-pure.js';
import { button, ICONS } from './viewer-icons.js';
import { answerPossible } from './viewer-pure.js';

/**
 * @typedef {import('./viewer-pure.js').ViewerImage} ViewerImage
 */

const DRAFT = 'odea.visio.reply.';

/** What could not be kept in the browser. @type {Map<string, string>} */
const memory = new Map();

// Both outlive the viewer: a send goes on, and may be refused, after its image was left or
// the viewer closed.
/** The sends on their way, by draft key. @type {Map<string, Promise<boolean>>} */
const onTheWay = new Map();
/** The refusals not yet answered by a new text, by draft key. @type {Map<string, HTMLElement>} */
const refusals = new Map();

/** @param {string} key */
function readDraft(key) {
  try { return localStorage.getItem(DRAFT + key) || ''; } catch (e) { return memory.get(key) || ''; }
}

/**
 * @param {string} key
 * @param {string} text
 */
function keepDraft(key, text) {
  memory.set(key, text);
  try {
    if (text) localStorage.setItem(DRAFT + key, text);
    else localStorage.removeItem(DRAFT + key);
  } catch (e) { /* in memory */ }
}

/**
 * @typedef {(tid: number | string, image: ViewerImage, text: string, status: HTMLElement) => Promise<boolean>} SendReply
 */

/**
 * @typedef {object} ReplyOptions
 * @property {SendReply} send
 * @property {number | string} tid
 * @property {() => ViewerImage | undefined} getItem
 * @property {() => HTMLElement} getRoot
 * @property {() => void} measure
 */

/**
 * @typedef {object} ReplyState
 * @property {ReplyOptions} opts
 * @property {boolean} asked
 * @property {HTMLElement} open
 * @property {HTMLTextAreaElement} input
 * @property {HTMLButtonElement} send
 * @property {HTMLElement} status
 * @property {HTMLElement} el
 */

/**
 * @param {ReplyState} S
 */
function target(S) {
  const p = S.opts.getItem();
  return p && answerPossible(p) ? { p, key: `${S.opts.tid}.${p.id}` } : null;
}

/**
 * @param {ReplyState} S
 */
function update(S) {
  const t = target(S);
  const draft = t ? readDraft(t.key) : '';
  const refusal = t ? refusals.get(t.key) : undefined;
  const sending = t ? onTheWay.get(t.key) : undefined;
  const shown = !!t && (S.asked || !!draft || !!refusal);
  S.open.hidden = !t || shown;
  S.el.hidden = !shown;
  S.input.value = draft;
  S.send.disabled = !!sending || !draft.trim();
  clear(S.status);
  if (sending) S.status.append(h('p', { class: 'video-reply-sent', text: tp('visio.reply_sending') }));
  else if (refusal) S.status.append(refusal);
  S.opts.getRoot().classList.toggle('replying', shown);
  if (t && sending) follow(S, t.key, sending);
}

/**
 * @param {ReplyState} S
 * @param {string} key
 * @param {Promise<boolean>} sending
 */
async function follow(S, key, sending) {
  const ok = await sending;
  if (target(S)?.key !== key) return;
  update(S);
  if (ok) S.status.append(h('p', { class: 'video-reply-sent', text: tp('visio.reply_sent') }));
}

/** @param {ReplyState} S */
function sendReply(S) {
  const t = target(S);
  const text = S.input.value.trim();
  if (!t || !text || onTheWay.has(t.key)) return;
  const written = S.input.value;
  const refusal = h('div');
  S.asked = true;
  refusals.delete(t.key);
  onTheWay.set(t.key, S.opts.send(S.opts.tid, t.p, text, refusal).then((ok) => {
    onTheWay.delete(t.key);
    // A text typed during the send stays.
    if (!ok) refusals.set(t.key, refusal);
    else if (readDraft(t.key) === written) keepDraft(t.key, '');
    return ok;
  }));
  update(S);
}

/**
 * @param {ReplyOptions} opts
 * @returns {{open: HTMLElement, el: HTMLElement, update: () => void, focus: () => void}}
 */
export function createReply(opts) {
  const open = h('button', { class: 'btn primary video-answer', type: 'button' });
  open.append(ICONS.repondre(), h('span', { text: tp('visio.reply_image') }));
  const input = /** @type {HTMLTextAreaElement} */ (h('textarea', { class: 'video-reply-i', rows: '3',
    placeholder: tp('visio.reply_ph'), 'aria-label': tp('visio.reply_image') }));
  const send = /** @type {HTMLButtonElement} */ (h('button', { class: 'btn primary video-reply-send', type: 'button' }));
  send.append(ICONS.envoi(), h('span', { text: tp('visio.reply_send') }));
  const status = h('div', { class: 'video-reply-status', role: 'status' });
  const head = h('div', { class: 'video-vo-head' }, h('span', { class: 'video-vo-title', text: tp('visio.reply_image') }));
  const el = h('div', { class: 'video-reply', hidden: true }, head,
    h('div', { class: 'video-reply-body' }, input, send, status));
  /** @type {ReplyState} */
  const S = { opts, asked: false, open, input, send, status, el };
  const focus = () => { if (!el.hidden) input.focus(); };
  head.append(button('video-reply-x', 'fermer', tp('visio.reply_close'), () => {
    S.asked = false;
    // The text stays kept: the field is only folded until the image is shown again.
    el.hidden = true;
    open.hidden = false;
    opts.getRoot().classList.remove('replying');
    opts.measure();
    open.focus();
  }));
  open.addEventListener('click', (/** @type {Event} */ ev) => {
    ev.stopPropagation();
    S.asked = true;
    update(S);
    opts.measure();
    focus();
  });
  input.addEventListener('input', () => {
    const t = target(S);
    if (t) {
      keepDraft(t.key, input.value);
      refusals.delete(t.key);
    }
    const sending = !!t && onTheWay.has(t.key);
    send.disabled = sending || !input.value.trim();
    if (!sending) clear(status);
  });
  input.addEventListener('keydown', (/** @type {KeyboardEvent} */ ev) => {
    if (ev.key === 'Enter' && (ev.ctrlKey || ev.metaKey)) { ev.preventDefault(); sendReply(S); }
  });
  send.addEventListener('click', () => sendReply(S));
  return { open, el, update: () => update(S), focus };
}
