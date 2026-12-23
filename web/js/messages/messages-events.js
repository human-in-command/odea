/*
 * Odea v2 — messages-events.js:
 * Odea system events rendered as centered pills (icon, merged sequences, document/deck
 * state pills, pending invite links, live event merging).
 *
 * Native ES module, no build tool; wired by messages.js.
 */

import { $$, api, clear, doSessionName, errorBox, h, timeDateWhen, when } from '../core/core.js';
import { thumbnail } from '../attachments/attachments.js';
import { isDeckLine } from '../decks/decks-pure.js';
import { indexThreadDocuments, isArchiveLine, isDepositLine, isPinLine, threadLineDocumentStatus,
  threadLineSign } from '../documents/documents-pure.js';
import { askedRendering, classifyEvent, eventRendering, isBlockLine, isDocumentRemarkLine,
  isPendingInviteForCurrentUser, mergeEvents, withdrawnQuestion } from '../events/events-pure.js';
import { payload } from '../events/events-shared-pure.js';
import { tp } from '../i18n/i18n-pure.js';
import { getCurrentUser } from '../shell/state.js';
import { delivery, receivedBy } from '../wakeups/wakeups-pure.js';

/** @typedef {import('../events/events-shared-pure.js').ThreadLine} ThreadLine */
/** @typedef {import('../../../tests/front/types/api.generated.js').UiHandoffNoteResponse} UiHandoffNoteResponse */
/** @typedef {import('../events/events-shared-pure.js').EventRendering} EventRendering */
/** @typedef {import('../events/events-pure.js').ThreadGroup} ThreadGroup */
/** @typedef {import('../events/events-pure.js').DocState} DocState */
/** @typedef {import('../events/events-pure.js').EventLevel} EventLevel */
/** @typedef {ReturnType<typeof indexThreadDocuments>} ThreadDocsIndex */

/**
 * A thread-document line as the pill signature reads it: its key, its archive date, its state,
 * its comment, its review, its blocks and its audience.
 * @typedef {{ cle?: string | null, archived_at?: string | null, state?: string | null,
 *   comment?: string | null, to_review?: number | string | null, blocks?: number | string | null,
 *   audience?: string | null, question?: string | null,
 *   human_state?: { state?: string | null, comment?: string | null } | null }} ThreadDocLineView
 */

/**
 * What the pills read and write: the loaded messages, the Markdown renderer, the message card
 * of a question re-drawn on a withdrawal, and the thread documents indexed for the pills.
 * @typedef {{
 *   getMsgsById: () => Map<number, ThreadLine>,
 *   renderText: (text: string) => Node[],
 *   renderMessageEl: (m: ThreadLine, byId: Map<number, ThreadLine>, group: null,
 *     withdrawal: { qui?: string | null, raison?: string | null } | null) => HTMLElement,
 *   state: { threadDocs: { tid: number | null, index: ThreadDocsIndex | null, sig: string } }
 * }} PillDeps
 */

export const NS_SVG = 'http://www.w3.org/2000/svg';


/**
 * The name of an author, readable: a human by their displayed name; a session by its role if
 * set, else its tool; the repository in small next to it.
 * The author is the server's object as the documents and decks screens pass it (typed `unknown`
 * there); `doSessionName` reads only the fields the server sends.
 * @param {unknown} a
 */
export function authorName(a) {
  // The author arrives typed unknown; doSessionName reads the author fields the server sends.
  return doSessionName(/** @type {Parameters<typeof doSessionName>[0]} */ (a));
}

/** @type {Record<string, string[]>} */
const EVENT_STROKES = {
  arrivee: ['M4 12h15', 'M13.5 6.5 19.5 12l-6 5.5'],
  sortie: ['M14.5 4.5V4A1.5 1.5 0 0 0 13 2.5H6.5A1.5 1.5 0 0 0 5 4v16a1.5 1.5 0 0 0 1.5 1.5H13a1.5 1.5 0 0 0 1.5-1.5V21',
    'M9.5 12h11', 'M17 8.5 20.5 12 17 15.5'],
  echec: ['M12 4 2.8 19.5h18.4z', 'M12 10v4.6', 'M12 17.4v.4'],
  document: ['M7 3.5h7l4 4v13H7z', 'M14 3.5V8h4', 'M10 12.5h5M10 16h5'],
  reveil: ['M12 6a7 7 0 1 1 0 14 7 7 0 0 1 0-14Z', 'M12 9.5V13l2.5 2M5 4 2.5 6.5M19 4l2.5 2.5'],
  fermeture: ['M12 3a9 9 0 1 1 0 18 9 9 0 0 1 0-18Z', 'M9.5 9.5l5 5M14.5 9.5l-5 5'],
  question: ['M12 3a9 9 0 1 1 0 18 9 9 0 0 1 0-18Z', 'M9.6 9.3a2.5 2.5 0 1 1 3.4 2.3c-.7.3-1 .8-1 1.6',
    'M12 16.6v.4'],
  mandat: ['M12 4v16M7 20h10M5 8h14M5 8l-2.5 6a3 3 0 0 0 5 0zM19 8l-2.5 6a3 3 0 0 0 5 0z'],
  secret: ['M5.5 11h13a1.5 1.5 0 0 1 1.5 1.5v7a1.5 1.5 0 0 1-1.5 1.5h-13A1.5 1.5 0 0 1 4 19.5v-7A1.5 1.5 0 0 1 5.5 11z',
    'M8 11V8a4 4 0 0 1 8 0v3'],
  fil: ['M6 21V3.5', 'M6 4.5h11.5l-3 4 3 4H6'],
  neutre: ['M12 3a9 9 0 1 1 0 18 9 9 0 0 1 0-18Z', 'M12 11v6M12 7.5v.5'],
};

/** @param {string} family */
function eventIcon(family) {
  const svg = document.createElementNS(NS_SVG, 'svg');
  for (const [k, v] of [['viewBox', '0 0 24 24'], ['width', '15'], ['height', '15'],
    ['aria-hidden', 'true'], ['class', 'msg-sys-svg']]) svg.setAttribute(k, v);
  for (const d of EVENT_STROKES[family] || EVENT_STROKES.neutre) {
    const p = document.createElementNS(NS_SVG, 'path');
    for (const [k, v] of [['d', d], ['fill', 'none'], ['stroke', 'currentColor'], ['stroke-width', '1.7'],
      ['stroke-linejoin', 'round'], ['stroke-linecap', 'round']]) p.setAttribute(k, v);
    svg.appendChild(p);
  }
  return svg;
}

/**
 * The signature of the thread documents: when it changes, the document pills are re-read.
 * @param {ThreadDocLineView[] | null | undefined} lines
 */
function threadDocsSignature(lines) {
  return (lines || []).map((l) => {
    const e = l && (l.state || (l.human_state && l.human_state.state) || '');
    const c = l && (l.comment || (l.human_state && l.human_state.comment) || '');
    return `${l.cle}:${l.question || ''}:${l.archived_at ? 1 : 0}:${e}:${c}:${l.to_review ?? ''}:${l.blocks ?? ''}:${l.audience || ''}`;
  }).join('|');
}

/**
 * The status key of a document pill: its rule, its file tracking, or its nature.
 * @param {DocState | null | undefined} docState
 */
function pillStatusKey(docState) {
  if (!docState) return 'actif';
  if (docState.regle) return `regle:${docState.libelle}:${docState.question || ''}`;
  if (docState.suiviFichiers) return 'discret:fichiers';
  if (docState.question) return `question:${docState.question}:${docState.nature || ''}`;
  return `actif:${docState.nature || ''}`;
}

/**
 * Does another loaded document event carry the files of the same document as `m`?
 * @param {PillDeps} deps
 * @param {ThreadLine} m
 */
function aLineFilesFor(deps, m) {
  const d = payload(m);
  if (!d || !d.deck || d.files) return false;
  for (const x of deps.getMsgsById().values()) {
    if (!x || x.id === m.id || x.thread_id !== m.thread_id || x.event !== 'document') continue;
    const xd = payload(x);
    if (!xd || !xd.files) continue;
    if (d.document_id != null && xd.document_id != null && Number(d.document_id) === Number(xd.document_id)) return true;
    if (d.title && xd.title && d.title === xd.title) return true;
  }
  return false;
}

/**
 * The status of the document an event line is about, with the file tracking of the thread.
 * @param {PillDeps} deps
 * @param {ThreadLine | null | undefined} m
 * @returns {DocState | null}
 */
function pillDocumentState(deps, m) {
  if (!m || m.event !== 'document') return null;
  const docs = deps.state.threadDocs;
  const base = (docs.tid === m.thread_id && docs.index)
    ? threadLineDocumentStatus(m, docs.index) : null;
  const tracking = aLineFilesFor(deps, m);
  if (!tracking) return base;
  return base ? { ...base, suiviFichiers: true } : { regle: false, suiviFichiers: true };
}

/**
 * The detail of a pill: the lines it merges, and for a handoff, its note loaded on demand.
 * @param {ThreadGroup} group
 * @param {(text: string) => Node[]} renderText
 */
function detailPanel(group, renderText) {
  const handoffMember = group.members.find((x) => payload(x).handoff?.handoff_id);
  const handoffId = handoffMember ? Number(payload(handoffMember).handoff?.handoff_id) : 0;
  let handoffNoteLoaded = false;
  const detail = h('div', { class: 'msg-sys-detail', hidden: true },
    group.members.map((x) => h('div', { class: 'msg-sys-detail-x', text: x.content })));
  const detailButton = h('button', { class: 'msg-sys-link', type: 'button',
    'aria-expanded': 'false', text: tp('msg.detail'),
    onclick: () => {
      detail.hidden = !detail.hidden;
      detailButton.setAttribute('aria-expanded', String(!detail.hidden));
      if (!detail.hidden && handoffId > 0 && !handoffNoteLoaded) {
        handoffNoteLoaded = true;
        const noteBox = h('div', { class: 'msg-sys-detail-note msg-body doc-body', text: tp('gs.loading_lower') });
        detail.appendChild(noteBox);
        /** @type {Promise<UiHandoffNoteResponse>} */
        const note = api('GET', `/api/v3/ui/handoffs/${handoffId}/handoff-note`);
        note.then((res) => {
          clear(noteBox);
          const noteText = (res && (res.body || res.handoff_note)) || '';
          noteBox.append(...(noteText
            ? renderText(noteText)
            : [h('span', { class: 'faint', text: tp('gs.note_not_yet') })]));
        }).catch((e) => {
          if (e.status !== 401) clear(noteBox).appendChild(errorBox(e));
        });
      }
    } });
  return { detail, detailButton };
}

/**
 * The line as the deck helpers read it. Their `event_data` declares `action` as text, which the
 * event payload also allows as a number (seen while typing): the deck helpers are not changed here.
 * @param {ThreadLine} m
 */
function deckView(m) {
  // ThreadLine and the deck ThreadMessage disagree on `action` (text vs number), so the cast goes through unknown.
  return /** @type {import('../decks/decks-merge-pure.js').ThreadMessage} */ (/** @type {unknown} */ (m));
}

/**
 * Does the line open a document or a deck (archive, pin, deck or deposit line)?
 * @param {ThreadLine} m
 */
function opensDocLine(m) {
  return isArchiveLine(m) || isPinLine(m) || isDeckLine(deckView(m)) || isDepositLine(m);
}

/**
 * The action of a pill: the link to a pending invite, the button that opens its document, or
 * the detail button.
 * @param {ThreadLine} m
 * @param {HTMLButtonElement} detailButton
 * @returns {HTMLElement}
 */
function pillLink(m, detailButton) {
  const opensDoc = opensDocLine(m);
  const opensBlock = isBlockLine(m);
  const opensRemark = isDocumentRemarkLine(m);
  const opensPendingInvite = m.event === 'invite_pending'
    && isPendingInviteForCurrentUser(m.event_data, getCurrentUser());
  if (opensPendingInvite) {
    return h('a', { class: 'msg-sys-link', href: '/for-you', text: tp('ev.open_pending_invite') });
  }
  if (opensDoc || opensBlock || opensRemark) {
    return h('button', { class: 'msg-sys-link', type: 'button',
      text: (opensBlock || opensRemark) ? tp('msg.see') : tp('msg.open'),
      title: (isDeckLine(deckView(m)) || opensBlock) ? tp('msg.open_deck') : tp('msg.open_doc'),
      onclick: () => window.dispatchEvent(new CustomEvent(
        (isDeckLine(deckView(m)) || opensRemark || opensBlock
          || ((isArchiveLine(m) || isPinLine(m)) && payload(m).deck))
          ? 'odea:travail' : 'odea:document',
        { detail: { tid: m.thread_id, message: m } })) });
  }
  return detailButton;
}

/**
 * The sign of a line (to read, to decide) and its round, from its level or its nature.
 * @param {ThreadLine} m
 * @param {EventLevel | null} level
 * @param {DocState | null} docState
 */
function eventSigns(m, level, docState) {
  const eventNature = (level && level.nature) || (payload(m).nature) || (docState && docState.nature) || null;
  const signDecide = eventNature
    ? eventNature !== 'read'
    : threadLineSign(m) === tp('msg.to_decide');
  const textSign = eventNature
    ? (eventNature === 'read' ? tp('msg.to_read') : tp('msg.to_decide'))
    : threadLineSign(m);
  const eventRound = (level && level.round) || (Number(payload(m).round) > 1 ? Number(payload(m).round) : null);
  const roundBadge = eventRound
    ? h('span', { class: 'doc-sign round', text: tp('docs.round_n', { n: eventRound }) })
    : null;
  return { signDecide, textSign, roundBadge };
}

/**
 * The thumbnails of the files an event carries: four at most, then the count of the others.
 * @param {ThreadLine} m
 * @param {unknown[] | null | undefined} attIds
 */
function thumbStripEl(m, attIds) {
  const ids = Array.isArray(attIds) ? attIds : [];
  if (!ids.length) return null;
  const shown = ids.slice(0, 4);
  const extra = ids.length - shown.length;
  const thumbs = shown.map((attId) => {
    const img = h('img', { class: 'msg-sys-thumb-img', alt: '', loading: 'lazy' });
    // Attachment ids arrive typed unknown; thumbnail takes the numeric id the server sends.
    thumbnail(m.thread_id, /** @type {number} */ (attId), 's').then((url) => { img.src = url; }).catch(() => { img.remove(); });
    return h('span', { class: 'msg-sys-thumb' }, img);
  });
  return h('span', { class: 'msg-sys-thumbs' },
    ...thumbs,
    extra > 0 ? h('span', { class: 'msg-sys-thumbs-more', text: `+${extra}` }) : null);
}

/**
 * A pill of an event that asks something: a call to action, with its sentence on two lines.
 * @param {{ m: ThreadLine, cls: string, marks: Record<string, string>, level: EventLevel,
 *   link: HTMLElement, detail: HTMLElement, time: HTMLElement, opensDoc: boolean,
 *   signs: ReturnType<typeof eventSigns> }} p
 */
function levelPillEl(p) {
  const { m, level, link, detail, signs } = p;
  link.className = 'msg-sys-cta';
  const clsC = `${p.cls} msg-sys-c niv-${level.niveau}`;
  const actionTime = level.niveau === 'action' && p.opensDoc
    ? h('span', { class: 'msg-sys-t', text: timeDateWhen(m.created_at) })
    : p.time;
  const line1 = h('span', { class: 'msg-sys-l1' },
    level.qui ? h('b', { class: 'msg-sys-who', text: level.qui }) : null,
    level.qui ? ' ' : null,
    level.action,
    p.opensDoc && !payload(m).feedback ? h('span', {
      class: `doc-sign ${signs.signDecide ? 'trancher' : 'lire'}`,
      text: signs.textSign }) : null,
    signs.roundBadge,
    actionTime);
  const line2 = level.sousTitre ? h('span', { class: 'msg-sys-l2', text: level.sousTitre }) : null;
  const thumbStrip = thumbStripEl(m, level.attachmentIds);
  return h('div', { class: clsC, dataset: p.marks, role: 'note' },
    h('span', { class: 'msg-sys-rang' },
      h('span', { class: 'msg-sys-pill pill-c' },
        h('span', { class: 'msg-sys-dot', 'aria-hidden': 'true' }),
        h('span', { class: 'msg-sys-stack' }, line1, line2, thumbStrip),
        link)),
    detail);
}

/**
 * A discreet pill: an icon, the sentence, its tags and the time, on one line.
 * @param {{ m: ThreadLine, cls: string, marks: Record<string, string>, r: EventRendering,
 *   icon: SVGSVGElement, textValue: HTMLElement, link: HTMLElement, detail: HTMLElement,
 *   detailButton: HTMLElement, time: HTMLElement, opensDoc: boolean, docState: DocState | null,
 *   roundBadge: HTMLElement | null }} p
 */
function discreetPillEl(p) {
  const { m, r, docState } = p;
  const threadSign = threadLineSign(m);
  const discreetSign = docState && docState.regle
    ? { cls: docState.classe, texte: docState.libelle }
    : { cls: threadSign === tp('msg.to_decide') ? 'trancher' : 'lire',
      texte: threadSign };
  return h('div', { class: p.cls, dataset: p.marks, role: 'note' },
    h('span', { class: 'msg-sys-rang' },
      h('span', { class: 'msg-sys-pill' },
        p.icon, p.textValue,
        r.libelle ? h('span', { class: 'doc-sign msg-sys-tag', text: r.libelle }) : null,
        p.opensDoc && !payload(m).feedback ? h('span', {
          class: `doc-sign ${discreetSign.cls}`,
          text: discreetSign.texte }) : null,
        p.roundBadge,
        receivedBy(m) ? h('span', { class: 'msg-sys-received', text: receivedBy(m), title: delivery(m) }) : null,
        p.link,
        payload(m).feedback && payload(m).detail ? p.detailButton : null,
        p.time)),
    p.detail);
}

/**
 * The pill of an event group (`{m, members, rendering}` of events-pure.js): icon, sentence
 * (the name that opens it in bold), links, time, on a line running to the edges.
 * @param {PillDeps} deps
 * @param {ThreadGroup} group
 * @returns {HTMLElement}
 */
function pillEl(deps, group) {
  const m = group.m;
  const docState = pillDocumentState(deps, m);
  // A pill is drawn for a line that has a rendering: a system line always does.
  const r = askedRendering(/** @type {EventRendering} */ (group.rendering || eventRendering(m)), m, docState);
  const cls = `msg-sys fam-${r.famille}` + (r.ton ? ` ton-${r.ton}` : '')
    + (m.event ? ` evt-${m.event}` : '');
  /** @type {Record<string, string>} */
  const marks = { mid: String(m.id), fus: group.members.map((x) => x.id).join(',') };
  const icon = h('span', { class: 'msg-sys-ic', 'aria-hidden': 'true' }, eventIcon(r.famille));
  const textValue = h('span', { class: 'msg-sys-x' },
    r.qui ? [h('b', { class: 'msg-sys-who', text: r.qui }),
      r.texte.startsWith(r.qui) ? r.texte.slice(r.qui.length) : null]
      : r.texte);
  const time = h('span', { class: 'msg-sys-t', text: when(m.created_at) });
  const { detail, detailButton } = detailPanel(group, deps.renderText);
  const link = pillLink(m, detailButton);
  const opensDoc = opensDocLine(m);
  if (m.event === 'document') {
    marks.docStatut = pillStatusKey(docState);
  }
  const effectiveMsg = r.mergedData ? { ...m, event_data: r.mergedData } : m;
  const level = classifyEvent(effectiveMsg, docState);
  const signs = eventSigns(m, level, docState);
  if (level) {
    return levelPillEl({ m, cls, marks, level, link, detail, time, opensDoc, signs });
  }
  return discreetPillEl({ m, cls, marks, r, icon, textValue, link, detail, detailButton, time,
    opensDoc, docState, roundBadge: signs.roundBadge });
}

/**
 * Re-reads the document pills of a thread when its documents change.
 * @param {PillDeps} deps
 * @param {number} tid
 * @param {ThreadDocLineView[] | null | undefined} lines
 */
function refreshPillsDocuments(deps, tid, lines) {
  const sig = threadDocsSignature(lines);
  if (deps.state.threadDocs.tid === tid && deps.state.threadDocs.sig === sig) return;
  deps.state.threadDocs = { tid, index: indexThreadDocuments(lines), sig };
  const msgsById = deps.getMsgsById();
  for (const el of $$('.messages .msg-sys.evt-document')) {
    const mid = Number(el.dataset.mid);
    const m = msgsById.get(mid);
    if (!m || m.thread_id !== tid) continue;
    const status = pillStatusKey(pillDocumentState(deps, m));
    if ((el.dataset.docStatut || '') === status) continue;
    const fusIds = el.dataset.fus ? el.dataset.fus.split(',').map(Number) : [mid];
    const members = fusIds.map((/** @type {number} */ id) => msgsById.get(id)).filter(Boolean);
    const group = members.length > 1 ? mergeEvents(members)[0] : { m, members: [m], rendering: eventRendering(m) };
    el.replaceWith(pillEl(deps, group));
  }
}

/**
 * A withdrawn request reduces the card it targets: the card is redrawn with who withdrew it.
 * Returns the new card, or null when the line does not target a card in the box.
 * @param {PillDeps} deps
 * @param {HTMLElement} box
 * @param {ThreadLine} m
 * @returns {HTMLElement | null}
 */
function withdrawalCardEl(deps, box, m) {
  const msgsById = deps.getMsgsById();
  const aimed = payload(m).request_id;
  let question = aimed != null ? msgsById.get(Number(aimed)) : null;
  if (!question) return null;
  question = withdrawnQuestion(question, m);
  msgsById.set(question.id, question);
  const card = box.querySelector(`[data-mid="${aimed}"]`);
  if (!card || !(card.matches('.msg.retiree') || card.matches('.msg.request'))) return null;
  const g = mergeEvents([question, m])[0];
  const el = deps.renderMessageEl(question, msgsById, null,
    { qui: g.rendering && g.rendering.quiRetire, raison: g.rendering && g.rendering.raison });
  card.replaceWith(el);
  return el;
}

/**
 * The pill of an event that just arrived (the thread heartbeat): it joins the pill above
 * when together they make a single thing; a withdrawn request reduces the card it targets.
 * @param {PillDeps} deps
 * @param {HTMLElement} box
 * @param {ThreadLine} m
 * @returns {HTMLElement}
 */
function addEvent(deps, box, m) {
  if (m.event === 'request_withdrawn') {
    const el = withdrawalCardEl(deps, box, m);
    if (el) return el;
  }
  const msgsById = deps.getMsgsById();
  // lastElementChild is typed Element; dataset is read, which only HTMLElement has.
  const last = /** @type {HTMLElement | null} */ (box.lastElementChild);
  const ids = last && last.matches('.msg-sys') && last.dataset.fus
    ? last.dataset.fus.split(',').map(Number) : null;
  const members = ids && ids.every((id) => msgsById.get(id))
    // every() above checked that each id is in msgsById; the callback does not carry that narrowing.
    ? ids.map((id) => /** @type {ThreadLine} */ (msgsById.get(id))) : null;
  if (members && last) {
    const groups = mergeEvents([...members, m]);
    const only = groups.length === 1 ? groups[0] : null;
    if (only && only.rendering) {
      const el = pillEl(deps, only);
      last.replaceWith(el);
      return el;
    }
  }
  const el = pillEl(deps, { m, members: [m], rendering: eventRendering(m) });
  box.appendChild(el);
  return el;
}

/**
 * Builds the event-pill and thread-document-status helpers bound to a `messages.js` instance.
 * @param {Omit<PillDeps, 'state'>} deps
 */
export function createEventPills({ getMsgsById, renderText, renderMessageEl }) {
  /** @type {PillDeps} */
  const pillDeps = {
    getMsgsById, renderText, renderMessageEl,
    state: { threadDocs: { tid: null, index: null, sig: '' } },
  };
  return {
    /** @param {ThreadGroup} group */
    pillEl: (group) => pillEl(pillDeps, group),
    /** @param {HTMLElement} box @param {ThreadLine} m */
    addEvent: (box, m) => addEvent(pillDeps, box, m),
    /** @param {ThreadLine} m */
    pillDocumentState: (m) => pillDocumentState(pillDeps, m),
    /** @param {number} tid @param {ThreadDocLineView[]} lines */
    refreshPillsDocuments: (tid, lines) => refreshPillsDocuments(pillDeps, tid, lines),
    resetThreadDocs() {
      pillDeps.state.threadDocs = { tid: null, index: null, sig: '' };
    },
  };
}
