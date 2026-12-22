/*
 * Odea v2 — thread-live.js:
 * Live tracking for an open thread: the 5 s heartbeat (`followThread`), what it applies to the
 * message stream, and the grouped file-line reread (`rereadLinesFiles`). Questions and their
 * bubbles live in thread-questions.js, the sheet refresh in thread-refresh.js.
 *
 * Native ES module, no build tool.
 */

import { $, $$, api, HUMAN_TYPE } from '../core/core.js';
import { createGuard, POLL_DELAY_MS } from '../core/core-pure.js';
import { readActivity } from '../activity/activity.js';
import { linesToReread } from '../decks/decks-pure.js';
import { readWorksRail, setDocuments } from '../documents/documents-rail-store.js';
import { addMessage, deliveryEl, hiddenParam, messageEl, msgsById,
  rememberMessagePageRefs, renderMermaid } from '../messages/messages.js';
import { readListening } from '../participants/participants.js';
import { stickAfterNewMessages } from './question-bubble-pure.js';
import { followReactions } from '../messages/reactions.js';
import { readHumanSecretsThread, setHumanSecretsThread, stateSecretEl } from '../messages/secret.js';
import { classifyPollMessages } from '../composer/shortcuts-pure.js';
import { current, threadId } from '../shell/state.js';
import { readPermissionsThread, setPermissionsThread } from './thread-permission.js';
import { markSeen } from './thread-prefs.js';
import { createThreadQuestions } from './thread-questions.js';
import { refreshThread } from './thread-refresh.js';

/** @typedef {import('./thread-prefs.js').ThreadDetail} ThreadDetail */
/** @typedef {import('./thread-prefs.js').TrackedThread} TrackedThread */
/** @typedef {import('../../../tests/front/types/api.generated.js').Routes} Routes */
/** @typedef {Routes['GET /api/v3/threads/{thread_id}/messages']} MessagePage */
/** @typedef {Routes['GET /api/v3/threads/{thread_id}/documents']} DocumentList */
/** @typedef {Routes['GET /api/v3/threads/{thread_id}/attachments']} AttachmentList */
/** @typedef {Parameters<typeof messageEl>[0]} Message */

const threadGuard = createGuard();
const POLL_DELAY = { delayMs: POLL_DELAY_MS };

/**
 * @param {number} id
 * @param {string} path what to read under the thread
 * @returns {Promise<any>} the answer, typed by the caller; null when the read failed
 */
const readThread = (id, path) => api('GET', `/api/v3/threads/${id}${path}`, undefined, POLL_DELAY).catch(() => null);

/**
 * The new messages of a page enter the stream; those already shown are rewritten.
 * @param {TrackedThread} f
 * @param {MessagePage} page
 * @param {(stream: TrackedThread['stream']) => void} goAtBottom
 * @param {(fresh: TrackedThread['fresh'], count: number) => void} signalFresh
 * @returns {number} how many messages were added
 */
function applyMessages(f, page, goAtBottom, signalFresh) {
  if (!page.items || !page.items.length) return 0;
  const empty = $(':scope > .empty', f.box);
  const alreadyShownIds = new Set(
    $$('.msg[data-mid]', f.box).map((el) => Number(el.dataset.mid)).filter(Number.isFinite)
  );
  const { aAjouter: toAdd, aMettreAJour: toUpdate, apres: afterNew } = classifyPollMessages({
    pageItems: page.items,
    apres: f.after,
    idsDejaAffiches: alreadyShownIds,
  });
  f.after = afterNew;
  for (const m of /** @type {Message[]} */ (toUpdate)) {
    msgsById.set(m.id, m);
    const already = f.box.querySelector(`.msg[data-mid="${m.id}"]`);
    if (already) already.replaceWith(messageEl(m, msgsById));
  }
  /** @type {Message[]} */
  const added = [];
  for (const m of /** @type {Message[]} */ (toAdd)) {
    msgsById.set(m.id, m);
    const el = addMessage(f.box, m);
    if (el) el.classList.add('neuf');
    added.push(m);
  }
  const fresh = added.length;
  if ((fresh || toUpdate.length) && empty) empty.remove();
  if (fresh) {
    const threadResponseInFlight = Boolean(
      f.stream.__questionRepliedAt && (Date.now() - f.stream.__questionRepliedAt) < 10000
    );
    if (threadResponseInFlight) f.stream.__questionRepliedAt = 0;
    f.stream.__stuck = stickAfterNewMessages({
      wasStuck: Boolean(f.stream.__stuck),
      messages: added,
      humanType: HUMAN_TYPE,
      threadReplyInFlight: threadResponseInFlight,
    });
  }
  if (fresh && f.stream.__stuck) goAtBottom(f.stream);
  else if (fresh) signalFresh(f.fresh, fresh);
  markSeen(f.id, f.after);
  renderMermaid();
  return fresh;
}

/**
 * What a page says of messages already in the stream: delivery, reactions, secrets.
 * @param {TrackedThread} f
 * @param {MessagePage} page
 * @param {number} fresh
 */
function applyMessageStates(f, page, fresh) {
  if (page.delivery) {
    for (const [id, d] of Object.entries(page.delivery)) {
      const m = msgsById.get(Number(id));
      if (m) m.delivery = d;
      const curEl = f.box.querySelector(`.msg[data-mid="${id}"] .msg-dlv`);
      const neu = deliveryEl(d);
      if (curEl && neu) curEl.replaceWith(neu);
    }
  }
  if (fresh || (page.delivery && Object.keys(page.delivery).length)) readActivity();
  if (page.reactions) followReactions(f.box, page.reactions, msgsById);
  if (page.secrets) {
    for (const [id, s] of Object.entries(page.secrets)) {
      const m = msgsById.get(Number(id));
      if (m) m.secret = s;
      const curEl = f.box.querySelector(`.msg[data-mid="${id}"] .secret-state`);
      const neu = stateSecretEl(s);
      if (curEl && neu && curEl.textContent !== neu.textContent) curEl.replaceWith(neu);
    }
  }
}

/**
 * Builds the live question-bubble and 5 s heartbeat controllers bound to `thread.js`.
 * @param {object} screen
 * @param {() => TrackedThread|null} screen.getTrackingThread
 * @param {(id: number, keep?: boolean) => unknown} screen.loadThread
 * @param {() => void} screen.syncOpenThreadTags
 * @param {(stream: TrackedThread['stream']) => void} screen.goAtBottom
 * @param {(fresh: TrackedThread['fresh'], count: number) => void} screen.signalFresh
 * @param {(el: HTMLElement) => void} screen.skipA
 */
export function createThreadLive({ getTrackingThread, loadThread, syncOpenThreadTags, goAtBottom, signalFresh, skipA }) {
  let listeningTics = 0;
  const { followQuestions } = createThreadQuestions({ getTrackingThread, skipA });

  /** @param {TrackedThread} f */
  async function rereadLinesFiles(f) {
    const ids = linesToReread([...msgsById.values()].filter((m) => m.thread_id === f.id), Date.now());
    for (const id of ids) {
      /** @type {MessagePage|null} */
      const p = await readThread(f.id, `/messages?after=${id - 1}&limit=1`);
      rememberMessagePageRefs(p);
      const m = p && p.items && p.items[0];
      if (getTrackingThread() !== f || !m || m.id !== id) continue;
      const before = msgsById.get(id);
      if (before && before.content === m.content) continue;
      msgsById.set(id, m);
      const curEl = f.box.querySelector(`[data-mid="${id}"]`);
      if (curEl) curEl.replaceWith(messageEl(m, msgsById));
    }
  }

  /**
   * One tick of the heartbeat: everything is read at once, then applied.
   * @param {TrackedThread} f
   * @param {boolean} afterOneAction
   */
  async function tick(f, afterOneAction) {
    /**
     * @type {[MessagePage|null, DocumentList|null, AttachmentList|null, ThreadDetail|null,
     *   Awaited<ReturnType<typeof readWorksRail>>, Awaited<ReturnType<typeof readPermissionsThread>>,
     *   Awaited<ReturnType<typeof readHumanSecretsThread>>]}
     */
    const [page, docList, attachments, t, decks, perms, secrets] = await Promise.all([
      readThread(f.id, `/messages?after=${f.after}&limit=50${hiddenParam(f.id)}`),
      readThread(f.id, '/documents?limit=200&order=recent'),
      readThread(f.id, '/attachments?limit=200&order=recent'),
      readThread(f.id, ''),
      readWorksRail(f.id, POLL_DELAY),
      readPermissionsThread(f.id, POLL_DELAY),
      readHumanSecretsThread(f.id, POLL_DELAY),
    ]);
    if (getTrackingThread() !== f) return;
    setPermissionsThread(f.perms, perms);
    setHumanSecretsThread(f.secrets, f.id, secrets);
    if (page) {
      rememberMessagePageRefs(page);
      const fresh = applyMessages(f, page, goAtBottom, signalFresh);
      applyMessageStates(f, page, fresh);
    }
    // Casts: the rail store types its own reading of the two lists.
    if (docList) {
      setDocuments(f.rail, f.id, /** @type {Parameters<typeof setDocuments>[2]} */ (/** @type {unknown} */ (docList)),
        /** @type {Parameters<typeof setDocuments>[3]} */ (/** @type {unknown} */ (attachments)), decks);
    }
    if (t) refreshThread(f, t, afterOneAction, { loadThread, syncOpenThreadTags });
    if (++listeningTics % 3 === 0) readListening();
    if (listeningTics % 2 === 0) rereadLinesFiles(f);
  }

  /** @param {boolean} [afterOneAction] */
  function followThread(afterOneAction = false) {
    const f = getTrackingThread();
    if (!f || current !== 'threads' || threadId !== f.id || document.hidden) return null;
    return threadGuard.passer(() => tick(f, afterOneAction));
  }

  return { followQuestions, followThread };
}
