
import { $, clear, h, HUMAN_TYPE } from '../core/core.ts';
import { messageLimitErrorText, messageTooLong } from '../composer/message-length-pure.js';
import { createLocalMessage, shortcutFor } from '../composer/shortcuts-pure.js';
import { ptPost } from '../for-you/for-you-post.ts';
import { tp } from '../i18n/i18n-pure.js';
import { shouldRebuildMessage } from '../messages/message-diff-pure.ts';
import { messageEl, msgsById, renderMermaid } from '../messages/messages.ts';
import { getHumanHandle, keepThread } from './thread-prefs.ts';

export type ThreadDetail = import('./thread-prefs.ts').ThreadDetail;
export type Message = Parameters<typeof messageEl>[0];
export type SendThread = {
  id: number;
  box: HTMLElement;
  stream: HTMLElement & {__stuck?: boolean, __questionRepliedAt?: number};
};
export type SendContext = {
  t: ThreadDetail;
  ta: HTMLTextAreaElement;
  status: HTMLElement;
  warning: import('../composer/composer.js').LengthWarning;
  adjust: () => void;
  target: HTMLSelectElement;
  getTrackingThread: () => SendThread|null;
  goAtBottom: (stream: SendThread['stream'], soft?: boolean) => void;
  toggleTray: (open: boolean) => void;
};
export type Outgoing = {
  ctx: SendContext;
  f: SendThread;
  content: string;
  forTarget: string;
  replyTo: number|null;
  el: HTMLElement;
};

let seqLocal = 0;

function localHumanAuthor(t: ThreadDetail) {
  const p = (t.participants || []).find((x) => x && x.agent_type === HUMAN_TYPE && !x.external);
  if (p) return p;
  const hdl = getHumanHandle() || 'moi@odea';
  return { agent_type: HUMAN_TYPE, handle: hdl, name: hdl.split('@')[0] };
}

function emptyComposer(ctx: SendContext) {
  ctx.ta.value = '';
  keepThread(ctx.t.id, '');
  ctx.warning.refresh();
  ctx.adjust();
}

function showRefusal(status: HTMLElement, text: string) {
  clear(status).appendChild(h('div', { class: 'error-line', role: 'alert', text }));
}

function refuseLength(out: Outgoing, e: unknown) {
  const { ctx, content, el } = out;
  const refusal = messageLimitErrorText(
    (e as Parameters<typeof messageLimitErrorText>[0]), content, 'saisie.too_long');
  if (!refusal) return;
  ctx.ta.value = content;
  keepThread(ctx.t.id, content);
  ctx.warning.textContent = ''; // Status line carries the server bound; typing re-shows warning.
  ctx.adjust();
  if (el.isConnected) el.remove();
  showRefusal(ctx.status, refusal);
}

const hasPendingMermaid = (el: Element | null | undefined) => Boolean(el && (el.matches('.mermaid-block[data-mcode]') || el.querySelector('.mermaid-block[data-mcode]')));

function confirmSent(out: Outgoing, res: unknown) {
  const { ctx, f, el } = out;
  const sent = (res as Message & {id?: unknown});
  if (typeof res === 'object' && typeof sent.id === 'number') {
    msgsById.set(sent.id, sent);
    const alreadyByPoll = (f.box.querySelector(`.msg[data-mid="${sent.id}"]`) as HTMLElement | null);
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

function markFailed(out: Outgoing) {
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

async function runSend(out: Outgoing): Promise<boolean> {
  const res = await ptPost(out.ctx.t.id, out.content, null, null, out.forTarget, out.replyTo,
    (e) => refuseLength(out, e));
  if (res) {
    confirmSent(out, res);
    return true;
  }
  if (out.el.isConnected) markFailed(out);
  return false;
}

export async function postFromComposer(ctx: SendContext, content: string, { btn, keepDraft, replyTo = null, keepPosition = false }: {btn: HTMLButtonElement|null, keepDraft: boolean, replyTo?: number|null, keepPosition?: boolean}): Promise<boolean> {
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
    author: (
      (localHumanAuthor(t) as unknown) as NonNullable<Parameters<typeof createLocalMessage>[0]>['author']),
    replyTo,
  });
  const empty = $(':scope > .empty', f.box);
  if (empty) empty.remove();
  const el = messageEl(((mLocal as unknown) as Message), msgsById);
  f.box.appendChild(el);
  if (hasPendingMermaid(el)) renderMermaid();
  // Clear draft only after local message is in DOM so a failure never loses both (#2108).
  if (!keepDraft) emptyComposer(ctx);
  // Keep scroll position on passage reply while reading higher up (#711).
  if (keepPosition && !f.stream.__stuck) f.stream.__questionRepliedAt = Date.now();
  else ctx.goAtBottom(f.stream, true);

  return runSend({ ctx, f, content, forTarget, replyTo, el });
}
