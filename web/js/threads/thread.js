/*
 * Odea v2 — the user's interface, thread.js:
 * Open-thread screen orchestrator: loading (`loadThread`), anchor jumping (`jumpToMessage`),
 * pinned message stream, thread fingerprints, and all 20 preserved public exports.
 * Preferences/marks, right-rail cards, action panels, composer, and live heartbeat/bubbles
 * live in sibling `thread-*.js` modules.
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { $, $$, afterAction, api, clear, clearTints, errorBox, h, ifText,
  navigate } from '../core/core.js';
import { createRereadGate, mergeScopes } from '../core/change-pure.js';
import { createRaceTokens } from '../core/core-pure.js';
import { unreadSentence } from '../core/unread-pure.js';
import { applyThreadValues, concerns } from '../core/session-values-pure.js';
import { anchorFromHash, oldestThreadMessageId, sameThreadAnchorAction } from '../core/anchor-pure.js';
import { tp } from '../i18n/i18n-pure.js';
import { clearMsgsById, loadMessages, msgsById, recordParticipation, renderMermaid } from '../messages/messages.js';
import { atBottom, newOnesLabel } from './one-to-one-thread-pure.js';
import { peopleCard, readListening, updateParticipantGauge } from '../participants/participants.js';
import { readHumanSecretsThread, setHumanSecretsThread, threadSecretsZone } from '../messages/secret.js';
import { threadId } from '../shell/state.js';
import { readPermissionsThread, setPermissionsThread, threadPermissionsZone } from './thread-permission.js';
import { compose, prepareAnswerImage } from './thread-composer.js';
import { emptyRail, fillHead, fillRail, headActions } from './thread-head.js';
import { createThreadLive } from './thread-live.js';
import { backButton } from './thread-panels.js';
import {
  accessPill,
  foldedSection,
  ic,
  isTracking,
  iTakePart,
  keepThread,
  markRead,
  markSeen,
  newPill,
  pin,
  scopePill,
  sectionHeader,
  setHuman,
  threadDraft,
  threadTagsHead,
  threadTagsSig,
  threadWithoutAgent,
  tracked,
  unreadThread,
  waitingLine,
} from './thread-prefs.js';
import { codesSessions, threadParticipantsSig, threadStruct } from './thread-sheet-pure.js';

/** @typedef {import('./thread-prefs.js').ThreadDetail} ThreadDetail */
/** @typedef {import('./thread-prefs.js').RailElement} RailElement */
/** @typedef {import('./thread-prefs.js').TrackedThread} TrackedThread */
/** @typedef {TrackedThread['stream']} Stream */
/** @typedef {TrackedThread['fresh']} FreshPill */
/** @typedef {import('./thread-composer.js').ComposerZone} ComposerZone */
/**
 * Where the reader was before a reread of the same thread.
 * @typedef {{app: number, main: number, stream: number, atBottom: boolean, rail: number}} Position
 */

export {
  accessPill,
  foldedSection,
  isTracking,
  iTakePart,
  keepThread,
  markRead,
  newPill,
  pin,
  prepareAnswerImage,
  scopePill,
  sectionHeader,
  setHuman,
  threadDraft,
  threadWithoutAgent,
  tracked,
  unreadThread,
  waitingLine,
};

/** @type {TrackedThread|null} */
let trackingThread = null;

function syncOpenThreadTags() {
  const f = trackingThread;
  if (!f || !f.thread) return;
  const t = f.thread;
  const sigTags = threadTagsSig(t);
  const tags = $('.head-tags', f.col);
  if (tags && tags.dataset.sig !== sigTags) {
    tags.replaceWith(threadTagsHead(t, { skipScope: true }));
  }
  const tagsRail = $('.rail-ident .head-tags', f.rail);
  if (tagsRail && tagsRail.dataset.sig !== sigTags) {
    tagsRail.replaceWith(threadTagsHead(t));
  }
}

addEventListener('odea:spaces-loaded', syncOpenThreadTags);
addEventListener('odea:lang', syncOpenThreadTags);

// -- message stream pinning & anchor jumping ----------------------------------------------

/** @type {ResizeObserver|null} */
let streamObs = null;

/**
 * @param {Stream} stream
 * @param {boolean} [soft]
 */
function goAtBottom(stream, soft) {
  stream.__stuck = true;
  stream.scrollTo({ top: stream.scrollHeight, behavior: soft ? 'smooth' : 'auto' });
}

/**
 * @param {FreshPill} fresh
 * @param {number} k
 */
function signalFresh(fresh, k) {
  fresh.__n = (fresh.__n || 0) + k;
  ifText($('.flux-neuf-t', fresh), newOnesLabel(fresh.__n));
  fresh.hidden = false;
}

/** @param {FreshPill} fresh */
function hideFresh(fresh) { fresh.__n = 0; fresh.hidden = true; }

/**
 * @param {Stream} stream
 * @param {HTMLElement} msgs
 * @param {FreshPill} fresh
 */
function followStream(stream, msgs, fresh) {
  if (streamObs) streamObs.disconnect();
  stream.addEventListener('scroll', () => {
    stream.__stuck = atBottom(stream.scrollTop, stream.clientHeight, stream.scrollHeight);
    if (stream.__stuck) hideFresh(fresh);
  }, { passive: true });
  if (typeof ResizeObserver === 'undefined') { streamObs = null; return; }
  streamObs = new ResizeObserver(() => { if (stream.__stuck && stream.isConnected) stream.scrollTop = stream.scrollHeight; });
  streamObs.observe(msgs);
  streamObs.observe(stream);
}

/**
 * @param {HTMLElement|null} el
 * @param {boolean} [soft]
 */
function skipA(el, soft) {
  if (!el) return;
  const action = soft === false ? 'auto' : 'smooth';
  let p = el.parentElement;
  while (p && !(/(auto|scroll)/.test(getComputedStyle(p).overflowY) && p.scrollHeight > p.clientHeight)) p = p.parentElement;
  if (!p) { el.style.scrollMarginTop = '8px'; el.scrollIntoView({ block: 'start', behavior: action }); return; }
  if (p.classList.contains('thread-stream')) /** @type {Stream} */ (p).__stuck = false;
  p.scrollTo({ top: p.scrollTop + el.getBoundingClientRect().top - p.getBoundingClientRect().top - 8, behavior: action });
}

/**
 * A link to the open thread itself (`[[thread:N]]` written in it, clicked again or not): the
 * stream goes to its latest message, which is flashed briefly, on each click.
 */
addEventListener('odea:thread-reveal', () => {
  const f = trackingThread;
  if (!f) return;
  goAtBottom(f.stream, true);
  const last = /** @type {HTMLElement|undefined} */ ([...f.box.querySelectorAll('[data-mid]')].pop());
  if (!last) return;
  last.classList.remove('ancre');
  void last.offsetWidth;
  last.classList.add('ancre');
  setTimeout(() => last.classList.remove('ancre'), 2600);
});

/**
 * Flashes a message.
 * @param {HTMLElement} el
 */
function flash(el) {
  el.classList.add('ancre');
  setTimeout(() => el.classList.remove('ancre'), 2600);
}

/**
 * @param {HTMLElement} el
 * @param {boolean} [soft]
 */
function highlightAnchor(el, soft) {
  skipA(el, soft);
  el.classList.remove('ancre');
  void el.offsetWidth;
  flash(el);
}

/**
 * @param {HTMLElement} box the messages
 * @param {number|string} mid
 */
const messageCard = (box, mid) => /** @type {HTMLElement|null} */ (box.querySelector(`[data-mid="${mid}"]`));

/**
 * Jumps to message `anchor` inside an already-open thread `id`.
 * @param {number} id
 * @param {number} anchor
 */
export async function jumpToMessage(id, anchor) {
  const f = trackingThread;
  if (!f || f.id !== id) { loadThread(id); return; }
  let el = messageCard(f.box, anchor);
  const loadMoreBtn = f.box.querySelector(':scope > .load-more');
  const oldestLoadedId = oldestThreadMessageId(msgsById.values(), id);
  const action = sameThreadAnchorAction({ inDom: !!el, anchor, oldestLoadedId, hasMore: !!loadMoreBtn });
  if (action === 'scroll') {
    if (el) highlightAnchor(el, true);
    return;
  }
  if (action === 'load_earlier') {
    const found = await loadMessages({ id, last_message_id: oldestLoadedId }, f.box, oldestLoadedId, anchor, () => trackingThread !== f);
    if (trackingThread !== f) return;
    el = found ? messageCard(f.box, anchor) : null;
    if (el) {
      highlightAnchor(el, true);
      return;
    }
  }
  const note = h('div', { class: 'copy-notice refus', role: 'status', text: tp('fil.message_not_found') });
  document.body.appendChild(note);
  setTimeout(() => note.remove(), 3500);
}

// -- open-thread loading ------------------------------------------------------------------

const threadLoadingRace = createRaceTokens();

const { followQuestions, followThread } = createThreadLive({
  getTrackingThread: () => trackingThread,
  loadThread: (/** @type {number} */ id, /** @type {boolean} */ keep) => loadThread(id, keep),
  syncOpenThreadTags,
  syncUnread: (/** @type {readonly string[]|null|undefined} */ parts) => showUnreadThread($('#thread-main'), parts),
  goAtBottom,
  signalFresh,
  skipA,
});

export { followThread };

/**
 * The scroll positions to restore after a reread.
 * @param {HTMLElement} main
 * @param {HTMLElement|null} appScrolls
 * @returns {Position}
 */
function readPosition(main, appScrolls) {
  const streamOld = /** @type {Stream|null} */ ($('.thread-stream', main));
  const railOld = $('.thread-rail', main);
  return { app: appScrolls ? appScrolls.scrollTop : 0, main: main.scrollTop,
    stream: streamOld ? streamOld.scrollTop : 0, atBottom: !streamOld || streamOld.__stuck !== false,
    rail: railOld ? railOld.scrollTop : 0 };
}

/**
 * A thread answering under another number (merged): the address follows, and reloads.
 * @param {ThreadDetail} t
 * @param {number} id the number asked for
 * @returns {boolean} whether the address changed
 */
function followRenumbered(t, id) {
  if (!t || !t.id || Number(t.id) === Number(id)) return false;
  const prefix = `/threads/${id}`;
  const p = location.pathname;
  if (p !== prefix && !p.startsWith(prefix + '/')) return false;
  navigate(`/threads/${t.id}${p.slice(prefix.length)}${location.search}${location.hash}`, true);
  return true;
}

/**
 * The message stream of a sheet, with what sits under it: bubbles, permissions, secrets.
 * @param {HTMLElement} col
 * @param {number} id
 * @param {() => boolean} stale
 */
function buildStream(col, id, stale) {
  const stream = /** @type {Stream} */ (h('div', { class: 'thread-stream' }));
  const msgs = h('div', { class: 'messages' });
  stream.appendChild(msgs);
  const bubbles = h('div', { class: 'q-bubbles', 'aria-label': tp('fil.questions_aria') });
  const fresh = /** @type {FreshPill} */ (h('button', { class: 'stream-fresh', type: 'button', hidden: true,
    onclick: () => { hideFresh(fresh); goAtBottom(stream, true); } }, ic('bas'), h('span', { class: 'flux-neuf-t' })));
  stream.appendChild(fresh);
  col.appendChild(stream);
  col.appendChild(bubbles);
  const perms = threadPermissionsZone();
  col.appendChild(perms);
  readPermissionsThread(id).then((items) => { if (!stale()) setPermissionsThread(perms, items); });
  const secrets = threadSecretsZone();
  col.appendChild(secrets);
  readHumanSecretsThread(id).then((items) => { if (!stale()) setHumanSecretsThread(secrets, id, items); });
  return { stream, msgs, bubbles, fresh, perms, secrets };
}

/**
 * Scrolls a sheet just shown: to the anchor, to where the reader was, else to the bottom.
 * @param {Stream} stream
 * @param {HTMLElement} msgs
 * @param {number|string|null} anchor
 * @param {Position|null} tops
 */
function scrollShown(stream, msgs, anchor, tops) {
  if (tops && !tops.atBottom) { stream.__stuck = false; stream.scrollTop = tops.stream; }
  else if (!anchor) goAtBottom(stream);
  if (!anchor) return;
  const el = messageCard(msgs, anchor);
  if (el) {
    skipA(el, false);
    flash(el);
  } else {
    msgs.insertBefore(h('div', { class: 'faint msg-anchor-rat', role: 'status',
      text: tp('fil.message_not_found') }), msgs.firstChild);
    goAtBottom(stream);
  }
}

/**
 * The participants card again, now that the messages say which sessions wrote.
 * @param {RailElement} rail
 * @param {ThreadDetail} t
 */
function redrawPeople(rail, t) {
  const previousOne = $('.thread-people', rail);
  if (!previousOne) return;
  const codesInit = codesSessions(msgsById.values());
  const neuPeople = peopleCard(t, codesInit);
  neuPeople.dataset.sig = threadParticipantsSig(t, codesInit);
  previousOne.replaceWith(neuPeople);
}

/**
 * Draws the sheet off screen, loads its messages, then swaps it in.
 * @param {HTMLElement} main
 * @param {ThreadDetail} t
 * @param {number} id
 * @param {{keep: boolean, tops: Position|null, appScrolls: HTMLElement|null, stale: () => boolean}} load
 */
async function showThread(main, t, id, { keep, tops, appScrolls, stale }) {
  const sheet = document.createDocumentFragment();
  const col = h('div', { class: 'thread-col' });
  const { rail, veil } = emptyRail();
  sheet.append(col, rail, veil);
  const actions = headActions(t, id, col, rail);
  fillHead(col, t, rail, actions);
  fillRail(rail, t, actions);
  const human = iTakePart(t);
  const { stream, msgs, bubbles, fresh, perms, secrets } = buildStream(col, id, stale);
  const input = human && t.state === 'open'
    ? compose(t, { getTrackingThread: () => trackingThread, goAtBottom })
    : null;
  if (input) { col.appendChild(input); col.classList.add('written'); }
  col.classList.toggle('without-agent', threadWithoutAgent(t));
  const anchor = keep ? null : anchorFromHash(location.hash);
  recordParticipation(t.id, human, t.state === 'open');
  await loadMessages(t, msgs, null, anchor, stale, !!(tops && !tops.atBottom));
  if (stale()) return;
  trackingThread = { id, thread: t, col, box: msgs, stream, fresh, rail, access: actions.access,
    gateway: actions.gateway, perms, secrets, bubbles, after: t.last_message_id || 0,
    struct: threadStruct(t, iTakePart(t)) };
  markSeen(id, t.last_message_id || 0);
  const card = $(`.thread-item[data-id="${id}"] .nouveau`);
  if (card) card.remove();
  clear(main).appendChild(sheet);
  main.dataset.tid = String(id);
  main.classList.remove('chargement');
  renderMermaid();
  if (appScrolls) appScrolls.scrollTop = tops ? tops.app : 0;
  main.scrollTop = tops ? tops.main : 0;
  if (tops) rail.scrollTop = tops.rail;
  if (input) input.__adjust();
  followStream(stream, msgs, fresh);
  followQuestions(trackingThread);
  scrollShown(stream, msgs, anchor, tops);
  redrawPeople(rail, t);
  readListening();
}

/**
 * Loads thread `id` into the thread panel. `keep`: a reread of the thread on screen, which
 * keeps the reader's place.
 * @param {number} id
 * @param {boolean} [keep]
 */
export async function loadThread(id, keep) {
  const isStale = threadLoadingRace.nouveau(id);
  const stale = () => isStale(threadId);
  const main = $('#thread-main');
  $$('.thread-item').forEach((b) => b.classList.toggle('sel', b.dataset.id === String(id)));
  const same = !!keep && main.dataset.tid === String(id);
  const appScrolls = $('#app > main');
  const tops = same ? readPosition(main, appScrolls) : null;
  if (!main.firstChild) main.appendChild(h('div', { class: 'empty', text: tp('common.loading') }));
  if (!same) main.classList.add('chargement');
  /** @type {ThreadDetail} */
  let t;
  try {
    t = await api('GET', `/api/v3/threads/${id}`);
  } catch (e) {
    if (stale()) return;
    main.classList.remove('chargement');
    if (e.status !== 401) { delete main.dataset.tid; clear(main).append(backButton(), errorBox(e)); }
    return;
  }
  if (stale() || followRenumbered(t, id)) return;
  clearMsgsById();
  // Cast: the generated tints are wider than what the tint store declares it reads.
  clearTints(/** @type {Parameters<typeof clearTints>[0]} */ (/** @type {unknown} */ (t.tints)));
  trackingThread = null;
  await showThread(main, t, id, { keep: !!keep, tops, appScrolls, stale });
  if (stale()) return;
  showUnreadThread(main, t.unread);
}

/**
 * Names the parts of the thread that could not be read, in one line above the thread.
 * @param {HTMLElement} main
 * @param {readonly string[]|null|undefined} parts
 */
function showUnreadThread(main, parts) {
  const text = unreadSentence(parts);
  const line = /** @type {HTMLElement|null} */ (main.querySelector('.thread-unread'));
  if (line) {
    // rewritten only when the text changes: a screen reader must not hear it again
    if (line.textContent !== text) {
      if (text) line.textContent = text;
      else line.remove();
    }
    return;
  }
  if (text) main.prepend(h('div', { class: 'error-line thread-unread', role: 'status', text }));
}

// The stream's rereads of the open thread are rate-limited like the other views; the scopes
// waiting their turn are merged so none loses its routes. A user's action reads at once.
/** @type {import('../core/change-pure.js').ChangeScope|null} */
let waitingScope = null;
const threadGate = createRereadGate({ run: () => {
  const scope = waitingScope;
  waitingScope = null;
  return followThread(true, scope) || undefined;
} });

/** @returns {import('../core/session-values-pure.js').HeldSession[]} */
const heldParticipants = (/** @type {{thread: {participants?: import('../core/session-values-pure.js').HeldSession[]|null}}} */ f) => (
  f.thread.participants || []);

afterAction('fil', (/** @type {import('../core/change-pure.js').ChangeScope} */ scope) => {
  const shown = trackingThread
    ? new Set(heldParticipants(trackingThread).map((p) => Number(p.session_id))) : null;
  if (!concerns(scope, shown)) return;
  waitingScope = waitingScope ? mergeScopes(waitingScope, scope) : scope;
  threadGate.request(scope);
});

addEventListener('odea:values', (ev) => {
  const f = trackingThread;
  if (!f) return;
  const changed = applyThreadValues(heldParticipants(f), /** @type {CustomEvent} */ (ev).detail);
  const card = changed.length ? $('.thread-people', f.rail) : null;
  if (!card) return;
  for (const p of changed) updateParticipantGauge(card, p);
  // The next read compares with what is drawn now.
  card.dataset.sig = threadParticipantsSig(f.thread, codesSessions(msgsById.values()));
});

addEventListener('odea:masques', (ev) => {
  const { tid } = /** @type {CustomEvent} */ (ev).detail || {};
  if (tid && tid === threadId) loadThread(tid, true);
});
