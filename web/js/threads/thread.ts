
import { $, $$, afterAction, api, clear, clearTints, errorBox, h, ifText, repaintSessionTints,
  navigate } from '../core/core.ts';
import { createRereadGate, mergeScopes } from '../core/change-pure.ts';
import { createRaceTokens, errorStatus } from '../core/core-pure.ts';
import { unreadSentence } from '../core/unread-pure.ts';
import { applyThreadValues, concerns } from '../core/session-values-pure.ts';
import { anchorFromHash, oldestThreadMessageId, sameThreadAnchorAction } from '../core/anchor-pure.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { COLOR_EVENT } from '../projects/project-catalog.ts';
import { clearMsgsById, expandEventMid, loadMessages, msgsById, recordParticipation, renderMermaid } from '../messages/messages.ts';
import { atBottom, newOnesLabel } from './one-to-one-thread-pure.ts';
import { peopleCard, readListening, updateParticipantGauge } from '../participants/participants.ts';
import { readHumanSecretsThread, setHumanSecretsThread, threadSecretsZone } from '../messages/secret.ts';
import { current, threadId } from '../shell/state.ts';
import { setAgreementsThread, threadAgreementsZone } from './thread-agreements.ts';
import { readPermissionsThread, setPermissionsThread, threadPermissionsZone } from './thread-permission.ts';
import { compose } from './thread-composer.ts';
import { reclaimUnsent } from './thread-send.ts';
import { emptyRail, fillHead, fillRail, headActions } from './thread-head.ts';
import { refreshThreadStepsLang } from './thread-steps.ts';
import { createThreadLive } from './thread-live.ts';
import { backButton } from './thread-panels.ts';
import { holdSigns } from '../structures/structure-sign.ts';
import {
  accessPill,
  foldedSection,
  saveFold,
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
} from './thread-prefs.ts';
import { codesSessions, threadParticipantsLayoutSig, threadParticipantsSig, threadStruct } from './thread-sheet-pure.ts';

export type ThreadDetail = import('./thread-prefs.ts').ThreadDetail;
export type RailElement = import('./thread-prefs.ts').RailElement;
export type TrackedThread = import('./thread-prefs.ts').TrackedThread;
export type Stream = TrackedThread['stream'];
export type FreshPill = TrackedThread['fresh'];
export type ComposerZone = import('./thread-composer.ts').ComposerZone;
export type Position = {app: number, main: number, stream: number, atBottom: boolean, rail: number};

export {
  accessPill,
  foldedSection,
  saveFold,
  isTracking,
  iTakePart,
  keepThread,
  markRead,
  newPill,
  pin,
  scopePill,
  sectionHeader,
  setHuman,
  threadDraft,
  threadWithoutAgent,
  tracked,
  unreadThread,
  waitingLine,
};

let trackingThread: TrackedThread|null = null;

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
addEventListener('odea:lang', () => {
  if (trackingThread) {
    refreshThreadStepsLang($('.th-steps', trackingThread.col));
    setAgreementsThread(trackingThread.agreements, trackingThread.id);
  }
});
window.addEventListener('odea:pourtoi', () => {
  if (trackingThread && current === 'threads' && threadId === trackingThread.id) {
    setAgreementsThread(trackingThread.agreements, trackingThread.id);
  }
});

let streamObs: ResizeObserver|null = null;

function goAtBottom(stream: Stream, soft?: boolean) {
  stream.__stuck = true;
  stream.scrollTo({ top: stream.scrollHeight, behavior: soft ? 'smooth' : 'auto' });
}

function signalFresh(fresh: FreshPill, k: number) {
  fresh.__n = (fresh.__n || 0) + k;
  ifText($('.flux-neuf-t', fresh), newOnesLabel(fresh.__n));
  fresh.hidden = false;
}

function hideFresh(fresh: FreshPill) { fresh.__n = 0; fresh.hidden = true; }

function followStream(stream: Stream, msgs: HTMLElement, fresh: FreshPill) {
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

function skipA(el: HTMLElement|null, soft?: boolean) {
  if (!el) return;
  const action = soft === false ? 'auto' : 'smooth';
  let p = el.parentElement;
  while (p && !(/(auto|scroll)/.test(getComputedStyle(p).overflowY) && p.scrollHeight > p.clientHeight)) p = p.parentElement;
  if (!p) { el.style.scrollMarginTop = '8px'; el.scrollIntoView({ block: 'start', behavior: action }); return; }
  if (p.classList.contains('thread-stream')) (p as Stream).__stuck = false;
  p.scrollTo({ top: p.scrollTop + el.getBoundingClientRect().top - p.getBoundingClientRect().top - 8, behavior: action });
}

addEventListener('odea:thread-reveal', () => {
  const f = trackingThread;
  if (!f) return;
  goAtBottom(f.stream, true);
  const last = ([...f.box.querySelectorAll(':scope > [data-mid]')].pop() as HTMLElement|undefined);
  if (!last) return;
  last.classList.remove('ancre');
  void last.offsetWidth;
  last.classList.add('ancre');
  setTimeout(() => last.classList.remove('ancre'), 2600);
});

function flash(el: HTMLElement) {
  el.classList.add('ancre');
  setTimeout(() => el.classList.remove('ancre'), 2600);
}

function openQuietAncestor(el: HTMLElement): HTMLElement {
  const sys = (el.closest('.msg-sys-quiet') as HTMLElement | null);
  if (!sys) return el;
  const btn = (sys.querySelector('.msg-sys-quiet-btn') as HTMLButtonElement | null);
  const list = (sys.querySelector('.msg-sys-quiet-list') as HTMLElement | null);
  if (list && list.hidden) {
    list.hidden = false;
    if (btn) btn.setAttribute('aria-expanded', 'true');
  }
  const fus = sys.dataset.fus ? sys.dataset.fus.split(',').map(Number) : [];
  for (const id of fus) {
    if (Number.isFinite(id) && id > 0) expandEventMid(id);
  }
  const mid = Number(el.dataset.mid || sys.dataset.mid);
  if (Number.isFinite(mid) && mid > 0) expandEventMid(mid);
  return (el.closest('.msg-sys-quiet-row') as HTMLElement | null) || el;
}

function highlightAnchor(el: HTMLElement, soft?: boolean) {
  const target = openQuietAncestor(el);
  skipA(target, soft);
  target.classList.remove('ancre');
  void target.offsetWidth;
  flash(target);
}

const messageCard = (box: HTMLElement, mid: number|string) => (box.querySelector(`[data-mid="${mid}"]`) as HTMLElement|null);

export async function jumpToMessage(id: number, anchor: number) {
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

const threadLoadingRace = createRaceTokens();

const { followQuestions, followThread } = createThreadLive({
  getTrackingThread: () => trackingThread,
  loadThread: (id: number, keep?: boolean) => loadThread(id, keep),
  syncOpenThreadTags,
  syncUnread: (parts: readonly string[]|null|undefined) => showUnreadThread($('#thread-main'), parts),
  goAtBottom,
  signalFresh,
  skipA,
});

export { followThread };

function readPosition(main: HTMLElement, appScrolls: HTMLElement|null): Position {
  const streamOld = ($('.thread-stream', main) as Stream|null);
  const railOld = $('.thread-rail', main);
  return { app: appScrolls ? appScrolls.scrollTop : 0, main: main.scrollTop,
    stream: streamOld ? streamOld.scrollTop : 0, atBottom: !streamOld || streamOld.__stuck !== false,
    rail: railOld ? railOld.scrollTop : 0 };
}

function followRenumbered(t: ThreadDetail, id: number): boolean {
  if (!t || !t.id || Number(t.id) === Number(id)) return false;
  const prefix = `/threads/${id}`;
  const p = location.pathname;
  if (p !== prefix && !p.startsWith(prefix + '/')) return false;
  navigate(`/threads/${t.id}${p.slice(prefix.length)}${location.search}${location.hash}`, true);
  return true;
}

function buildStream(col: HTMLElement, id: number, stale: () => boolean) {
  const stream = (h('div', { class: 'thread-stream' }) as Stream);
  const msgs = h('div', { class: 'messages' });
  stream.appendChild(msgs);
  const bubbles = h('div', { class: 'q-bubbles', 'aria-label': tp('fil.questions_aria') });
  const fresh = (h('button', { class: 'stream-fresh', type: 'button', hidden: true,
    onclick: () => { hideFresh(fresh); goAtBottom(stream, true); } }, ic('bas'), h('span', { class: 'flux-neuf-t' })) as FreshPill);
  stream.appendChild(fresh);
  col.appendChild(stream);
  col.appendChild(bubbles);
  const perms = threadPermissionsZone();
  col.appendChild(perms);
  readPermissionsThread(id).then((items) => { if (!stale()) setPermissionsThread(perms, items); });
  const agreements = threadAgreementsZone();
  col.appendChild(agreements);
  setAgreementsThread(agreements, id);
  const secrets = threadSecretsZone();
  col.appendChild(secrets);
  readHumanSecretsThread(id).then((items) => { if (!stale()) setHumanSecretsThread(secrets, id, items); });
  return { stream, msgs, bubbles, fresh, perms, agreements, secrets };
}

function scrollShown(stream: Stream, msgs: HTMLElement, anchor: number|string|null, tops: Position|null) {
  if (tops && !tops.atBottom) { stream.__stuck = false; stream.scrollTop = tops.stream; }
  else if (!anchor) goAtBottom(stream);
  if (!anchor) return;
  const el = messageCard(msgs, anchor);
  if (el) {
    const target = openQuietAncestor(el);
    skipA(target, false);
    flash(target);
  } else {
    msgs.insertBefore(h('div', { class: 'faint msg-anchor-rat', role: 'status',
      text: tp('fil.message_not_found') }), msgs.firstChild);
    goAtBottom(stream);
  }
}

function mountPeopleCard(rail: RailElement, t: ThreadDetail) {
  const placeholder = $('.thread-people', rail);
  if (!placeholder) return;
  const codesInit = codesSessions(msgsById.values());
  const neuPeople = peopleCard(t, codesInit);
  neuPeople.dataset.sig = threadParticipantsSig(t, codesInit);
  neuPeople.dataset.layoutSig = threadParticipantsLayoutSig(t, codesInit);
  placeholder.replaceWith(neuPeople);
}

async function showThread(main: HTMLElement, t: ThreadDetail, id: number, { keep, tops, appScrolls, stale }: {keep: boolean, tops: Position|null, appScrolls: HTMLElement|null, stale: () => boolean}) {
  holdSigns(t);
  const sheet = document.createDocumentFragment();
  const col = h('div', { class: 'thread-col' });
  const { rail, veil } = emptyRail();
  sheet.append(col, rail, veil);
  const actions = headActions(t, id, col, rail);
  fillHead(col, t, rail, actions);
  fillRail(rail, t, actions);
  const human = iTakePart(t);
  const { stream, msgs, bubbles, fresh, perms, agreements, secrets } = buildStream(col, id, stale);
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
    gateway: actions.gateway, perms, agreements, secrets, bubbles, after: t.last_message_id || 0,
    struct: threadStruct(t, iTakePart(t)) };
  markSeen(id, t.last_message_id || 0);
  const card = $(`.thread-item[data-id="${id}"] .nouveau`);
  if (card) card.remove();
  mountPeopleCard(rail, t);
  clear(main).appendChild(sheet);
  main.dataset.tid = String(id);
  main.classList.remove('chargement');
  renderMermaid();
  if (appScrolls) appScrolls.scrollTop = tops ? tops.app : 0;
  main.scrollTop = tops ? tops.main : 0;
  if (tops) rail.scrollTop = tops.rail;
  if (input) {
    input.__adjust();
    reclaimUnsent(t.id, input);
  }
  followStream(stream, msgs, fresh);
  followQuestions(trackingThread);
  scrollShown(stream, msgs, anchor, tops);
  readListening();
}

export async function loadThread(id: number, keep?: boolean) {
  const isStale = threadLoadingRace.nouveau(id);
  const stale = () => isStale(threadId);
  const main = $('#thread-main');
  $$('.thread-item').forEach((b) => b.classList.toggle('sel', b.dataset.id === String(id)));
  const same = !!keep && main.dataset.tid === String(id);
  const appScrolls = $('#app > main');
  const tops = same ? readPosition(main, appScrolls) : null;
  if (!main.firstChild) main.appendChild(h('div', { class: 'empty', text: tp('common.loading') }));
  if (!same) main.classList.add('chargement');
  let t: ThreadDetail;
  try {
    t = await api('GET', `/api/v3/threads/${id}`);
  } catch (e) {
    if (stale()) return;
    main.classList.remove('chargement');
    if (errorStatus(e) !== 401) { delete main.dataset.tid; clear(main).append(backButton(), errorBox(e)); }
    return;
  }
  if (stale() || followRenumbered(t, id)) return;
  clearMsgsById(same);
  // Generated tints are wider than what clearTints declares.
  clearTints(((t.tints as unknown) as Parameters<typeof clearTints>[0]));
  trackingThread = null;
  await showThread(main, t, id, { keep: !!keep, tops, appScrolls, stale });
  if (stale()) return;
  showUnreadThread(main, t.unread);
}

function showUnreadThread(main: HTMLElement, parts: readonly string[]|null|undefined) {
  const text = unreadSentence(parts);
  const line = (main.querySelector('.thread-unread') as HTMLElement|null);
  if (line) {
    // Rewrite only when text changes so screen readers do not re-announce it.
    if (line.textContent !== text) {
      if (text) line.textContent = text;
      else line.remove();
    }
    return;
  }
  if (text) main.prepend(h('div', { class: 'error-line thread-unread', role: 'status', text }));
}

let waitingScope: import('../core/change-pure.ts').ChangeScope|null = null;
const threadGate = createRereadGate({
  run: () => {
    const scope = waitingScope;
    waitingScope = null;
    return followThread(true, scope) || undefined;
  },
  // A hidden tab cannot follow its thread: keep the scope for the return to the tab (#2544).
  deferred: () => document.hidden,
  // A new message on the open thread is shown at once, not after the storm gap (#2544).
  isUrgent: (scope) => Boolean(scope && (scope.newMessage || scope.receiptUpdated || (scope.messageIds && scope.messageIds.length))),
});

const heldParticipants = (f: {thread: {participants?: import('../core/session-values-pure.ts').HeldSession[]|null}}): import('../core/session-values-pure.ts').HeldSession[] => (
  f.thread.participants || []);

afterAction('fil', (scope: import('../core/change-pure.ts').ChangeScope) => {
  const shown = trackingThread
    ? new Set(heldParticipants(trackingThread).map((p) => Number(p.session_id))) : null;
  if (!concerns(scope, shown)) return;
  waitingScope = waitingScope ? mergeScopes(waitingScope, scope) : scope;
  threadGate.request(scope);
});

addEventListener('odea:values', (ev) => {
  const f = trackingThread;
  if (!f) return;
  const changed = applyThreadValues(heldParticipants(f), (ev as CustomEvent).detail);
  const card = changed.length ? $('.thread-people', f.rail) : null;
  if (!card) return;
  for (const p of changed) updateParticipantGauge(card, p);
  const codes = codesSessions(msgsById.values());
  card.dataset.sig = threadParticipantsSig(f.thread, codes);
  card.dataset.layoutSig = threadParticipantsLayoutSig(f.thread, codes);
});

addEventListener(COLOR_EVENT, async () => {
  const f = trackingThread;
  if (!f) return;
  const t: ThreadDetail|null = await api('GET', `/api/v3/threads/${f.id}`).catch(() => null);
  if (!t || trackingThread !== f) return;
  clearTints(((t.tints as unknown) as Parameters<typeof clearTints>[0]));
  repaintSessionTints();
});

addEventListener('odea:masques', (ev) => {
  const { tid } = (ev as CustomEvent).detail || {};
  if (tid && tid === threadId) loadThread(tid, true);
});
