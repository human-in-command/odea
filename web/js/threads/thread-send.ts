
import { $, clear, h, HUMAN_TYPE } from '../core/core.ts';
import { messageLimitErrorText, messageTooLong } from '../composer/message-length-pure.ts';
import { createLocalMessage, shortcutFor } from '../composer/shortcuts-pure.ts';
import { ptPost } from '../for-you/for-you-post.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { shouldRebuildMessage } from '../messages/message-diff-pure.ts';
import { messageEl, msgsById, renderMermaid } from '../messages/messages.ts';
import { getHumanHandle, keepThread, threadDraft } from './thread-prefs.ts';
import { createOutbox } from './thread-outbox-pure.ts';
import { createSendGestures, givenBack, type Outgoing } from './thread-send-gestures-pure.ts';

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
  warning: import('../composer/composer.ts').LengthWarning;
  adjust: () => void;
  target: HTMLSelectElement;
  getTrackingThread: () => SendThread|null;
  goAtBottom: (stream: SendThread['stream'], soft?: boolean) => void;
  toggleTray: (open: boolean) => void;
};
let seqLocal = 0;
const outbox = createOutbox(() => localStorage);

function localHumanAuthor(t: ThreadDetail) {
  const p = (t.participants || []).find((x) => x && x.agent_type === HUMAN_TYPE && !x.external);
  if (p) return p;
  const hdl = getHumanHandle() || 'moi@odea';
  return { agent_type: HUMAN_TYPE, handle: hdl, name: hdl.split('@')[0] };
}

function shownComposer(ctx: SendContext): {input: HTMLTextAreaElement, status: HTMLElement} | null {
  if (ctx.ta.isConnected) return { input: ctx.ta, status: ctx.status };
  const zone = $(`.composer[data-fil="${ctx.t.id}"]`);
  return zone ? { input: $('.cmp-text', zone), status: $('.cmp-stat', zone) } : null;
}

const fieldText = (ctx: SendContext) => shownComposer(ctx)?.input.value ?? threadDraft(ctx.t.id);

function writeField(ctx: SendContext, text: string) {
  keepThread(ctx.t.id, text);
  const input = shownComposer(ctx)?.input;
  if (!input) return;
  input.value = text;
  if (input !== ctx.ta) input.dispatchEvent(new Event('input'));
}

export function reclaimUnsent(tid: number, zone: HTMLElement) {
  const texts = outbox.reclaim(tid);
  if (!texts.length) return;
  const input = ($('.cmp-text', zone) as HTMLTextAreaElement);
  input.value = texts.reduceRight((field, text) => givenBack(text, field), input.value);
  keepThread(tid, input.value);
  input.dispatchEvent(new Event('input'));
  showRefusal($('.cmp-stat', zone), tp('fil.send_unconfirmed'));
}

function showRefusal(status: HTMLElement, text: string) {
  clear(status).appendChild(h('div', { class: 'error-line', role: 'alert', text }));
}

const hasPendingMermaid = (el: Element | null | undefined) => Boolean(el && (el.matches('.mermaid-block[data-mcode]') || el.querySelector('.mermaid-block[data-mcode]')));

function confirmSent(ctx: SendContext, f: SendThread, el: HTMLElement, res: unknown) {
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

function markFailed(ctx: SendContext, f: SendThread, el: HTMLElement, content: string, gesture: ReturnType<typeof createSendGestures>) {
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
  btnRetry.addEventListener('click', () => { gesture({ type: 'retry_pressed' }); });
  resumeBtn.addEventListener('click', () => { gesture({ type: 'resume_pressed', content, field: fieldText(ctx) }); });
  el.appendChild(errBar);
  if (f.stream.__stuck) ctx.goAtBottom(f.stream);
}

function showLocal(ctx: SendContext, f: SendThread, out: Outgoing): HTMLElement {
  ctx.toggleTray(false);
  clear(ctx.status);
  const mLocal = createLocalMessage({
    localKey: `local-${Date.now()}-${++seqLocal}`,
    threadId: ctx.t.id,
    content: out.content,
    // Cast: sheet participants carry null where local message omits fields.
    author: (
      (localHumanAuthor(ctx.t) as unknown) as NonNullable<Parameters<typeof createLocalMessage>[0]>['author']),
    replyTo: out.replyTo,
  });
  const empty = $(':scope > .empty', f.box);
  if (empty) empty.remove();
  const el = messageEl(((mLocal as unknown) as Message), msgsById);
  f.box.appendChild(el);
  if (hasPendingMermaid(el)) renderMermaid();
  return el;
}

function showRetrying(el: HTMLElement) {
  const errBar = $('.msg-local-err', el);
  if (errBar) errBar.remove();
  el.classList.remove('msg-local-echec');
  el.appendChild(h('div', { class: 'msg-dlv msg-dlv-local', text: tp('fil.retrying') }));
}

export async function postFromComposer(ctx: SendContext, content: string, { btn, keepDraft, replyTo = null, keepPosition = false, typed = fieldText(ctx) }: {btn: HTMLButtonElement|null, keepDraft: boolean, replyTo?: number|null, keepPosition?: boolean, typed?: string}): Promise<boolean> {
  const { t, status, warning, target } = ctx;
  const tooLong = messageTooLong(content);
  const trackedThread = ctx.getTrackingThread();
  const f = trackedThread && trackedThread.id === t.id && trackedThread.box && trackedThread.box.isConnected ? trackedThread : null;
  let el: HTMLElement | null = null;
  let refusedLength = false;
  const holdId = `${Date.now()}-${++seqLocal}`;

  const gesture = createSendGestures({
    post: (out, onRefusal) => ptPost(t.id, out.content, null, null, out.forTarget, out.replyTo, (e) => {
      const refusal = messageLimitErrorText(
        (e as Parameters<typeof messageLimitErrorText>[0]), out.content, 'saisie.too_long');
      if (refusal) { refusedLength = true; onRefusal(out.content, refusal); }
    }),
    postDirect: async (out) => {
      if (btn) btn.disabled = true;
      const ok = await ptPost(t.id, out.content, status, null, out.forTarget, out.replyTo);
      if (btn) btn.disabled = false;
      return ok;
    },
    shown: () => !!el && el.isConnected,
    field: () => fieldText(ctx),
    show: (effect) => {
      if (effect.type === 'hold') outbox.hold(t.id, holdId, effect.content);
      if (effect.type === 'stranded') outbox.stranded(holdId);
      if (effect.type === 'release') outbox.release(t.id, holdId);
      if (effect.type === 'say_not_sent') {
        const shown = shownComposer(ctx);
        if (shown) showRefusal(shown.status, tp('fil.send_failed'));
      }
      if (effect.type === 'refused') {
        showRefusal(shownComposer(ctx)?.status ?? status, effect.text);
        if (tooLong.tooLong) warning.textContent = '';
      }
      if (effect.type === 'show_local') el = showLocal(ctx, f!, effect.out);
      if (effect.type === 'write_field') {
        writeField(ctx, effect.text);
        if (refusedLength) { warning.textContent = ''; refusedLength = false; } else warning.refresh();
        ctx.adjust();
      }
      if (effect.type === 'follow') {
        // Keep scroll position on passage reply while reading higher up (#711).
        if (effect.keepPosition && !f!.stream.__stuck) f!.stream.__questionRepliedAt = Date.now();
        else ctx.goAtBottom(f!.stream, true);
      }
      if (effect.type === 'confirm') confirmSent(ctx, f!, el!, effect.response);
      if (effect.type === 'mark_failed') markFailed(ctx, f!, el!, content, gesture);
      if (effect.type === 'drop_local' && el!.isConnected) el!.remove();
      if (effect.type === 'show_retrying') showRetrying(el!);
      if (effect.type === 'focus_field') ctx.ta.focus();
    },
  });

  return gesture({ type: 'send_pressed', content, forTarget: shortcutFor(target.value), replyTo,
    tooLong: tooLong.tooLong ? tooLong.text : null, tracked: !!f, typed, field: fieldText(ctx), keepDraft, keepPosition });
}
