/*
 * Odea v2 — messages-stream.js:
 * Paginated message loading (`loadMessages`), incremental slice mounting (`mountLeRest`),
 * page grouping (`elementsOf`, `rendersOf`), and live message append/reconciliation (`addMessage`).
 *
 * Native ES module, no build tool; wired by messages.js.
 */

import { api, errorBox, h, HUMAN_TYPE } from '../core/core.js';
import { anchorStep } from '../core/anchor-pure.js';
import { canMergeCarrierIntoText, continuationOf, groupHumanCarriers, isDeckCarrierBubble,
  isStandaloneCarrier, messageFiles, filesHeldBy } from '../attachments/attachments-pure.js';
import { answeredQuestion, isDraftFilePill, mergeEvents, pageWithdrawals } from '../events/events-pure.js';
import { tp } from '../i18n/i18n-pure.js';
import { EVERYTHING, slice, SLICE } from './mounting-pure.js';
import { chronological, topAfterAppend } from '../threads/one-to-one-thread-pure.js';

/** @typedef {import('../events/events-shared-pure.js').ThreadLine} ThreadLine */
/** @typedef {import('../events/events-pure.js').ThreadGroup} ThreadGroup */
/** @typedef {import('./messages-card.js').CardMessage} CardMessage */
/** @typedef {import('../../../tests/front/types/api.generated.js').MessagingMessagesPageResponse} MessagingMessagesPageResponse */
/** @typedef {import('./mounting-pure.js').SliceOptions} SliceOptions */
/** @typedef {import('../events/events-pure.js').DocState} DocState */

/**
 * A withdrawal shown on a card: who withdrew it and why.
 * @typedef {{ qui?: string | null, raison?: string | null } | null | undefined} StreamWithdrawal
 */

/**
 * What the stream reads and draws with: the loaded messages, the reference store, the hidden
 * messages parameter, the document state of a pill, and the element builders of the card and
 * event renderers.
 * @typedef {{
 *   getMsgsById: () => Map<number, CardMessage>,
 *   rememberMessagePageRefs: (page: unknown) => void,
 *   hiddenParam: (tid: number) => string,
 *   pillDocumentState: (m: ThreadLine) => DocState | null,
 *   pillEl: (group: ThreadGroup) => HTMLElement,
 *   addEvent: (box: HTMLElement, m: ThreadLine) => HTMLElement,
 *   messageEl: (m: CardMessage, byId?: Map<number, CardMessage> | null, group?: CardMessage[] | null,
 *     withdrawal?: StreamWithdrawal) => HTMLElement,
 *   renderMermaid: () => void
 * }} StreamDeps
 */

/**
 * The following slices of a page, above the first: whoever reads the end stays there,
 * whoever scrolled up does not move. Thread left (box disconnected), we stop.
 * @param {HTMLElement} box
 * @param {Comment} mark
 * @param {() => number} remainder
 * @param {(setting: SliceOptions) => Node[]} take
 * @param {StreamDeps} deps
 */
function mountLeRest(box, mark, remainder, take, deps) {
  const schedule = () => requestAnimationFrame(() => setTimeout(next, 0));
  function next() {
    if (!box.isConnected || !mark.isConnected) return;
    const win = box.closest('.thread-stream');
    const top = win ? win.scrollTop : 0;
    const beforeValue = win ? win.scrollHeight : 0;
    mark.after(...take(SLICE));
    if (win) {
      // __stuck is a flag the scroll code sets on the window object; TypeScript does not declare it.
      win.scrollTop = /** @type {{ __stuck?: boolean }} */ (win).__stuck ? win.scrollHeight
        : topAfterAppend(top, beforeValue, win.scrollHeight);
    }
    deps.renderMermaid();
    if (remainder()) schedule(); else mark.remove();
  }
  schedule();
}

/**
 * One group of the page as a render function, in page order: the withdrawn request, the
 * message, or the event pill.
 * @param {ThreadGroup} g
 * @param {Map<number, CardMessage>} byId
 * @param {Map<number, StreamWithdrawal>} values
 * @param {StreamDeps} deps
 * @returns {() => HTMLElement}
 */
function renderOf(g, byId, values, deps) {
  return () => {
    if (g.rendering && g.rendering.demande) {
      // A rendering's demande is a thread line; the card renderer takes the card shape.
      return deps.messageEl(/** @type {CardMessage} */ (g.rendering.demande), byId, null,
        { qui: g.rendering.quiRetire, raison: g.rendering.raison });
    }
    if (!g.rendering && g.m.kind === 'request' && g.m.removed_at && values.has(g.m.id)) {
      // g.m is a thread line; the kind check does not narrow it to the card shape messageEl takes.
      return deps.messageEl(/** @type {CardMessage} */ (g.m), byId, null, values.get(g.m.id));
    }
    if (g.rendering) return deps.pillEl(g);
    const fresh = byId.get(g.m.id);
    const target = fresh && g.m._mergedFiles
      ? { ...fresh, _mergedFiles: g.m._mergedFiles, _mergedCarrierIds: g.m._mergedCarrierIds }
      : (fresh || g.m);
    // The target is a thread line or a copy of one; messageEl takes the card shape.
    return deps.messageEl(/** @type {CardMessage} */ (target), byId, g.members.length > 1 ? g.members : null);
  };
}

/**
 * The grouping of `elementsOf` without the rendering: one function per element, called when
 * its slice mounts; it then rereads the message in `byId`, which the heartbeat may have
 * refreshed in between.
 * @param {ThreadLine[] | null | undefined} items
 * @param {Map<number, CardMessage>} byId
 * @param {StreamDeps} deps
 * @returns {Array<() => HTMLElement>}
 */
function rendersOf(items, byId, deps) {
  const filtered = (items || []).filter((m) => !isDeckCarrierBubble(m) && !isDraftFilePill(m, deps.pillDocumentState(m)));
  const visible = groupHumanCarriers(filtered);
  /** @type {ThreadGroup[]} */
  const groups = [];
  // The lines of the page are server messages: their partial type comes from the page's payload,
  // not from missing data, so they are typed as ThreadLine for mergeEvents.
  for (const g of mergeEvents(/** @type {ThreadLine[]} */ (visible))) {
    const last = groups[groups.length - 1];
    if (last && !last.rendering && !g.rendering && !isStandaloneCarrier(last.m) && !isStandaloneCarrier(g.m)
      && continuationOf(last.members[last.members.length - 1], g.m)) {
      last.members.push(...g.members);
      continue;
    }
    groups.push(g);
  }
  const { valeurs: values, absorbees: absorbed } = pageWithdrawals(groups);
  return groups.filter((g) => !absorbed.has(g.m.id)).map((g) => renderOf(g, byId, values, deps));
}

/**
 * The messages of the thread, at the top of the box, oldest to newest. `anchor` (targeted
 * by `/threads/<N>#m<id>`, first load only) loads pages up to it.
 * @param {StreamDeps} deps
 * @param {{ id: number, last_message_id?: number | null }} t
 * @param {HTMLElement} box
 * @param {number | null} before
 * @param {number | null} anchor
 * @param {() => boolean} [isStale]
 * @param {boolean} [integer] when true, the first slice is taken whole (`EVERYTHING`)
 * @returns {Promise<boolean | void>}
 */
async function loadMessages(deps, t, box, before, anchor, isStale, integer) {
  const abandoned = () => (isStale ? isStale() : false) || (!!before && !box.isConnected);
  if (!t.last_message_id) {
    if (!abandoned()) box.appendChild(h('div', { class: 'empty', text: tp('msg.no_message') }));
    return;
  }
  const cursor = before || t.last_message_id + 1;
  /** @type {MessagingMessagesPageResponse} */
  let page;
  try {
    page = await api('GET', `/api/v3/threads/${t.id}/messages?limit=50&before=${cursor}${deps.hiddenParam(t.id)}`);
  } catch (e) {
    if (abandoned()) return;
    if (e.status !== 401) box.appendChild(errorBox(e));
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
      /** @type {MessagingMessagesPageResponse} */
      let following;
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
  // chronological() is typed to return object[]; its items are the thread lines of the pages.
  const items = /** @type {ThreadLine[]} */ (chronological(pages));
  // id is optional in the response type; msgsById is keyed by number, and CardMessage is the map's value type.
  items.forEach((m) => msgsById.set(/** @type {number} */ (m.id), /** @type {CardMessage} */ (m)));
  const frag = document.createDocumentFragment();
  const oldMore = items[0];
  if (pages[pages.length - 1].has_more && oldMore) {
    const btn = h('button', { class: 'load-more', type: 'button', text: tp('msg.earlier_messages'),
      onclick: () => { btn.remove(); loadMessages(deps, t, box, oldMore.id, null, isStale); } });
    frag.appendChild(btn);
  }
  const renders = rendersOf(items, msgsById, deps);
  let remainder = renders.length;
  /** @param {SliceOptions} setting */
  const take = (setting) => {
    const r = slice(remainder, (i) => renders[i](), () => performance.now(), setting);
    remainder = r.debut;
    // MountSlice.elements is typed unknown[]; the callers take Node[].
    return /** @type {Node[]} */ (r.elements);
  };
  const firstOnes = take(integer || anchor ? EVERYTHING : SLICE);
  const mark = remainder ? document.createComment('montage') : null;
  if (mark) frag.appendChild(mark);
  frag.append(...firstOnes);
  const win = before ? box.closest('.thread-stream') : null;
  const beforeValue = win ? win.scrollHeight : 0;
  if (before && anchor) {
    const existingBtn = box.querySelector(':scope > .load-more');
    if (existingBtn) existingBtn.remove();
  }
  box.insertBefore(frag, box.firstChild);
  if (win) win.scrollTop = topAfterAppend(win.scrollTop, beforeValue, win.scrollHeight);
  deps.renderMermaid();
  if (mark) mountLeRest(box, mark, () => remainder, take, deps);
  return !!found;
}

/**
 * The element of a message that joins the last merged line of the box, if it continues it.
 * @param {StreamDeps} deps
 * @param {HTMLElement} box
 * @param {CardMessage} m
 * @param {Map<number, CardMessage>} msgsById
 * @returns {HTMLElement | null}
 */
function continuationEl(deps, box, m, msgsById) {
  // lastElementChild is typed Element; dataset is read, which only HTMLElement has.
  const last = /** @type {HTMLElement | null} */ (box.lastElementChild);
  const ids = last && last.matches('.msg') && last.dataset.mid
    ? (last.dataset.groupe || last.dataset.mid).split(',').map(Number) : null;
  const next = ids && ids.every((id) => msgsById.has(id))
    // every() above checked that each id is in msgsById; the callback does not carry that narrowing.
    ? ids.map((id) => /** @type {CardMessage} */ (msgsById.get(id))) : null;
  if (next && last && continuationOf(next[next.length - 1], m)) {
    const el = deps.messageEl(next[0], msgsById, [...next, m]);
    last.replaceWith(el);
    return el;
  }
  return null;
}

/**
 * The file-capsule merge of a message into the carrier line above it, if it continues it.
 * @param {StreamDeps} deps
 * @param {HTMLElement} box
 * @param {CardMessage} m
 * @param {Map<number, CardMessage>} msgsById
 * @returns {HTMLElement | null}
 */
function carrierMergeEl(deps, box, m, msgsById) {
  // lastElementChild is typed Element; dataset is read, which only HTMLElement has.
  const last = /** @type {HTMLElement | null} */ (box.lastElementChild);
  if (!(last && last.classList && last.classList.contains('msg-file-capsule') && last.dataset.mid)) return null;
  const prevMsg = msgsById.get(Number(last.dataset.mid));
  if (!(prevMsg && canMergeCarrierIntoText(prevMsg, m))) return null;
  const merged = {
    ...m,
    _mergedFiles: [...filesHeldBy(prevMsg), ...filesHeldBy(m)],
    _mergedCarrierIds: [prevMsg.id],
  };
  const el = deps.messageEl(merged, msgsById);
  last.replaceWith(el);
  return el;
}

/**
 * Adds the new message `m` at the bottom of `box` (the thread heartbeat), always BEFORE
 * any local-first bubbles still in flight (`data-local-id`) and before any already
 * reconciled server message of a higher id.
 * @param {StreamDeps} deps
 * @param {HTMLElement} box
 * @param {CardMessage} m
 * @returns {HTMLElement | null}
 */
function addMessage(deps, box, m) {
  const msgsById = deps.getMsgsById();
  if (isDeckCarrierBubble(m) || isDraftFilePill(m, deps.pillDocumentState(m))) return null;
  const existing = m && typeof m.id === 'number' ? box.querySelector(`.msg[data-mid="${m.id}"], .msg-sys[data-mid="${m.id}"]`) : null;
  if (existing) {
    const fresh = deps.messageEl(m, msgsById);
    existing.replaceWith(fresh);
    return fresh;
  }
  const localFirst = box.querySelector(':scope > [data-local-id]');
  let largeMoreNext = null;
  if (m && typeof m.id === 'number') {
    for (const candidate of box.querySelectorAll(':scope > .msg[data-mid], :scope > .msg-sys[data-mid]')) {
      // querySelectorAll gives Element; dataset is an HTMLElement property.
      if (Number(/** @type {HTMLElement} */ (candidate).dataset.mid) > m.id) { largeMoreNext = candidate; break; }
    }
  }
  const pointInsertion = largeMoreNext || localFirst || null;

  if (m.kind === 'system') {
    if (!pointInsertion) return deps.addEvent(box, m);
    const elSys = deps.messageEl(m, msgsById);
    box.insertBefore(elSys, pointInsertion);
    return elSys;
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

/**
 * Builds the thread-stream loader, grouping renderer, and live append helpers bound to a
 * `messages.js` instance.
 * @param {StreamDeps} deps
 */
export function createMessageStream(deps) {
  return {
    /** @param {Parameters<typeof loadMessages>[1]} t @param {HTMLElement} box @param {number | null} before @param {number | null} anchor @param {() => boolean} [isStale] @param {boolean} [integer] */
    loadMessages: (t, box, before, anchor, isStale, integer) => loadMessages(deps, t, box, before, anchor, isStale, integer),
    /** @param {ThreadLine[]} items @param {Map<number, CardMessage>} byId */
    elementsOf: (items, byId) => rendersOf(items, byId, deps).map((render) => render()),
    /** @param {HTMLElement} box @param {CardMessage} m */
    addMessage: (box, m) => addMessage(deps, box, m),
  };
}

/**
 * A human reply `m` to an open question card in `box` replaces that card by its answered form.
 * @param {HTMLElement} box
 * @param {CardMessage} m
 * @param {Map<number, CardMessage>} msgsById
 * @param {StreamDeps['messageEl']} messageEl
 */
function answerQuestionInPlace(box, m, msgsById, messageEl) {
  if (m.reply_to == null || !m.author || m.author.agent_type !== HUMAN_TYPE) return;
  if (m.id != null) msgsById.set(m.id, m);
  const question = msgsById.get(m.reply_to);
  if (!question || question.kind !== 'request' || question.removed_at) return;
  const q = answeredQuestion(question, m);
  msgsById.set(q.id, q);
  const card = box.querySelector(`[data-mid="${q.id}"]`);
  if (card && card.matches('.msg.request')) card.replaceWith(messageEl(q, msgsById));
}
