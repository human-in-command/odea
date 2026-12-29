
import { $$, api, clear, doSessionName, errorBox, h, timeDateWhen, when } from '../core/core.ts';
import { thumbnail } from '../attachments/attachments.ts';
import { isDeckLine } from '../decks/decks-pure.ts';
import { indexThreadDocuments, isArchiveLine, isDepositLine, isPinLine, threadDocSignature,
  threadLineDocumentStatus, threadLineSign } from '../documents/documents-pure.ts';
import { classifyEvent, eventRendering, isBlockLine, isDocumentRemarkLine,
  isPendingInviteForCurrentUser, mergeEvents, withdrawnQuestion } from '../events/events-pure.ts';
import { groupEventSeries, seriesSummaryText } from '../events/events-series-pure.ts';
import { payload } from '../events/events-shared-pure.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { messageRenderSig } from './message-diff-pure.ts';
import { getCurrentUser } from '../shell/state.ts';

export type ThreadLine = import('../events/events-shared-pure.ts').ThreadLine;
export type UiHandoffNoteResponse = import('../../../tests/front/types/api.generated.js').UiHandoffNoteResponse;
export type EventRendering = import('../events/events-shared-pure.ts').EventRendering;
export type ThreadGroup = import('../events/events-pure.ts').ThreadGroup;
export type DocState = import('../events/events-pure.ts').DocState;
export type EventLevel = import('../events/events-pure.ts').EventLevel;
export type QuietSeries = import('../events/events-series-pure.ts').QuietSeries;
export type QuietEntry = import('../events/events-series-pure.ts').QuietEntry;
export type ThreadDocsIndex = ReturnType<typeof indexThreadDocuments>;

export type ThreadDocLineView = { key?: string | null, archived_at?: string | null, state?: string | null,
  comment?: string | null, to_review?: number | string | null, blocks?: number | string | null,
  audience?: string | null, question?: string | null,
  human_state?: { state?: string | null, comment?: string | null } | null,
  reader?: unknown, answered?: boolean | null };

export type PillDeps = {
  getMsgsById: () => Map<number, ThreadLine>,
  renderText: (text: string) => Node[],
  renderMessageEl: (m: ThreadLine, byId: Map<number, ThreadLine>, group: null,
    withdrawal: { qui?: string | null, raison?: string | null } | null) => HTMLElement,
  state: { threadDocs: { tid: number | null, index: ThreadDocsIndex | null, sig: string }, expandedMids: Set<number> }
};

export const NS_SVG = 'http://www.w3.org/2000/svg';

export function authorName(a: unknown) {
  return doSessionName((a as Parameters<typeof doSessionName>[0]));
}

const EVENT_STROKES: Record<string, string[]> = {
  arrivee: ['M4 12h15', 'M13.5 6.5 19.5 12l-6 5.5'],
  sortie: ['M14.5 4.5V4A1.5 1.5 0 0 0 13 2.5H6.5A1.5 1.5 0 0 0 5 4v16a1.5 1.5 0 0 0 1.5 1.5H13a1.5 1.5 0 0 0 1.5-1.5V21',
    'M9.5 12h11', 'M17 8.5 20.5 12 17 15.5'],
  echec: ['M12 4 2.8 19.5h18.4z', 'M12 10v4.6', 'M12 17.4v.4'],
  document: ['M7 3.5h7l4 4v13H7z', 'M14 3.5V8h4', 'M10 12.5h5M10 16h5'],
  feedback: ['M5.5 4.5h13a1 1 0 0 1 1 1v9a1 1 0 0 1-1 1H10l-4 3.5V15.5h-.5a1 1 0 0 1-1-1v-9a1 1 0 0 1 1-1z'],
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

function eventIcon(family: string) {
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

function threadDocsSignature(lines: ThreadDocLineView[] | null | undefined) {
  return (lines || []).map((l) => `${l.key}:${threadDocSignature(l)}`).join('|');
}

function pillStatusKey(docState: DocState | null | undefined) {
  if (!docState) return 'actif';
  if (docState.settled) return `regle:${docState.label}`;
  if (docState.filesFollowed) return 'discret:fichiers';
  return `actif:${docState.nature || ''}:${docState.label || ''}`;
}

function aLineFilesFor(deps: PillDeps, m: ThreadLine) {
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

function pillDocumentState(deps: PillDeps, m: ThreadLine | null | undefined): DocState | null {
  if (!m || m.event !== 'document') return null;
  const docs = deps.state.threadDocs;
  const base = (docs.tid === m.thread_id && docs.index)
    ? threadLineDocumentStatus(m, docs.index) : null;
  const tracking = aLineFilesFor(deps, m);
  if (!tracking) return base;
  return base ? { ...base, filesFollowed: true } : { settled: false, filesFollowed: true };
}

function detailPanel(group: ThreadGroup, renderText: (text: string) => Node[]) {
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
        const note: Promise<UiHandoffNoteResponse> = api('GET', `/api/v3/ui/handoffs/${handoffId}/handoff-note`);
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

function deckView(m: ThreadLine) {
  // ThreadLine and deck ThreadMessage disagree on action type (string vs number).
  return ((m as unknown) as import('../decks/decks-merge-pure.ts').ThreadMessage);
}

function opensDocLine(m: ThreadLine) {
  return isArchiveLine(m) || isPinLine(m) || isDeckLine(deckView(m)) || isDepositLine(m);
}

function pillLink(m: ThreadLine, detailButton: HTMLButtonElement): HTMLElement {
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

function eventSigns(m: ThreadLine, level: EventLevel | null, docState: DocState | null) {
  const eventNature = (level && level.nature) || (payload(m).nature) || (docState && docState.nature) || null;
  const said = docState && docState.label;
  const signDecide = eventNature
    ? eventNature !== 'read'
    : threadLineSign(m) === tp('msg.to_decide');
  const textSign = said || (eventNature
    ? (eventNature === 'read' ? tp('msg.to_read') : tp('msg.to_decide'))
    : threadLineSign(m));
  const eventRound = (level && level.round) || (Number(payload(m).round) > 1 ? Number(payload(m).round) : null);
  const roundBadge = eventRound
    ? h('span', { class: 'doc-sign round', text: tp('docs.round_n', { n: eventRound }) })
    : null;
  return { signDecide, textSign, roundBadge };
}

function thumbStripEl(m: ThreadLine, attIds: unknown[] | null | undefined) {
  const ids = Array.isArray(attIds) ? attIds : [];
  if (!ids.length) return null;
  const shown = ids.slice(0, 4);
  const extra = ids.length - shown.length;
  const thumbs = shown.map((attId) => {
    const img = h('img', { class: 'msg-sys-thumb-img', alt: '', loading: 'lazy' });
    thumbnail(m.thread_id, (attId as number), 's').then((url) => { img.src = url; }).catch(() => { img.remove(); });
    return h('span', { class: 'msg-sys-thumb' }, img);
  });
  return h('span', { class: 'msg-sys-thumbs' },
    ...thumbs,
    extra > 0 ? h('span', { class: 'msg-sys-thumbs-more', text: `+${extra}` }) : null);
}

function levelPillEl(p: { m: ThreadLine, cls: string, marks: Record<string, string>, level: EventLevel,
  link: HTMLElement, detail: HTMLElement, time: HTMLElement, opensDoc: boolean,
  signs: ReturnType<typeof eventSigns> }) {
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
  const line2 = level.subtitle ? h('span', { class: 'msg-sys-l2', text: level.subtitle }) : null;
  const thumbStrip = thumbStripEl(m, level.attachmentIds);
  return h('div', { class: clsC, dataset: p.marks, role: 'note' },
    h('span', { class: 'msg-sys-rang' },
      h('span', { class: 'msg-sys-pill pill-c' },
        h('span', { class: 'msg-sys-dot', 'aria-hidden': 'true' }),
        h('span', { class: 'msg-sys-stack' }, line1, line2, thumbStrip),
        link)),
    detail);
}

function eventTextEl(r: EventRendering): HTMLElement {
  return h('span', { class: 'msg-sys-x' },
    r.qui ? [h('b', { class: 'msg-sys-who', text: r.qui }),
      r.texte.startsWith(r.qui) ? r.texte.slice(r.qui.length) : null]
      : r.texte);
}

function discreetSignSpec(m: ThreadLine, docState: DocState | null) {
  const threadSign = threadLineSign(m);
  return docState && docState.label
    ? { cls: docState.classe, text: docState.label }
    : { cls: threadSign === tp('msg.to_decide') ? 'trancher' : 'lire', text: threadSign };
}

function tagBadgeEl(r: EventRendering): HTMLElement | null {
  return r.libelle ? h('span', { class: 'doc-sign msg-sys-tag', text: r.libelle }) : null;
}

function discreetPillEl(p: { m: ThreadLine, cls: string, marks: Record<string, string>, r: EventRendering,
  icon: SVGSVGElement, textValue: HTMLElement, link: HTMLElement, detail: HTMLElement,
  detailButton: HTMLElement, time: HTMLElement, opensDoc: boolean, docState: DocState | null,
  roundBadge: HTMLElement | null }) {
  const { m, r, docState } = p;
  const discreetSign = discreetSignSpec(m, docState);
  return h('div', { class: p.cls, dataset: p.marks, role: 'note' },
    h('span', { class: 'msg-sys-rang' },
      h('span', { class: 'msg-sys-pill' },
        p.icon, p.textValue,
        tagBadgeEl(r),
        p.opensDoc && !payload(m).feedback ? h('span', {
          class: `doc-sign ${discreetSign.cls}`,
          text: discreetSign.text }) : null,
        p.roundBadge,
        p.link,
        payload(m).feedback && payload(m).detail ? p.detailButton : null,
        p.time)),
    p.detail);
}

function pillEl(deps: PillDeps, group: ThreadGroup): HTMLElement {
  const m = group.m;
  const docState = pillDocumentState(deps, m);
  const r = (group.rendering || eventRendering(m) as EventRendering);
  const cls = `msg-sys fam-${r.famille}` + (r.ton ? ` ton-${r.ton}` : '')
    + (m.event ? ` evt-${m.event}` : '');
  const marks: Record<string, string> = {
    mid: String(m.id),
    fus: group.members.map((x) => x.id).join(','),
    renderSig: messageRenderSig(m),
  };
  const icon = h('span', { class: 'msg-sys-ic', 'aria-hidden': 'true' }, eventIcon(r.famille));
  const textValue = eventTextEl(r);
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

function quietRowEl(deps: PillDeps, entry: QuietEntry): HTMLElement {
  const m = entry.msg;
  const r = entry.rendering;
  const docState = entry.docState;
  const icon = h('span', { class: 'msg-sys-ic', 'aria-hidden': 'true' }, eventIcon(entry.iconKind));
  const textValue = eventTextEl(r);
  const time = h('span', { class: 'msg-sys-t', text: when(m.created_at) });
  const { detail, detailButton } = detailPanel(entry.group, deps.renderText);
  const link = pillLink(m, detailButton);
  const opensDoc = opensDocLine(m);
  const discreetSign = discreetSignSpec(m, docState);
  const signs = eventSigns(m, null, docState);
  const body = h('span', { class: 'msg-sys-quiet-body' },
    textValue,
    tagBadgeEl(r),
    opensDoc && !payload(m).feedback ? h('span', { class: `doc-sign ${discreetSign.cls}`, text: discreetSign.text }) : null,
    signs.roundBadge,
    time,
    link,
    payload(m).feedback && payload(m).detail ? detailButton : null,
    detail);
  const extraAnchors = entry.group.members
    .filter((x) => typeof x.id === 'number' && x.id !== m.id)
    .map((x) => h('span', { class: 'msg-ancre', dataset: { mid: x.id }, 'aria-hidden': 'true' }));
  const rowCls = 'msg-sys-quiet-row'
    + (m.event ? ` evt-${m.event}` : '');
  const rowMarks: Record<string, string> = { mid: String(m.id) };
  if (m.event === 'document') rowMarks.docStatut = pillStatusKey(docState);
  return h('div', { class: rowCls, dataset: rowMarks }, icon, body, ...extraAnchors);
}

function seriesEl(deps: PillDeps, series: QuietSeries): HTMLElement {
  const isExpanded = series.memberIds.some((id) => deps.state.expandedMids.has(id));
  const timeText = when(series.lastCreatedAt);
  const summary = seriesSummaryText(series, timeText);
  const btn = h('button', {
    class: 'msg-sys-quiet-btn',
    type: 'button',
    'aria-expanded': String(isExpanded),
    'aria-label': summary,
    title: summary,
  },
    ...series.icons.map((ic) => h('span', { class: 'msg-sys-ic', 'aria-hidden': 'true' }, eventIcon(ic))),
    series.repeatCount > 1 ? h('span', { class: 'msg-sys-quiet-count', text: `×${series.repeatCount}` }) : null,
    h('span', { class: 'msg-sys-t', text: timeText }));
  const list = h('div', { class: 'msg-sys-quiet-list', hidden: !isExpanded },
    ...series.entries.map((entry) => quietRowEl(deps, entry)));
  btn.onclick = () => {
    const nextOpen = list.hidden;
    list.hidden = !nextOpen;
    btn.setAttribute('aria-expanded', String(nextOpen));
    for (const id of series.memberIds) {
      if (nextOpen) deps.state.expandedMids.add(id);
      else deps.state.expandedMids.delete(id);
    }
  };
  const docEntries = series.entries.filter((e) => e.msg.event === 'document');
  const hasDoc = docEntries.length > 0;
  const cls = 'msg-sys msg-sys-quiet' + (hasDoc ? ' evt-document' : '');
  const lastEntry = series.entries[series.entries.length - 1];
  const marks: Record<string, string> = {
    mid: String(series.primaryId),
    fus: series.memberIds.join(','),
    renderSig: messageRenderSig(lastEntry.msg),
  };
  if (hasDoc) {
    marks.docStatut = docEntries.map((e) => pillStatusKey(e.docState)).join(',');
  }
  return h('div', { class: cls, dataset: marks, role: 'note' }, btn, list);
}

function renderStreamItemEl(deps: PillDeps, item: import('../events/events-series-pure.ts').ThreadStreamItem): HTMLElement {
  return item.kind === 'series' ? seriesEl(deps, item) : pillEl(deps, item.group);
}

function rebuildEventEl(deps: PillDeps, target: HTMLElement): HTMLElement | null {
  const sys = (target.closest('.msg-sys') as HTMLElement | null);
  if (!sys) return null;
  const msgsById = deps.getMsgsById();
  const mid = Number(sys.dataset.mid);
  const fusIds = sys.dataset.fus ? sys.dataset.fus.split(',').map(Number) : [mid];
  const members = fusIds.map((id: number) => msgsById.get(id)).filter((x: ThreadLine | undefined): x is ThreadLine => Boolean(x));
  if (!members.length) return null;
  const items = groupEventSeries(mergeEvents(members), (x) => pillDocumentState(deps, x));
  if (!items.length) return null;
  const els = items.map((item) => renderStreamItemEl(deps, item));
  sys.replaceWith(...els);
  return els[0];
}

function refreshPillsDocuments(deps: PillDeps, tid: number, lines: ThreadDocLineView[] | null | undefined) {
  const sig = threadDocsSignature(lines);
  if (deps.state.threadDocs.tid === tid && deps.state.threadDocs.sig === sig) return;
  deps.state.threadDocs = { tid, index: indexThreadDocuments(lines), sig };
  const msgsById = deps.getMsgsById();
  for (const el of $$('.messages .msg-sys.evt-document')) {
    const mid = Number(el.dataset.mid);
    const m = msgsById.get(mid);
    if (!m || m.thread_id !== tid) continue;
    const fusIds = el.dataset.fus ? el.dataset.fus.split(',').map(Number) : [mid];
    const members = fusIds.map((id: number) => msgsById.get(id)).filter((x: ThreadLine | undefined): x is ThreadLine => Boolean(x));
    const docStatus = members
      .filter((x: ThreadLine) => x.event === 'document')
      .map((x: ThreadLine) => pillStatusKey(pillDocumentState(deps, x)))
      .join(',');
    if ((el.dataset.docStatut || '') === docStatus) continue;
    const merged = members.length > 1 ? mergeEvents(members) : [{ m, members: [m], rendering: eventRendering(m) }];
    const items = groupEventSeries(merged, (x) => pillDocumentState(deps, x));
    if (items.length) {
      el.replaceWith(...items.map((item) => renderStreamItemEl(deps, item)));
    }
  }
}

function withdrawalCardEl(deps: PillDeps, box: HTMLElement, m: ThreadLine): HTMLElement | null {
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

function addEvent(deps: PillDeps, box: HTMLElement, m: ThreadLine, beforeEl: Element | null = null): HTMLElement {
  if (m.event === 'request_withdrawn') {
    const el = withdrawalCardEl(deps, box, m);
    if (el) return el;
  }
  const msgsById = deps.getMsgsById();
  const last = (beforeEl ? beforeEl.previousElementSibling : box.lastElementChild) as HTMLElement | null;
  const ids = last && last.matches('.msg-sys') && last.dataset.fus
    ? last.dataset.fus.split(',').map(Number) : null;
  const members = ids && ids.every((id) => msgsById.get(id))
    ? ids.map((id) => (msgsById.get(id) as ThreadLine)) : null;
  if (members && last) {
    const wasExpanded = last.querySelector('.msg-sys-quiet-btn')?.getAttribute('aria-expanded') === 'true';
    const items = groupEventSeries(mergeEvents([...members, m]), (x) => pillDocumentState(deps, x));
    const only = items.length === 1 ? items[0] : null;
    if (only && (only.kind === 'series' || only.group.rendering)) {
      if (only.kind === 'series' && only.level === 'grouped') {
        const prev = (last.previousElementSibling as HTMLElement | null);
        const prevIds = prev && prev.matches('.msg-sys-quiet') && prev.dataset.fus
          ? prev.dataset.fus.split(',').map(Number) : null;
        const prevMembers = prevIds && prevIds.every((id) => msgsById.get(id))
          ? prevIds.map((id) => (msgsById.get(id) as ThreadLine)) : null;
        if (prevMembers && prev) {
          const combinedItems = groupEventSeries(mergeEvents([...prevMembers, ...members, m]), (x) => pillDocumentState(deps, x));
          if (combinedItems.length === 1) {
            const prevExpanded = prev.querySelector('.msg-sys-quiet-btn')?.getAttribute('aria-expanded') === 'true';
            if ((wasExpanded || prevExpanded) && typeof m.id === 'number') deps.state.expandedMids.add(m.id);
            const combinedEl = renderStreamItemEl(deps, combinedItems[0]);
            prev.replaceWith(combinedEl);
            last.remove();
            return combinedEl;
          }
        }
      }
      if (wasExpanded && typeof m.id === 'number') deps.state.expandedMids.add(m.id);
      const el = renderStreamItemEl(deps, only);
      last.replaceWith(el);
      return el;
    }
  }
  const single = groupEventSeries(mergeEvents([m]), (x) => pillDocumentState(deps, x))[0];
  const el = single
    ? renderStreamItemEl(deps, single)
    : pillEl(deps, { m, members: [m], rendering: eventRendering(m) });
  if (beforeEl) box.insertBefore(el, beforeEl);
  else box.appendChild(el);
  return el;
}

export function createEventPills({ getMsgsById, renderText, renderMessageEl }: Omit<PillDeps, 'state'>) {
  const pillDeps: PillDeps = {
    getMsgsById, renderText, renderMessageEl,
    state: { threadDocs: { tid: null, index: null, sig: '' }, expandedMids: new Set() },
  };
  return {
    pillEl: (group: ThreadGroup) => pillEl(pillDeps, group),
    seriesEl: (series: QuietSeries) => seriesEl(pillDeps, series),
    addEvent: (box: HTMLElement, m: ThreadLine, beforeEl?: Element | null) => addEvent(pillDeps, box, m, beforeEl),
    rebuildEventEl: (target: HTMLElement) => rebuildEventEl(pillDeps, target),
    pillDocumentState: (m: ThreadLine) => pillDocumentState(pillDeps, m),
    refreshPillsDocuments: (tid: number, lines: ThreadDocLineView[]) => refreshPillsDocuments(pillDeps, tid, lines),
    expandEventMid: (mid: number) => { pillDeps.state.expandedMids.add(mid); },
    resetThreadDocs(preserveExpanded = false) {
      pillDeps.state.threadDocs = { tid: null, index: null, sig: '' };
      if (!preserveExpanded) pillDeps.state.expandedMids.clear();
    },
  };
}
