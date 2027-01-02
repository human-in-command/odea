
import { api, HUMAN_TYPE } from '../core/core.ts';
import { createRouteReader, messageRoutes, threadRoutes } from '../core/change-pure.ts';
import { POLL_DELAY_MS } from '../core/core-pure.ts';
import { readActivity } from '../activity/activity.ts';
import { pendingLineIds } from '../decks/decks-pure.ts';
import { readWorksRail, setDocuments } from '../documents/documents-rail-store.ts';
import { addMessage, deliveryEl, hiddenParam, messageEl, msgsById,
  rebuildEventEl, rememberMessagePageRefs, renderMermaid } from '../messages/messages.ts';
import { tailMaxMessageId } from '../messages/messages-stream.ts';
import { shouldRebuildMessage, shouldReplaceDelivery } from '../messages/message-diff-pure.ts';
import { questionIdsToReread } from '../messages/question-answers-pure.ts';
import { QUESTION_LEFT, redrawHeld } from '../messages/question-hold.ts';
import { readListening } from '../participants/participants.ts';
import { stickAfterNewMessages } from './question-bubble-pure.ts';
import { followReactions, keepConfirmedReactions, reactionMark } from '../messages/reactions.ts';
import { readHumanSecretsThread, setHumanSecretsThread, stateSecretEl } from '../messages/secret.ts';
import { classifyPollMessages } from '../composer/shortcuts-pure.ts';
import { current, threadId } from '../shell/state.ts';
import { readPermissionsThread, setPermissionsThread } from './thread-permission.ts';
import { markSeen } from './thread-prefs.ts';
import { createThreadQuestions } from './thread-questions.ts';
import { refreshThread } from './thread-refresh.ts';

export type ThreadDetail = import('./thread-prefs.ts').ThreadDetail;
export type TrackedThread = import('./thread-prefs.ts').TrackedThread;
export type Routes = import('../../../tests/front/types/api.generated.js').Routes;
export type MessagePage = Routes['GET /api/v3/threads/{thread_id}/messages'];
export type DocumentList = Routes['GET /api/v3/threads/{thread_id}/documents'];
export type AttachmentList = Routes['GET /api/v3/threads/{thread_id}/attachments'];
export type Message = Parameters<typeof messageEl>[0];

const POLL_DELAY = { delayMs: POLL_DELAY_MS };

const readThread = (id: number, path: string): Promise<any> => api('GET', `/api/v3/threads/${id}${path}`, undefined, POLL_DELAY).catch(() => null);

function readRoutes(f: TrackedThread, routes: Set<string>): Promise<[MessagePage|null, ThreadDetail|null, DocumentList|null, AttachmentList|null,
  Awaited<ReturnType<typeof readWorksRail>>, Awaited<ReturnType<typeof readPermissionsThread>>,
  Awaited<ReturnType<typeof readHumanSecretsThread>>]> {
  const read = <T>(route: string, call: () => T): T|null => (routes.has(route) ? call() : null);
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

function applyMessages(f: TrackedThread, page: MessagePage, goAtBottom: (stream: TrackedThread['stream']) => void, signalFresh: (fresh: TrackedThread['fresh'], count: number) => void, mark: number): Message[]|null {
  if (!page.items || !page.items.length) return null;
  const empty = f.box.firstElementChild?.classList?.contains('empty') ? f.box.firstElementChild : null;
  const tailMax = tailMaxMessageId(f.box);
  const alreadyShownIds = new Set<number>();
  for (const item of page.items) {
    if (!item || typeof item.id !== 'number') continue;
    if (item.id <= tailMax && f.box.querySelector(`.msg[data-mid="${item.id}"]`)) {
      alreadyShownIds.add(item.id);
    }
  }
  const { toAdd, toUpdate, after: afterNew } = classifyPollMessages({
    pageItems: page.items,
    after: f.after,
    shownIds: alreadyShownIds,
  });
  f.after = afterNew;
  let needsMermaid = false;
  let rebuilt = 0;
  const hasMermaid = (el: Element | null | undefined) => Boolean(
    el && (el.matches('.mermaid-block[data-mcode]') || el.querySelector('.mermaid-block[data-mcode]')),
  );
  for (const m of (toUpdate as Message[])) {
    keepConfirmedReactions(m, msgsById.get(m.id), mark);
    msgsById.set(m.id, m);
    const already = (f.box.querySelector(`.msg[data-mid="${m.id}"]`) as HTMLElement | null);
    if (already && !redrawHeld(already, m) && shouldRebuildMessage(already.dataset?.renderSig, m, true)) {
      const freshEl = messageEl(m, msgsById);
      already.replaceWith(freshEl);
      rebuilt++;
      if (hasMermaid(freshEl)) needsMermaid = true;
    }
  }
  const added: Message[] = [];
  for (const m of (toAdd as Message[])) {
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

function applyMessageStates(f: TrackedThread, page: MessagePage, fresh: number, mark: number) {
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
  if (page.reactions) followReactions(f.box, ((page.reactions as unknown) as Record<number, import('../messages/reactions-pure.ts').ReactionPill[] | undefined>), msgsById, mark);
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

export function createThreadLive({ getTrackingThread, loadThread, syncOpenThreadTags, syncUnread, goAtBottom, signalFresh, skipA }: { getTrackingThread: () => TrackedThread|null, loadThread: (id: number, keep?: boolean) => unknown, syncOpenThreadTags: () => void, syncUnread: (parts: readonly string[]|null|undefined) => void, goAtBottom: (stream: TrackedThread['stream']) => void, signalFresh: (fresh: TrackedThread['fresh'], count: number) => void, skipA: (el: HTMLElement) => void }) {
  let listeningTics = 0;
  const { followQuestions } = createThreadQuestions({ getTrackingThread, skipA });

  const pendingMessageIds: Set<number> = new Set();
  let pendingCatchUp = false;

  async function rereadMessages(f: TrackedThread, ids: number[]) {
    for (const id of ids) {
      const mark = reactionMark();
      const p: MessagePage|null = await readThread(f.id, `/messages?after=${id - 1}&limit=1`);
      rememberMessagePageRefs(p);
      const m = p && p.items && p.items[0];
      if (getTrackingThread() !== f || !m || m.id !== id) continue;
      const before = msgsById.get(id);
      keepConfirmedReactions(m, before, mark);
      msgsById.set(id, m);
      const curEl = (f.box.querySelector(`[data-mid="${id}"]`) as HTMLElement | null);
      const sigChanged = curEl ? shouldRebuildMessage(curEl.dataset?.renderSig, m, true) : false;
      const eventChanged = Boolean(before && JSON.stringify(before.event_data ?? null) !== JSON.stringify(m.event_data ?? null));
      if (curEl && (sigChanged || eventChanged)) {
        const sysEl = (curEl.closest('.msg-sys') as HTMLElement | null);
        if (sysEl) {
          rebuildEventEl(sysEl);
          continue;
        }
        const freshEl = messageEl(m, msgsById);
        const activeForm = curEl.querySelector('.pt-q-thread');
        if (activeForm && redrawHeld(curEl, m)) {
          const oldEach = curEl.querySelector('.qa-each');
          const newEach = freshEl.querySelector('.qa-each');
          if (oldEach && newEach) oldEach.replaceWith(newEach);
          else if (!oldEach && newEach) activeForm.before(newEach);
          continue;
        }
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

  async function readAndApply(routes: Set<string>, afterOneAction: boolean) {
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
      const deckMsgs = ([...msgsById.values()].filter((m) => m.thread_id === f.id) as unknown) as import('../decks/decks-merge-pure.ts').ThreadMessage[];
      for (const id of pendingLineIds(deckMsgs, Date.now())) {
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
      if (added) {
        for (const qid of questionIdsToReread(added, msgsById)) idsToReread.add(qid);
        reader(messageRoutes(added, routes), afterOneAction);
      }
      applyMessageStates(f, page, added ? added.length : 0, mark);
    }
    if (idsToReread.size) await rereadMessages(f, [...idsToReread]);
    // Rail store defines its own types for document and attachment lists.
    if (docList || attachments || decks) {
      setDocuments(f.rail, f.id, ((docList as unknown) as Parameters<typeof setDocuments>[2]),
        ((attachments as unknown) as Parameters<typeof setDocuments>[3]), decks);
    }
    if (t) refreshThread(f, t, afterOneAction, { loadThread, syncOpenThreadTags, syncUnread });
    if (++listeningTics % 3 === 0) readListening();
  }

  const reader = createRouteReader(readAndApply);

  window.addEventListener(QUESTION_LEFT, (ev) => {
    const f = followedThread();
    const { rid } = (ev as CustomEvent<{ rid: number }>).detail;
    if (f && msgsById.get(rid)?.thread_id === f.id) rereadMessages(f, [rid]);
  });

  function followThread(afterOneAction?: boolean, scope?: import('../core/change-pure.ts').PartialScope|null) {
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
