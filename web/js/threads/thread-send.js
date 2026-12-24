/*
 * Odea v2 — thread-send.js:
 * Posting from the composer of an open thread: the message is shown at once in the stream,
 * then replaced by the server's one, with retry and "back to the composer" when the send
 * fails.
 *
 * Native ES module, no build tool; imported by thread-composer.js.
 */

import { $, clear, h, HUMAN_TYPE } from '../core/core.js';
import { messageLimitErrorText, messageTooLong } from '../composer/message-length-pure.js';
import { createLocalMessage, shortcutFor } from '../composer/shortcuts-pure.js';
import { ptPost } from '../for-you/for-you-post.js';
import { tp } from '../i18n/i18n-pure.js';
import { messageEl, msgsById, renderMermaid } from '../messages/messages.js';
import { getHumanHandle, keepThread } from './thread-prefs.js';

/** @typedef {import('./thread-prefs.js').ThreadDetail} ThreadDetail */
/** @typedef {Parameters<typeof messageEl>[0]} Message */
/**
 * The open sheet, as far as sending reads it.
 * @typedef {object} SendThread
 * @property {number} id
 * @property {HTMLElement} box the messages
 * @property {HTMLElement & {__stuck?: boolean, __questionRepliedAt?: number}} stream
 */
/**
 * What the composer lends to the send.
 * @typedef {object} SendContext
 * @property {ThreadDetail} t
 * @property {HTMLTextAreaElement} ta
 * @property {HTMLElement} status
 * @property {import('../composer/composer.js').LengthWarning} warning
 * @property {() => void} adjust
 * @property {HTMLSelectElement} target the "To" selector
 * @property {() => SendThread|null} getTrackingThread
 * @property {(stream: SendThread['stream'], soft?: boolean) => void} goAtBottom
 * @property {(open: boolean) => void} toggleTray
 */
/**
 * @typedef {object} Outgoing
 * @property {SendContext} ctx
 * @property {SendThread} f
 * @property {string} content
 * @property {string} forTarget
 * @property {number|null} replyTo
 * @property {number|null} [replyFile]
 * @property {HTMLElement} el the message shown before the server answers
 */

let seqLocal = 0;

/** @param {ThreadDetail} t */
function localHumanAuthor(t) {
  const p = (t.participants || []).find((x) => x && x.agent_type === HUMAN_TYPE && !x.external);
  if (p) return p;
  const hdl = getHumanHandle() || 'moi@odea';
  return { agent_type: HUMAN_TYPE, handle: hdl, name: hdl.split('@')[0] };
}

/** @param {SendContext} ctx */
function emptyComposer(ctx) {
  ctx.ta.value = '';
  keepThread(ctx.t.id, '');
  ctx.warning.refresh();
  ctx.adjust();
}

/**
 * @param {HTMLElement} status
 * @param {string} text
 */
function showRefusal(status, text) {
  clear(status).appendChild(h('div', { class: 'error-line', role: 'alert', text }));
}

/**
 * The server refused a length the client cap did not predict: put the text back in the
 * composer (the local message is dropped; retrying would fail the same way) and name the
 * server's own bound.
 * @param {Outgoing} out
 * @param {unknown} e
 */
function refuseLength(out, e) {
  const { ctx, content, el } = out;
  const refusal = messageLimitErrorText(
    /** @type {Parameters<typeof messageLimitErrorText>[0]} */ (e), content, 'saisie.too_long');
  if (!refusal) return;
  ctx.ta.value = content;
  keepThread(ctx.t.id, content);
  ctx.warning.textContent = ''; // the status line carries the server's bound; typing re-shows it
  ctx.adjust();
  if (el.isConnected) el.remove();
  showRefusal(ctx.status, refusal);
}

/**
 * The server accepted: its message takes the place of the local one.
 * @param {Outgoing} out
 * @param {unknown} res
 */
function confirmSent(out, res) {
  const { ctx, f, el } = out;
  const sent = /** @type {Message & {id?: unknown}} */ (res);
  if (typeof res === 'object' && typeof sent.id === 'number') {
    msgsById.set(sent.id, sent);
    const alreadyByPoll = f.box.querySelector(`.msg[data-mid="${sent.id}"]`);
    if (alreadyByPoll) {
      if (el.isConnected) el.remove();
      alreadyByPoll.replaceWith(messageEl(sent, msgsById));
    } else if (el.isConnected) {
      el.replaceWith(messageEl(sent, msgsById));
    }
    renderMermaid();
    if (f.stream.__stuck) ctx.goAtBottom(f.stream);
  } else if (el.isConnected) {
    el.remove();
  }
}

/**
 * The send failed: the local message stays, with "retry" and "resume in the composer".
 * @param {Outgoing} out
 */
function markFailed(out) {
  const { ctx, f, content, el } = out;
  el.classList.add('msg-local-echec');
  const dlv = $('.msg-dlv-local', el);
  if (dlv) dlv.remove();
  const previous = $('.msg-local-err', el);
  if (previous) previous.remove();
  const btnRetry = h('button', { class: 'btn small', type: 'button', text: tp('fil.retry') });
  const resumeBtn = h('button', { class: 'link', type: 'button', text: tp('fil.resume_in_composer') });
  const errBar = h('div', { class: 'msg-local-err', role: 'alert' },
    h('span', { text: tp('fil.send_failed') }),
    btnRetry,
    resumeBtn);
  btnRetry.addEventListener('click', () => {
    errBar.remove();
    el.classList.remove('msg-local-echec');
    el.appendChild(h('div', { class: 'msg-dlv msg-dlv-local', text: tp('fil.retrying') }));
    runSend(out);
  });
  resumeBtn.addEventListener('click', () => {
    const remainder = ctx.ta.value.trim();
    ctx.ta.value = remainder ? `${content}\n\n${remainder}` : content;
    keepThread(ctx.t.id, ctx.ta.value);
    ctx.warning.refresh();
    ctx.adjust();
    el.remove();
    ctx.ta.focus();
  });
  el.appendChild(errBar);
  if (f.stream.__stuck) ctx.goAtBottom(f.stream);
}

/**
 * @param {Outgoing} out
 * @returns {Promise<boolean>}
 */
async function runSend(out) {
  const res = await ptPost(out.ctx.t.id, out.content, null, null, out.forTarget, out.replyTo,
    (e) => refuseLength(out, e), out.replyFile);
  if (res) {
    confirmSent(out, res);
    return true;
  }
  if (out.el.isConnected) markFailed(out);
  return false;
}

/**
 * Posts `content` in the thread of the composer. `keepDraft`: a shortcut leaves without
 * touching the writing area. `keepPosition`: a passage reply does not jump to the bottom.
 * @param {SendContext} ctx
 * @param {string} content
 * @param {{btn: HTMLButtonElement|null, keepDraft: boolean, replyTo?: number|null, replyFile?: number|null, keepPosition?: boolean}} options
 * @returns {Promise<boolean>}
 */
export async function postFromComposer(ctx, content, { btn, keepDraft, replyTo = null, replyFile = null, keepPosition = false }) {
  const { t, status, warning, target } = ctx;
  // Over the server cap: refuse before clearing the composer or posting a local message,
  // with the text kept and the limit named (message-length-pure.js). The server remains
  // the judge; refuseLength covers a bound the client did not predict.
  const tooLong = messageTooLong(content);
  if (tooLong.tooLong) {
    showRefusal(status, tooLong.text);
    warning.textContent = ''; // the status line carries the exact refusal; typing re-shows it
    return false;
  }
  const trackedThread = ctx.getTrackingThread();
  const f = trackedThread && trackedThread.id === t.id ? trackedThread : null;
  if (!f || !f.box || !f.box.isConnected) {
    if (btn) btn.disabled = true;
    const ok = await ptPost(t.id, content, status, null, shortcutFor(target.value), replyTo, null, replyFile);
    if (btn) btn.disabled = false;
    if (ok && !keepDraft) emptyComposer(ctx);
    return !!ok;
  }

  const forTarget = shortcutFor(target.value);
  ctx.toggleTray(false);
  clear(status);

  const mLocal = createLocalMessage({
    localKey: `local-${Date.now()}-${++seqLocal}`,
    threadId: t.id,
    content,
    // Cast: a participant of the sheet carries null where the local message leaves a field out.
    author: /** @type {NonNullable<Parameters<typeof createLocalMessage>[0]>['author']} */ (
      /** @type {unknown} */ (localHumanAuthor(t))),
    replyTo,
  });
  const empty = $(':scope > .empty', f.box);
  if (empty) empty.remove();
  const el = messageEl(/** @type {Message} */ (/** @type {unknown} */ (mLocal)), msgsById);
  f.box.appendChild(el);
  renderMermaid();
  // The draft leaves the writing area only once the local message is on screen: a failure
  // while clearing the composer must never lose both the text and the message (#2108).
  if (!keepDraft) emptyComposer(ctx);
  // A passage reply while reading higher up keeps the reading position
  // (#711): no jump to the bottom, and the height stays frozen for the
  // poll delivering the confirmed message (same window as an inline
  // thread answer, thread-live.js) — the fresh pill at the bottom leads
  // back down to the new replies.
  if (keepPosition && !f.stream.__stuck) f.stream.__questionRepliedAt = Date.now();
  else ctx.goAtBottom(f.stream, true);

  return runSend({ ctx, f, content, forTarget, replyTo, replyFile, el });
}
