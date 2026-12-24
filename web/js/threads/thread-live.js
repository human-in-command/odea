/*
 * Odea v2 — thread-live.js:
 * Live tracking for an open thread: the 5 s heartbeat and the reread of what a change made
 * stale (`followThread`), what they apply to the message stream, and the grouped file-line
 * reread (`rereadLinesFiles`). Questions and their
 * bubbles live in thread-questions.js, the sheet refresh in thread-refresh.js.
 *
 * Native ES module, no build tool.
 */

import { $, $$, api, HUMAN_TYPE } from '../core/core.js';
import { createRouteReader, messageRoutes, threadRoutes } from '../core/change-pure.js';
import { POLL_DELAY_MS } from '../core/core-pure.js';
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

const POLL_DELAY = { delayMs: POLL_DELAY_MS };

/**
 * @param {number} id
 * @param {string} path what to read under the thread
 * @returns {Promise<any>} the answer, typed by the caller; null when the read failed
 */
const readThread = (id, path) => api('GET', `/api/v3/threads/${id}${path}`, undefined, POLL_DELAY).catch(() => null);

/**
 * The answers of the routes asked for, in the order of `THREAD_ROUTES`; null for a route
 * left unread or whose read failed.
 * @param {TrackedThread} f
 * @param {Set<string>} routes
 * @returns {Promise<[MessagePage|null, ThreadDetail|null, DocumentList|null, AttachmentList|null,
 *   Awaited<ReturnType<typeof readWorksRail>>, Awaited<ReturnType<typeof readPermissionsThread>>,
 *   Awaited<ReturnType<typeof readHumanSecretsThread>>]>}
 */
function readRoutes(f, routes) {
  /** @template T @param {string} route @param {() => T} call @returns {T|null} */
  const read = (route, call) => (routes.has(route) ? call() : null);
  return Promise.all([
    read('messages', () => readThread(f.id, `/messages?after=${f.after}&limit=50${hiddenParam(f.id)}`)),
    read('thread', () => readThread(f.id, '')),
    read('documents', () => readThread(f.id, '/documents?limit=200&order=recent')),
    read('attachments', () => readThread(f.id, '/attachments?limit=200&order=recent')),
    read('decks', () => readWorksRail(f.id, POLL_DELAY)),
    read('permissions', () => readPermissionsThread(f.id, POLL_DELAY)),
    read('secrets', () => readHumanSecretsThread(f.id, POLL_DELAY)),
  ]);
}

/**
 * The new messages of a page enter the stream; those already shown are rewritten.
 * @param {TrackedThread} f
 * @param {MessagePage} page
 * @param {(stream: TrackedThread['stream']) => void} goAtBottom
 * @param {(fresh: TrackedThread['fresh'], count: number) => void} signalFresh
 * @returns {Message[]|null} the messages added; null for a page without items
 */
function applyMessages(f, page, goAtBottom, signalFresh) {
  if (!page.items || !page.items.length) return null;
  const empty = $(':scope > .empty', f.box);
  const alreadyShownIds = new Set(
    $$('.msg[data-mid]', f.box).map((el) => Number(el.dataset.mid)).filter(Number.isFinite)
  );
  const { toAdd, toUpdate, after: afterNew } = classifyPollMessages({
    pageItems: page.items,
    after: f.after,
    shownIds: alreadyShownIds,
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
  return added;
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
  // The server's reaction groups carry the pill fields; `who` may be null on the wire (the pill type says an array).
  if (page.reactions) followReactions(f.box, /** @type {Record<number, import('../messages/reactions-pure.js').ReactionPill[] | undefined>} */ (/** @type {unknown} */ (page.reactions)), msgsById);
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
 * @param {(parts: readonly string[]|null|undefined) => void} screen.syncUnread
 * @param {(stream: TrackedThread['stream']) => void} screen.goAtBottom
 * @param {(fresh: TrackedThread['fresh'], count: number) => void} screen.signalFresh
 * @param {(el: HTMLElement) => void} screen.skipA
 */
export function createThreadLive({ getTrackingThread, loadThread, syncOpenThreadTags, syncUnread, goAtBottom, signalFresh, skipA }) {
  let listeningTics = 0;
  const { followQuestions } = createThreadQuestions({ getTrackingThread, skipA });

  // Per opening of a thread: what this screen has seen of its handoff lines.
  /** @type {WeakMap<TrackedThread, Map<number, { stage: string, since: number }>>} */
  const handoffStages = new WeakMap();

  /** @param {TrackedThread} f */
  async function rereadLinesFiles(f) {
    const seen = handoffStages.get(f) || new Map();
    handoffStages.set(f, seen);
    const ids = linesToReread([...msgsById.values()].filter((m) => m.thread_id === f.id), Date.now(), undefined, seen);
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

  /** The open sheet, when it is the screen the user sees. */
  const followedThread = () => {
    const f = getTrackingThread();
    return f && current === 'threads' && threadId === f.id && !document.hidden ? f : null;
  };

  /**
   * One read of the routes asked for, then what they say is applied.
   * @param {Set<string>} routes
   * @param {boolean} afterOneAction
   */
  async function readAndApply(routes, afterOneAction) {
    const f = followedThread();
    if (!f) return;
    const [page, t, docList, attachments, decks, perms, secrets] = await readRoutes(f, routes);
    if (getTrackingThread() !== f) return;
    setPermissionsThread(f.perms, perms);
    setHumanSecretsThread(f.secrets, f.id, secrets);
    if (page) {
      rememberMessagePageRefs(page);
      const added = applyMessages(f, page, goAtBottom, signalFresh);
      if (added) reader(messageRoutes(added, routes), afterOneAction);
      applyMessageStates(f, page, added ? added.length : 0);
    }
    // Casts: the rail store types its own reading of the two lists.
    if (docList || attachments || decks) {
      setDocuments(f.rail, f.id, /** @type {Parameters<typeof setDocuments>[2]} */ (/** @type {unknown} */ (docList)),
        /** @type {Parameters<typeof setDocuments>[3]} */ (/** @type {unknown} */ (attachments)), decks);
    }
    if (t) refreshThread(f, t, afterOneAction, { loadThread, syncOpenThreadTags, syncUnread });
    if (++listeningTics % 3 === 0) readListening();
    if (listeningTics % 2 === 0) rereadLinesFiles(f);
  }

  const reader = createRouteReader(readAndApply);

  /**
   * @param {boolean} [afterOneAction]
   * @param {{families?: string[]}|null} [scope] what a change made stale; none: everything
   */
  function followThread(afterOneAction, scope) {
    return followedThread() ? reader(threadRoutes(scope && scope.families), afterOneAction) : null;
  }

  return { followQuestions, followThread };
}
