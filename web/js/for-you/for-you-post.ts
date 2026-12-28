
import { api, clear, errorBox, h } from '../core/core.ts';
import { MESSAGE_MAX, messageLimitErrorText, messageTooLong } from '../composer/message-length-pure.js';
import { rememberRefs } from '../messages/messages.ts';
import { markRead } from '../threads/thread-cards.ts';

export async function ptPost(threadId: number, content: string, status?: HTMLElement | null, docWatching?: number | null, forWhom?: string | null, aAnswers?: number | null, onError?: ((err: unknown) => void) | null, replyFile?: number | null): Promise<import('../../../tests/front/types/api.generated.js').MessagingUiPostedMessage | boolean> {
  // Pre-check client length before POST so oversized text is rejected with reason rather than truncated.
  const tooLong = messageTooLong(content, MESSAGE_MAX, 'pt.msg_too_long');
  if (tooLong.tooLong) {
    if (status) {
      clear(status).appendChild(h('div', {
        class: 'error-line',
        role: 'alert',
        text: tooLong.text,
      }));
    }
    return false;
  }
  try {
    const body: Record<string, unknown> = { thread_id: threadId, content };
    if (docWatching != null) body.viewing_doc = docWatching;
    if (forWhom) body.for = forWhom;
    if (aAnswers) body.reply_to = aAnswers;
    if (aAnswers && replyFile) body.reply_to_file = replyFile;
    const r = await api('POST', '/api/v3/ui/message', body);
    if (r) rememberRefs(r.refs, [content]);
    // Mark read now so the refresh signal 80 ms later does not treat our own message as unread.
    const msg = r && r.message;
    const mid = msg && msg.id;
    if (mid) markRead(threadId, mid);
    return msg || true;
  } catch (e) {
    const err = (e as { status?: number });
    // Server may still enforce a stricter bound or return 403 for non-participants.
    const refusal = messageLimitErrorText(e, content, 'pt.msg_too_long');
    if (refusal) {
      if (status) {
        clear(status).appendChild(h('div', {
          class: 'error-line',
          role: 'alert',
          text: refusal,
        }));
      }
    } else if (err.status !== 401 && status) {
      clear(status).appendChild(errorBox(e));
    }
    if (typeof onError === 'function') onError(e);
    return false;
  }
}
