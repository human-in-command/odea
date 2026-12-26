
import { $, clear, h, HUMAN_TYPE } from '../core/core.js';
import { messageLimitErrorText, messageTooLong } from '../composer/message-length-pure.js';
import { createLocalMessage, shortcutFor } from '../composer/shortcuts-pure.js';
import { ptPost } from '../for-you/for-you-post.js';
import { tp } from '../i18n/i18n-pure.js';
import { shouldRebuildMessage } from '../messages/message-diff-pure.js';
import { messageEl, msgsById, renderMermaid } from '../messages/messages.js';
import { getHumanHandle, keepThread } from './thread-prefs.js';

/** @typedef {import('./thread-prefs.js').ThreadDetail} ThreadDetail */
/** @typedef {Parameters<typeof messageEl>[0]} Message */
/**
 * @typedef {object} SendThread
 * @property {number} id
 * @property {HTMLElement} box
 * @property {HTMLElement & {__stuck?: boolean, __questionRepliedAt?: number}} stream
 */
/**
 * @typedef {object} SendContext
 * @property {ThreadDetail} t
 * @property {HTMLTextAreaElement} ta
 * @property {HTMLElement} status
 * @property {import('../composer/composer.js').LengthWarning} warning
 * @property {() => void} adjust
 * @property {HTMLSelectElement} target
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
 * @property {HTMLElement} el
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
  ctx.warning.textContent = ''; // Status line carries the server bound; typing re-shows warning.
  ctx.adjust();
  if (el.isConnected) el.remove();
  showRefusal(ctx.status, refusal);
}

/** @param {Element | null | undefined} el */
const hasPendingMermaid = (el) => Boolean(el && (el.matches('.mermaid-block[data-mcode]') || el.querySelector('.mermaid-block[data-mcode]')));

/**
 * @param {Outgoing} out
 * @param {unknown} res
 */
function confirmSent(out, res) {
  const { ctx, f, el } = out;
  const sent = /** @type {Message & {id?: unknown}} */ (res);
  if (typeof res === 'object' && typeof sent.id === 'number') {
    msgsById.set(sent.id, sent);
    const alreadyByPoll = /** @type {HTMLElement | null} */ (f.box.querySelector(`.msg[data-mid="${sent.id}"]`));
    if (alreadyByPoll) {
      if (el.isConnected) el.remove();
      if (shouldRebuildMessage(alreadyByPoll.dataset?.renderSig, sent, true)) {
        const freshEl = messageEl(sent, msgsById);
        alreadyByPoll.replaceWith(freshEl);
        if (hasPendingMermaid(freshEl)) renderMermaid();
      }
    } else if (el.isConnected) {
      const freshEl = messageEl(sent, msgsById);
      el.replaceWith(freshEl);
      if (hasPendingMermaid(freshEl)) renderMermaid();
    }
    if (f.stream.__stuck) ctx.goAtBottom(f.stream);
  } else if (el.isConnected) {
    el.remove();
  }
}

/**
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
    (e) => refuseLength(out, e));
  if (res) {
    confirmSent(out, res);
    return true;
  }
  if (out.el.isConnected) markFailed(out);
  return false;
}

/**
 * @param {SendContext} ctx
 * @param {string} content
 * @param {{btn: HTMLButtonElement|null, keepDraft: boolean, replyTo?: number|null, keepPosition?: boolean}} options
 * @returns {Promise<boolean>}
 */
export async function postFromComposer(ctx, content, { btn, keepDraft, replyTo = null, keepPosition = false }) {
  const { t, status, warning, target } = ctx;
  // Pre-check client cap before clearing composer; refuseLength handles stricter server bounds.
  const tooLong = messageTooLong(content);
  if (tooLong.tooLong) {
    showRefusal(status, tooLong.text);
    warning.textContent = ''; // Status line carries the refusal; typing re-shows warning.
    return false;
  }
  const trackedThread = ctx.getTrackingThread();
  const f = trackedThread && trackedThread.id === t.id ? trackedThread : null;
  if (!f || !f.box || !f.box.isConnected) {
    if (btn) btn.disabled = true;
    const ok = await ptPost(t.id, content, status, null, shortcutFor(target.value), replyTo);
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
    // Cast: sheet participants carry null where local message omits fields.
    author: /** @type {NonNullable<Parameters<typeof createLocalMessage>[0]>['author']} */ (
      /** @type {unknown} */ (localHumanAuthor(t))),
    replyTo,
  });
  const empty = $(':scope > .empty', f.box);
  if (empty) empty.remove();
  const el = messageEl(/** @type {Message} */ (/** @type {unknown} */ (mLocal)), msgsById);
  f.box.appendChild(el);
  if (hasPendingMermaid(el)) renderMermaid();
  // Clear draft only after local message is in DOM so a failure never loses both (#2108).
  if (!keepDraft) emptyComposer(ctx);
  // Keep scroll position on passage reply while reading higher up (#711).
  if (keepPosition && !f.stream.__stuck) f.stream.__questionRepliedAt = Date.now();
  else ctx.goAtBottom(f.stream, true);

  return runSend({ ctx, f, content, forTarget, replyTo, el });
}
