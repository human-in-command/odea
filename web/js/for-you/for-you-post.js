/*
 * Odea v2 — for-you-post.js:
 * Shared message posting helper (`ptPost`) below `for-you.js`, `for-you-questions.js`,
 * `documents-remarks.js`, and `threads/thread-composer.js`.
 *
 * Native ES module, no build tool; leaf module with no import of `for-you.js`.
 */

import { api, clear, errorBox, h } from '../core/core.js';
import { MESSAGE_MAX, messageLimitErrorText, messageTooLong } from '../composer/message-length-pure.js';
import { rememberRefs } from '../messages/messages.js';
import { markRead } from '../threads/thread-cards.js';

/**
 * Post a user message in a thread; returns the created message (or true) on success,
 * or false on failure. The error shows in `status`.
 * @param {number} threadId
 * @param {string} content
 * @param {HTMLElement | null} [status]
 * @param {number | null} [docWatching]
 * @param {string | null} [forWhom]
 * @param {number | null} [aAnswers]
 * @param {((err: unknown) => void) | null} [onError]
 * @param {number | null} [replyFile] the file of the replied message the reply answers
 * @returns {Promise<import('../../../tests/front/types/api.generated.js').MessagingUiPostedMessage | boolean>}
 */
export async function ptPost(threadId, content, status, docWatching, forWhom, aAnswers, onError, replyFile) {
  // The server bound is refused here, with the reason, rather than cut without warning; the
  // cap and the code-point count come from message-length-pure.js.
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
    if (aAnswers && replyFile) body.reply_to_file = replyFile; // reply on an image
    const r = await api('POST', '/api/v3/ui/message', body);
    if (r) rememberRefs(r.refs, [content]);
    // The message just written is not news. The refresh signal leaves 80 ms later: the seen
    // marker is already set.
    const msg = r && r.message;
    const mid = msg && msg.id;
    if (mid) markRead(threadId, mid);
    // Returns the canonical `message` object (truthy for all existing callers `if (await
    // ptPost(...))`, and directly usable by the local-first composer of `thread.js` without
    // waiting for a poll tick!).
    return msg || true;
  } catch (e) {
    const err = /** @type {{ status?: number }} */ (e);
    // The server may refuse a length the client cap did not predict: it names its own bound,
    // and the text stays with the caller. 403: not a participant, the error shows as is.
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
