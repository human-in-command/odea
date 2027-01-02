
import { api, errorBox, h, HUMAN_TYPE } from '../core/core.ts';
import { errorStatus } from '../core/core-pure.ts';
import { anchorStep } from '../core/anchor-pure.ts';
import { canMergeCarrierIntoText, continuationOf, expandedByPerson, groupHumanCarriers, isDeckCarrierBubble,
  isStandaloneCarrier, messageFiles, filesHeldBy } from '../attachments/attachments-pure.ts';
import { answeredQuestion, isDraftFilePill, mergeEvents, pageWithdrawals } from '../events/events-pure.ts';
import { groupEventSeries } from '../events/events-series-pure.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { EVERYTHING, maxElementMessageId, slice, sliceAroundAnchor, sliceForward, SLICE } from './mounting-pure.ts';
import { shouldRebuildMessage } from './message-diff-pure.ts';
import { redrawHeld } from './question-hold.ts';
import { chronological, topAfterAppend } from '../threads/one-to-one-thread-pure.ts';

export type ThreadLine = import('../events/events-shared-pure.ts').ThreadLine;
export type ThreadGroup = import('../events/events-pure.ts').ThreadGroup;
export type CardMessage = import('./messages-card.ts').CardMessage;
export type MessagingMessagesPageResponse = import('../../../tests/front/types/api.generated.js').MessagingMessagesPageResponse;
export type SliceOptions = import('./mounting-pure.ts').SliceOptions;
export type DocState = import('../events/events-pure.ts').DocState;

export type StreamWithdrawal = { qui?: string | null, raison?: string | null } | null | undefined;

export type StreamDeps = {
  getMsgsById: () => Map<number, CardMessage>,
  rememberMessagePageRefs: (page: MessagingMessagesPageResponse | null | undefined) => void,
  hiddenParam: (tid: number) => string,
  pillDocumentState: (m: ThreadLine) => DocState | null,
  pillEl: (group: ThreadGroup) => HTMLElement,
  seriesEl?: (series: import('../events/events-series-pure.ts').QuietSeries) => HTMLElement,
  addEvent: (box: HTMLElement, m: ThreadLine, beforeEl?: Element | null) => HTMLElement,
  rebuildEventEl?: (target: HTMLElement) => HTMLElement | null,
  messageEl: (m: CardMessage, byId?: Map<number, CardMessage> | null, group?: CardMessage[] | null,
    withdrawal?: StreamWithdrawal) => HTMLElement,
  renderMermaid: () => void
};

function mountLeRest(box: HTMLElement, mark: Comment, remainder: () => number, take: (setting: SliceOptions) => Node[], deps: StreamDeps) {
  const schedule = () => requestAnimationFrame(() => setTimeout(next, 0));
  function next() {
    if (!box.isConnected || !mark.isConnected) return;
    const win = box.closest('.thread-stream');
    const top = win ? win.scrollTop : 0;
    const beforeValue = win ? win.scrollHeight : 0;
    mark.after(...take(SLICE));
    if (win) {
      // __stuck is set by the scroll handler on .thread-stream.
      win.scrollTop = (win as { __stuck?: boolean }).__stuck ? win.scrollHeight
        : topAfterAppend(top, beforeValue, win.scrollHeight);
    }
    deps.renderMermaid();
    if (remainder()) schedule(); else mark.remove();
  }
  schedule();
}

function renderOf(g: ThreadGroup, byId: Map<number, CardMessage>, values: Map<number, StreamWithdrawal>, deps: StreamDeps): () => HTMLElement {
  return () => {
    if (g.rendering && g.rendering.demande) {
      return deps.messageEl((g.rendering.demande as CardMessage), byId, null,
        { qui: g.rendering.quiRetire, raison: g.rendering.raison });
    }
    if (!g.rendering && g.m.kind === 'request' && g.m.removed_at && values.has(g.m.id)) {
      return deps.messageEl((g.m as CardMessage), byId, null, values.get(g.m.id));
    }
    if (g.rendering) return deps.pillEl(g);
    const fresh = byId.get(g.m.id);
    const target = fresh && g.m._mergedFiles
      ? { ...fresh, _mergedFiles: g.m._mergedFiles, _mergedCarrierIds: g.m._mergedCarrierIds }
      : (fresh || g.m);
    return deps.messageEl((target as CardMessage), byId, g.members.length > 1 ? g.members : null);
  };
}

type RenderEntry = {
  render: () => HTMLElement;
  containsId: (id: number) => boolean;
};

function elementGroupRaw(el: HTMLElement): string | undefined {
  return el.dataset.groupe;
}

function takeBackward(end: number, renders: RenderEntry[], setting: SliceOptions): { elements: Node[]; nextEnd: number } {
  const r = slice(end, (i) => renders[i].render(), () => performance.now(), setting);
  return { elements: (r.elements as Node[]), nextEnd: r.debut };
}

function mountWindowRest(
  box: HTMLElement,
  markBefore: Comment | null,
  markAfter: Comment | null,
  renders: RenderEntry[],
  initialBeforeEnd: number,
  initialAfterStart: number,
  deps: StreamDeps,
) {
  let beforeEnd = initialBeforeEnd;
  let afterStart = initialAfterStart;
  let preferAfter = true;
  const schedule = () => requestAnimationFrame(() => setTimeout(next, 0));
  function next() {
    if (!box.isConnected) return;
    const canAfter = afterStart < renders.length && !!markAfter && markAfter.isConnected;
    const canBefore = beforeEnd > 0 && !!markBefore && markBefore.isConnected;
    if (!canAfter && !canBefore) {
      if (markBefore && markBefore.isConnected) markBefore.remove();
      if (markAfter && markAfter.isConnected) markAfter.remove();
      return;
    }
    const doAfter = canAfter && (preferAfter || !canBefore);
    preferAfter = !preferAfter;
    if (doAfter && markAfter) {
      const r = sliceForward(afterStart, renders.length, (i) => renders[i].render(), () => performance.now(), SLICE);
      afterStart = r.nextStart;
      markAfter.before(...(r.elements as Node[]));
      if (afterStart >= renders.length) markAfter.remove();
    } else if (canBefore && markBefore) {
      const win = box.closest('.thread-stream');
      const top = win ? win.scrollTop : 0;
      const beforeValue = win ? win.scrollHeight : 0;
      const r = takeBackward(beforeEnd, renders, SLICE);
      beforeEnd = r.nextEnd;
      markBefore.after(...r.elements);
      if (win) {
        win.scrollTop = (win as { __stuck?: boolean }).__stuck ? win.scrollHeight
          : topAfterAppend(top, beforeValue, win.scrollHeight);
      }
      if (beforeEnd <= 0) markBefore.remove();
    }
    deps.renderMermaid();
    const stillAfter = afterStart < renders.length && !!markAfter && markAfter.isConnected;
    const stillBefore = beforeEnd > 0 && !!markBefore && markBefore.isConnected;
    if (stillAfter || stillBefore) schedule();
  }
  schedule();
}

function groupContainsId(g: ThreadGroup, id: number): boolean {
  if (g.m.id === id) return true;
  if (Array.isArray(g.m._mergedCarrierIds) && g.m._mergedCarrierIds.includes(id)) return true;
  return g.members.some((x) => x.id === id);
}

// Return thunks that re-read byId on slice mount so heartbeat updates are picked up.
function rendersOf(items: ThreadLine[] | null | undefined, byId: Map<number, CardMessage>, deps: StreamDeps): RenderEntry[] {
  const filtered = (items || []).filter((m) => !isDeckCarrierBubble(m) && !isDraftFilePill(m, deps.pillDocumentState(m)));
  const visible = groupHumanCarriers(filtered);
  const groups: ThreadGroup[] = [];
  for (const g of mergeEvents((visible as ThreadLine[]))) {
    const last = groups[groups.length - 1];
    if (last && !last.rendering && !g.rendering && !isStandaloneCarrier(last.m) && !isStandaloneCarrier(g.m)
      && continuationOf(last.members[last.members.length - 1], g.m)) {
      last.members.push(...g.members);
      continue;
    }
    groups.push(g);
  }
  const { valeurs: values, absorbees: absorbed } = pageWithdrawals(groups);
  const kept = groups.filter((g) => !absorbed.has(g.m.id));
  return groupEventSeries(kept, deps.pillDocumentState).map((item) => {
    if (item.kind === 'series') {
      return {
        render: () => (deps.seriesEl ? deps.seriesEl(item) : deps.pillEl(item.entries[0].group)),
        containsId: (id: number) => item.memberIds.includes(id),
      };
    }
    return {
      render: renderOf(item.group, byId, values, deps),
      containsId: (id: number) => groupContainsId(item.group, id),
    };
  });
}

async function loadMessages(deps: StreamDeps, t: { id: number, last_message_id?: number | null }, box: HTMLElement, before: number | null, anchor: number | null, isStale?: () => boolean, integer?: boolean): Promise<boolean | void> {
  const abandoned = () => (isStale ? isStale() : false) || (!!before && !box.isConnected);
  if (!t.last_message_id) {
    if (!abandoned()) box.appendChild(h('div', { class: 'empty', text: tp('msg.no_message') }));
    return;
  }
  const cursor = before || t.last_message_id + 1;
  let page: MessagingMessagesPageResponse;
  try {
    page = await api('GET', `/api/v3/threads/${t.id}/messages?limit=50&before=${cursor}${deps.hiddenParam(t.id)}`);
  } catch (e) {
    if (abandoned()) return;
    if (errorStatus(e) !== 401) box.appendChild(errorBox(e));
    return;
  }
  if (abandoned()) return;
  const pages = [page];
  deps.rememberMessagePageRefs(page);
  let found = null;
  if (anchor) {
    for (let readOnes = 1; ; readOnes++) {
      const step = anchorStep(page, anchor, readOnes);
      if (step.verdict === 'trouve') { found = step.message; break; }
      if (step.verdict === 'fin') break;
      let following: MessagingMessagesPageResponse;
      try {
        following = await api('GET', `/api/v3/threads/${t.id}/messages?limit=50&before=${step.cursor}${deps.hiddenParam(t.id)}`);
      } catch (e) { break; }
      if (abandoned()) return false;
      if (!following.items || !following.items.length) break;
      deps.rememberMessagePageRefs(following);
      pages.push(following);
      page = following;
    }
    if (!found) {
      if (before) return false;
      pages.length = 1;
    }
  }
  if (abandoned()) return false;
  const msgsById = deps.getMsgsById();
  const items = (chronological(pages) as ThreadLine[]);
  items.forEach((m) => msgsById.set((m.id as number), (m as CardMessage)));
  const frag = document.createDocumentFragment();
  const oldMore = items[0];
  if (pages[pages.length - 1].has_more && oldMore) {
    const btn = h('button', { class: 'load-more', type: 'button', text: tp('msg.earlier_messages'),
      onclick: () => { btn.remove(); loadMessages(deps, t, box, oldMore.id, null, isStale); } });
    frag.appendChild(btn);
  }
  const renders = rendersOf(items, msgsById, deps);
  const anchorIdx = anchor && found ? renders.findIndex((entry) => entry.containsId(anchor)) : -1;
  let remainder = renders.length;
  let mark: Comment | null = null;
  let markBefore: Comment | null = null;
  let markAfter: Comment | null = null;
  let winBeforeEnd = 0;
  let winAfterStart = renders.length;
  const take = (setting: SliceOptions) => {
    const r = takeBackward(remainder, renders, setting);
    remainder = r.nextEnd;
    return r.elements;
  };
  if (!integer && anchorIdx >= 0) {
    const initial = sliceAroundAnchor(renders.length, anchorIdx, (i) => renders[i].render(), () => performance.now(), SLICE);
    winBeforeEnd = initial.beforeEnd;
    winAfterStart = initial.afterStart;
    markBefore = winBeforeEnd > 0 ? document.createComment('montage-avant') : null;
    markAfter = winAfterStart < renders.length ? document.createComment('montage-apres') : null;
    if (markBefore) frag.appendChild(markBefore);
    frag.append(...(initial.elements as Node[]));
    if (markAfter) frag.appendChild(markAfter);
  } else {
    const firstOnes = take(integer ? EVERYTHING : SLICE);
    mark = remainder ? document.createComment('montage') : null;
    if (mark) frag.appendChild(mark);
    frag.append(...firstOnes);
  }
  const win = before ? box.closest('.thread-stream') : null;
  const beforeValue = win ? win.scrollHeight : 0;
  if (before && anchor) {
    const existingBtn = box.querySelector(':scope > .load-more');
    if (existingBtn) existingBtn.remove();
  }
  box.insertBefore(frag, box.firstChild);
  if (win) win.scrollTop = topAfterAppend(win.scrollTop, beforeValue, win.scrollHeight);
  deps.renderMermaid();
  if (markBefore || markAfter) mountWindowRest(box, markBefore, markAfter, renders, winBeforeEnd, winAfterStart, deps);
  else if (mark) mountLeRest(box, mark, () => remainder, take, deps);
  return !!found;
}

function continuationEl(deps: StreamDeps, box: HTMLElement, m: CardMessage, msgsById: Map<number, CardMessage>): HTMLElement | null {
  const last = (box.lastElementChild as HTMLElement | null);
  const ids = last && last.matches('.msg') && last.dataset.mid
    ? (elementGroupRaw(last) || last.dataset.mid).split(',').map(Number) : null;
  const next = ids && ids.every((id) => msgsById.has(id))
    ? ids.map((id) => (msgsById.get(id) as CardMessage)) : null;
  if (next && last && continuationOf(next[next.length - 1], m)) {
    const el = deps.messageEl(next[0], msgsById, [...next, m]);
    last.replaceWith(el);
    return el;
  }
  return null;
}

function carrierMergeEl(deps: StreamDeps, box: HTMLElement, m: CardMessage, msgsById: Map<number, CardMessage>): HTMLElement | null {
  const last = (box.lastElementChild as HTMLElement | null);
  if (!(last && last.classList && last.dataset.mid)) return null;
  const prevMsg = msgsById.get(Number(last.dataset.mid));
  if (!(prevMsg && canMergeCarrierIntoText(prevMsg, m))) return null;
  if (!last.classList.contains('msg-file-capsule') && !expandedByPerson(prevMsg)) return null;
  const merged = {
    ...m,
    _mergedFiles: [...filesHeldBy(prevMsg), ...filesHeldBy(m)],
    _mergedCarrierIds: [prevMsg.id],
  };
  const el = deps.messageEl(merged, msgsById);
  last.replaceWith(el);
  return el;
}

export function tailMaxMessageId(box: HTMLElement): number {
  let cur: Element | null = box.lastElementChild;
  while (cur) {
    const el = cur as HTMLElement;
    const ds = el.dataset;
    if (ds && ds.mid !== undefined && (el.classList?.contains('msg') || el.classList?.contains('msg-sys'))) {
      return maxElementMessageId(ds.mid, elementGroupRaw(el), ds.fus);
    }
    const prev: Element | null | undefined = cur.previousElementSibling;
    if (prev === undefined) return Infinity;
    cur = prev;
  }
  return 0;
}

function inspectTailForInsert(box: HTMLElement, msgId: number | null): {
  skipExisting: boolean;
  insertionPoint: Element | null;
  fallbackScan: boolean;
} {
  let cur: Element | null = box.lastElementChild;
  if (!cur) return { skipExisting: true, insertionPoint: null, fallbackScan: false };
  let localFirst: Element | null = null;
  let higher: Element | null = null;
  let sawConfirmed = false;
  let tailStrictlyBefore = false;
  while (cur) {
    const el = cur as HTMLElement;
    const ds = el.dataset;
    if (ds && ds.localId !== undefined) {
      localFirst = cur;
    } else if (ds && ds.mid !== undefined && (el.classList?.contains('msg') || el.classList?.contains('msg-sys'))) {
      if (!sawConfirmed) {
        sawConfirmed = true;
        const tailMax = maxElementMessageId(ds.mid, elementGroupRaw(el), ds.fus);
        if (msgId != null && msgId > tailMax) {
          tailStrictlyBefore = true;
          break;
        }
      }
      const cid = Number(ds.mid);
      if (msgId != null && cid > msgId) {
        higher = cur;
      } else {
        break;
      }
    }
    const prev: Element | null | undefined = cur.previousElementSibling;
    if (prev === undefined) {
      return { skipExisting: false, insertionPoint: higher || localFirst, fallbackScan: true };
    }
    cur = prev;
  }
  return {
    skipExisting: !sawConfirmed || tailStrictlyBefore,
    insertionPoint: higher || localFirst,
    fallbackScan: false,
  };
}

// Insert before in-flight local-first bubbles (data-local-id) and higher server IDs.
function addMessage(deps: StreamDeps, box: HTMLElement, m: CardMessage): HTMLElement | null {
  const msgsById = deps.getMsgsById();
  if (isDeckCarrierBubble(m) || isDraftFilePill(m, deps.pillDocumentState(m))) return null;
  const msgId = m && typeof m.id === 'number' ? m.id : null;
  const tail = inspectTailForInsert(box, msgId);
  if (!tail.skipExisting && msgId != null) {
    let existing = (box.querySelector(`.msg[data-mid="${msgId}"], .msg-sys[data-mid="${msgId}"]`) as HTMLElement | null);
    if (!existing) {
      const inner = (box.querySelector(`.msg-sys [data-mid="${msgId}"]`) as HTMLElement | null);
      existing = inner ? (inner.closest('.msg-sys') as HTMLElement | null) : null;
    }
    if (existing) {
      if (existing.classList.contains('msg-sys') && deps.rebuildEventEl) {
        return deps.rebuildEventEl(existing) || existing;
      }
      if (redrawHeld(existing, m) || !shouldRebuildMessage(existing.dataset?.renderSig, m, true)) return existing;
      const fresh = deps.messageEl(m, msgsById);
      existing.replaceWith(fresh);
      return fresh;
    }
  }
  let pointInsertion = tail.insertionPoint;
  if (tail.fallbackScan) {
    const localFirst = box.querySelector(':scope > [data-local-id]');
    let largeMoreNext: Element | null = null;
    if (msgId != null) {
      for (const candidate of box.querySelectorAll(':scope > .msg[data-mid], :scope > .msg-sys[data-mid]')) {
        if (Number((candidate as HTMLElement).dataset.mid) > msgId) { largeMoreNext = candidate; break; }
      }
    }
    pointInsertion = largeMoreNext || localFirst || null;
  }

  if (m.kind === 'system') {
    return deps.addEvent(box, m, pointInsertion);
  }
  if (!pointInsertion) {
    const merged = carrierMergeEl(deps, box, m, msgsById);
    if (merged) return merged;
  }
  answerQuestionInPlace(box, m, msgsById, deps.messageEl);
  if (!pointInsertion) {
    const joined = continuationEl(deps, box, m, msgsById);
    if (joined) return joined;
  }
  const el = deps.messageEl(m, msgsById);
  if (pointInsertion) box.insertBefore(el, pointInsertion);
  else box.appendChild(el);
  return el;
}

export function createMessageStream(deps: StreamDeps) {
  return {
    loadMessages: (t: Parameters<typeof loadMessages>[1], box: HTMLElement, before: number | null, anchor: number | null, isStale?: () => boolean, integer?: boolean) => loadMessages(deps, t, box, before, anchor, isStale, integer),
    elementsOf: (items: ThreadLine[], byId: Map<number, CardMessage>) => rendersOf(items, byId, deps).map((entry) => entry.render()),
    addMessage: (box: HTMLElement, m: CardMessage) => addMessage(deps, box, m),
  };
}

function answerQuestionInPlace(box: HTMLElement, m: CardMessage, msgsById: Map<number, CardMessage>, messageEl: StreamDeps['messageEl']) {
  if (m.reply_to == null || !m.author || m.author.agent_type !== HUMAN_TYPE) return;
  if (m.id != null) msgsById.set(m.id, m);
  const question = msgsById.get(m.reply_to);
  if (!question || question.kind !== 'request' || question.removed_at) return;
  if (question.request?.answer_mode === 'each' || question.request?.answer_state?.mode === 'each') return;
  const q = answeredQuestion(question, m);
  msgsById.set(q.id, q);
  const card = box.querySelector(`[data-mid="${q.id}"]`);
  if (card && card.matches('.msg.request') && !redrawHeld(card, q)) card.replaceWith(messageEl(q, msgsById));
}
