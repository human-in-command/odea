
import { $, $$, api, HUMAN_TYPE } from '../core/core.js';
import { createRouteReader, messageRoutes, threadRoutes } from '../core/change-pure.js';
import { POLL_DELAY_MS } from '../core/core-pure.js';
import { readActivity } from '../activity/activity.ts';
import { pendingLineIds } from '../decks/decks-pure.ts';
import { readWorksRail, setDocuments } from '../documents/documents-rail-store.ts';
import { addMessage, deliveryEl, hiddenParam, messageEl, msgsById,
  rememberMessagePageRefs, renderMermaid } from '../messages/messages.js';
import { shouldRebuildMessage, shouldReplaceDelivery } from '../messages/message-diff-pure.js';
import { readListening } from '../participants/participants.ts';
import { stickAfterNewMessages } from './question-bubble-pure.js';
import { followReactions, keepConfirmedReactions, reactionMark } from '../messages/reactions.js';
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
 * @param {string} path
 * @returns {Promise<any>}
 */
const readThread = (id, path) => api('GET', `/api/v3/threads/${id}${path}`, undefined, POLL_DELAY).catch(() => null);

/**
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
 * @param {TrackedThread} f
 * @param {MessagePage} page
 * @param {(stream: TrackedThread['stream']) => void} goAtBottom
 * @param {(fresh: TrackedThread['fresh'], count: number) => void} signalFresh
 * @param {number} mark
 * @returns {Message[]|null}
 */
function applyMessages(f, page, goAtBottom, signalFresh, mark) {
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
  let needsMermaid = false;
  let rebuilt = 0;
  const hasMermaid = (/** @type {Element | null | undefined} */ el) => Boolean(
    el && (el.matches('.mermaid-block[data-mcode]') || el.querySelector('.mermaid-block[data-mcode]')),
  );
  for (const m of /** @type {Message[]} */ (toUpdate)) {
    keepConfirmedReactions(m, msgsById.get(m.id), mark);
    msgsById.set(m.id, m);
    const already = /** @type {HTMLElement | null} */ (f.box.querySelector(`.msg[data-mid="${m.id}"]`));
    if (already && shouldRebuildMessage(already.dataset?.renderSig, m, true)) {
      const freshEl = messageEl(m, msgsById);
      already.replaceWith(freshEl);
      rebuilt++;
      if (hasMermaid(freshEl)) needsMermaid = true;
    }
  }
  /** @type {Message[]} */
  const added = [];
  for (const m of /** @type {Message[]} */ (toAdd)) {
    msgsById.set(m.id, m);
    const el = addMessage(f.box, m);
    if (el) {
      el.classList.add('neuf');
      if (hasMermaid(el)) needsMermaid = true;
    }
    added.push(m);
  }
  const fresh = added.length;
  if ((fresh || rebuilt) && empty) empty.remove();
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
  if (needsMermaid) renderMermaid();
  return added;
}

/**
 * @param {TrackedThread} f
 * @param {MessagePage} page
 * @param {number} fresh
 * @param {number} mark
 */
function applyMessageStates(f, page, fresh, mark) {
  let deliveryChanged = false;
  if (page.delivery) {
    for (const [id, d] of Object.entries(page.delivery)) {
      const m = msgsById.get(Number(id));
      const prevDelivery = m ? m.delivery : null;
      if (m) m.delivery = d;
      const curEl = f.box.querySelector(`.msg[data-mid="${id}"] .msg-dlv`);
      if (curEl && shouldReplaceDelivery(prevDelivery, d, true)) {
        deliveryChanged = true;
        const neu = deliveryEl(d);
        if (neu) curEl.replaceWith(neu);
      }
    }
  }
  if (fresh || deliveryChanged) readActivity();
  // Server reaction groups may carry null who on the wire.
  if (page.reactions) followReactions(f.box, /** @type {Record<number, import('../messages/reactions-pure.js').ReactionPill[] | undefined>} */ (/** @type {unknown} */ (page.reactions)), msgsById, mark);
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

  /** @type {Set<number>} */
  const pendingMessageIds = new Set();
  let pendingCatchUp = false;

  /** @param {TrackedThread} f @param {number[]} ids */
  async function rereadMessages(f, ids) {
    for (const id of ids) {
      const mark = reactionMark();
      /** @type {MessagePage|null} */
      const p = await readThread(f.id, `/messages?after=${id - 1}&limit=1`);
      rememberMessagePageRefs(p);
      const m = p && p.items && p.items[0];
      if (getTrackingThread() !== f || !m || m.id !== id) continue;
      const before = msgsById.get(id);
      keepConfirmedReactions(m, before, mark);
      msgsById.set(id, m);
      const curEl = /** @type {HTMLElement | null} */ (f.box.querySelector(`[data-mid="${id}"]`));
      const sigChanged = curEl ? shouldRebuildMessage(curEl.dataset?.renderSig, m, true) : false;
      const eventChanged = Boolean(before && JSON.stringify(before.event_data ?? null) !== JSON.stringify(m.event_data ?? null));
      if (curEl && (sigChanged || eventChanged)) {
        const freshEl = messageEl(m, msgsById);
        curEl.replaceWith(freshEl);
        if (freshEl.matches('.mermaid-block[data-mcode]') || freshEl.querySelector('.mermaid-block[data-mcode]')) {
          renderMermaid();
        }
      }
    }
  }

  const followedThread = () => {
    const f = getTrackingThread();
    return f && current === 'threads' && threadId === f.id && !document.hidden ? f : null;
  };

  /**
   * @param {Set<string>} routes
   * @param {boolean} afterOneAction
   */
  async function readAndApply(routes, afterOneAction) {
    const f = followedThread();
    if (!f) return;
    const requestedIds = [...pendingMessageIds];
    pendingMessageIds.clear();
    const catchUp = pendingCatchUp;
    pendingCatchUp = false;
    const idsToReread = new Set(
      requestedIds.filter((id) => {
        const m = msgsById.get(id);
        return m && m.thread_id === f.id;
      }),
    );
    if (catchUp) {
      for (const id of pendingLineIds([...msgsById.values()].filter((m) => m.thread_id === f.id), Date.now())) {
        idsToReread.add(id);
      }
    }
    const mark = reactionMark();
    const [page, t, docList, attachments, decks, perms, secrets] = await readRoutes(f, routes);
    if (getTrackingThread() !== f) return;
    setPermissionsThread(f.perms, perms);
    setHumanSecretsThread(f.secrets, f.id, secrets);
    if (page) {
      if (page.items) {
        for (const item of page.items) {
          if (item && typeof item.id === 'number') idsToReread.delete(item.id);
        }
      }
      rememberMessagePageRefs(page);
      const added = applyMessages(f, page, goAtBottom, signalFresh, mark);
      if (added) reader(messageRoutes(added, routes), afterOneAction);
      applyMessageStates(f, page, added ? added.length : 0, mark);
    }
    if (idsToReread.size) await rereadMessages(f, [...idsToReread]);
    // Rail store defines its own types for document and attachment lists.
    if (docList || attachments || decks) {
      setDocuments(f.rail, f.id, /** @type {Parameters<typeof setDocuments>[2]} */ (/** @type {unknown} */ (docList)),
        /** @type {Parameters<typeof setDocuments>[3]} */ (/** @type {unknown} */ (attachments)), decks);
    }
    if (t) refreshThread(f, t, afterOneAction, { loadThread, syncOpenThreadTags, syncUnread });
    if (++listeningTics % 3 === 0) readListening();
  }

  const reader = createRouteReader(readAndApply);

  /**
   * @param {boolean} [afterOneAction]
   * @param {import('../core/change-pure.js').PartialScope|null} [scope]
   */
  function followThread(afterOneAction, scope) {
    if (!followedThread()) return null;
    if (scope && Array.isArray(scope.messageIds)) {
      for (const id of scope.messageIds) {
        if (typeof id === 'number' && Number.isInteger(id) && id > 0) pendingMessageIds.add(id);
      }
    }
    if (scope && (scope.catchUp || (scope.thread === '*' && (!scope.families || !scope.families.length)))) {
      pendingCatchUp = true;
    }
    return reader(threadRoutes(scope && scope.families), afterOneAction);
  }

  return { followQuestions, followThread };
}
