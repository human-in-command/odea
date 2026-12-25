
import { api, clear, errorBox, h } from '../core/core.js';
import { MESSAGE_MAX, messageLimitErrorText, messageTooLong } from '../composer/message-length-pure.js';
import { rememberRefs } from '../messages/messages.js';
import { markRead } from '../threads/thread-cards.js';

/**
 * @param {number} threadId
 * @param {string} content
 * @param {HTMLElement | null} [status]
 * @param {number | null} [docWatching]
 * @param {string | null} [forWhom]
 * @param {number | null} [aAnswers]
 * @param {((err: unknown) => void) | null} [onError]
 * @param {number | null} [replyFile]
 * @returns {Promise<import('../../../tests/front/types/api.generated.js').MessagingUiPostedMessage | boolean>}
 */
export async function ptPost(threadId, content, status, docWatching, forWhom, aAnswers, onError, replyFile) {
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
    /** @type {Record<string, unknown>} */
    const body = { thread_id: threadId, content };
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
    const err = /** @type {{ status?: number }} */ (e);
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
