
import { choicesElsewhere } from './decks-answer-pure.ts';
import { api, clear, errorBox, h, when } from '../core/core.js';
import { bindMenu, fillMenuItems } from '../core/menu.js';
import { authorName, renderInline, renderText, renderMermaid } from '../messages/messages.js';
import { thumbnail, videoReader, enlargeImage } from '../attachments/attachments.js';
import { blockChoices, statusClass, headerBody, isHeader, isSection, blockMenuActions, isLiveSection, deckSlides, slideIndexForBlock, slideRemarksCount, remarksLabel, choiceShortcut, rows as rowList, laidOutRows, headerTitle, keyStroke, classifyDeckAttachment } from './decks-pure.ts';
import { tn, tp } from '../i18n/i18n-pure.js';
import { blockLineDiff, versionsPath, proposalsLabel, versionLine, openOnesOf, recentVersions, responseVersions, versionHasAttachment } from './decks-pure.ts';
import { blockCommentButtonState, readingMarkers, readOffset } from './decks-pure.ts';
import { remarkFromFullScreen } from './decks-remarks-pure.ts';
import { ic, windowName, nameIt } from './decks-screen-shared.ts';
import { tableGroups, tableSegments } from './decks-table-pure.ts';
export type Attachment = import('../attachments/attachments-types-pure.js').Attachment;
// Casts adapt DeckFile (optional name/type/size) to shared attachment renderers.

export type DeckBlock = import('./decks-screen-shared.ts').DeckBlock;
export type DeckSection = import('./decks-screen-shared.ts').DeckSection;
export type DeckView = import('./decks-screen-shared.ts').DeckView;
export type DeckDeps = import('./decks-screen-shared.ts').DeckDeps;
export type DeckSlide = import('./decks-attachments-pure.ts').DeckSlide;

export type Routes = import('../../../tests/front/types/api.generated.js').Routes;

export type Forwarded = import('./decks-screen-shared.ts').Forwarded;

export type DeckCardHeadArgs = Pick<DeckDeps, 'boardCols' | 'center' | 'state' | 'words' | 'isNatureReading' | 'seg' | 'banner' | 'draftBanner' | 'laidOut' | 'card' | 'renderBlockModal' | 'readOnlyReasonFor' | 'brs' | 'openBlockModal' | 'focusInput' | 'renderedText' | 'draw' | 'openSheet' | 'renders' | 'tid' | 'content' | 'propositionDialog' | 'block' | 'openWindow' | 'closeWindow' | 'canWrite' | 'panelOf' | 'decide' | 'sendRemark' | 'drawTable'>;
export type DeckCardHeadCtx = DeckCardHeadArgs & Pick<DeckDeps, 'drawCenter' | 'header' | 'chooseHeader' | 'sectionAttachment' | 'sectionBody' | 'blockActions' | 'propositionsMark' | 'previousVerdictAndDiff' | 'versionsButton' | 'historyDialog' | 'mediaViewer' | 'fullScreen'> & { blockMenuButton: (...args: Parameters<((a0: DeckBlock) => void)>) => ReturnType<typeof blockMenuButtonOf> };

// Preserve scroll position on the active reading marker across redraws.
const MARKERS_SEL = '.trv-bl[data-bloc], .trv-card[data-bloc], .trv-part[data-bloc], .trv-trow[data-bloc], mark.trv-pas[data-p], '
  + '.doc-body p, .doc-body li, .doc-body h1, .doc-body h2, .doc-body h3, .doc-body h4, .doc-body pre, .doc-body blockquote, .doc-body table, .doc-body img';
function markerKey(el: HTMLElement) {
  if (el.tagName === 'MARK') return `m${el.dataset.p}`;
  if (!el.closest('.doc-body')) return `b${el.dataset.bloc}`;
  const b = (el.closest('[data-bloc]') as HTMLElement|null);
  return `t${b ? b.dataset.bloc : ''}|${el.tagName}|${el.tagName === 'IMG' ? el.getAttribute('src') : (el.textContent || '').slice(0, 200)}`;
}
function measureMarkers(zone: HTMLElement) {
  const base = zone.getBoundingClientRect().top;
  return [...(zone.querySelectorAll(MARKERS_SEL) as NodeListOf<HTMLElement>)].filter((el) => el.getClientRects().length)
    .map((el) => ({ key: markerKey(el), top: el.getBoundingClientRect().top - base }));
}
function keepReading(zone: HTMLElement) {
  const scroll = zone.scrollTop;
  const a = document.activeElement;
  const input = a && a.tagName === 'TEXTAREA' ? (a.closest('.trv-pc[data-p]') as HTMLElement|null) : null;
  const markers = zone.clientHeight ? readingMarkers(measureMarkers(zone), zone.clientHeight, input ? `m${input.dataset.p}` : null) : [];
  return () => {
    zone.scrollTop = scroll;
    const d = markers.length ? readOffset(markers, measureMarkers(zone)) : null;
    if (d) zone.scrollTop = scroll + d;
  };
}

function appendCards(ctx: DeckCardHeadCtx, sec: HTMLElement, blocks: DeckBlock[], cols: number, arranged: boolean) {
  const { state, card, header } = ctx;
  const isImageBlock = (b: DeckBlock) => !!(b && b.type === 'attachment' && b.attachment && classifyDeckAttachment(b.attachment) === 'image');
  if (cols > 1 && blocks.some(isImageBlock)) {
    sec.appendChild(h('div', { class: `trv-tiles cols-${cols} size-${state.imgSize}` },
      blocks.map((b) => {
        if (isSection(b)) {
          const hdr = header(b);
          hdr.classList.add('trv-card-full');
          return hdr;
        }
        const img = isImageBlock(b);
        const c = card(b, img);
        if (!img) c.classList.add('trv-card-full');
        return c;
      })));
    return;
  }
  for (const r of arranged ? laidOutRows(blocks, state.blocks) : rowList(blocks, 1)) {
    sec.appendChild(h('div', { class: `trv-row${r.length > 1 ? ` side n${Math.min(r.length, 3)}` : ''}` },
      r.map((b) => (isSection(b) ? header(b) : card(b, r.length > 1)))));
  }
}

function drawCenterOf(ctx: DeckCardHeadCtx, v: DeckView) {
  const { boardCols, center, state, words, isNatureReading, seg, banner, draftBanner, laidOut, renderBlockModal, header } = ctx;
  const cols = boardCols();
  const putBack = keepReading(center);
  clear(center);
  if (!state.blocks.length) {
    center.appendChild(h('p', { class: 'faint trv-empty', text: tp('te.no_blocks_yet', { ce: words().Ce }) }));
    return;
  }
  if (!isNatureReading() && !seg.hidden) {
    center.appendChild(h('div', { class: 'trv-filters-bar' }, seg));
  }
  for (const ban of [banner(v), draftBanner(v)]) if (ban) center.appendChild(ban);
  // Widen all sections when any row has side-by-side panels so edges align.
  const rowsOf = new Map(laidOut() ? v.sections.map((s) => [s, laidOutRows(s.blocks, state.blocks)]) : []);
  const wide = [...rowsOf.values()].flat().some((r) => r.length > 1) ? 2 : cols;
  const groups = isNatureReading() ? new Map() : tableGroups(state.blocks);
  for (const s of v.sections) {
    const sec = h('section', { class: `trv-section${s.head && isSection(s.head) ? ' section' : ''}${wide > 1 ? ` cols-${wide}` : ''}` });
    if (s.head) sec.appendChild(header(s.head, s));
    for (const part of tableSegments(s.blocks, groups)) {
      const { group } = part;
      if (group) sec.appendChild(ctx.drawTable(part.blocks, state.blocks.filter((b) => group.ids.includes(b.id)), group));
      else appendCards(ctx, sec, part.blocks, cols, !!rowsOf.get(s));
    }
    center.appendChild(sec);
  }
  putBack();
  renderMermaid();
  if (state.modalBlock !== null) renderBlockModal();
}

function headerOf(ctx: DeckCardHeadCtx, b: DeckBlock, s: DeckSection | null = null) {
  const { state, readOnlyReasonFor, brs, openBlockModal, focusInput, renderedText, chooseHeader, sectionBody, blockActions, versionsButton } = ctx;
  const n = (b.remarks || []).length;
  const roReason = readOnlyReasonFor(b);
  const rqState = blockCommentButtonState({ readOnlyReason: roReason || undefined, remarkCount: n });
  const rq = h('button', { class: 'trv-rq', type: 'button', disabled: rqState.disabled,
    title: roReason ? rqState.title : tp('te.sec_remarks_tip'), dataset: { f: `r${b.id}` },
    'aria-label': tp('te.sec_rem_aria', { id: b.id, rem: remarksLabel(n) }) + (brs.has(b.id) ? tp('te.a_draft_suffix') : '') },
  ic('bulle'), n ? String(n) : null, brs.has(b.id) ? h('i', { class: 'trv-rq-br', 'aria-hidden': 'true' }) : null);
  rq.addEventListener('click', () => {
    if (rqState.mode === 'disabled') return;
    if (rqState.mode === 'modal_readonly') { openBlockModal(b.id); return; }
    state.target = b.id;
    state.composerSig = '';
    chooseHeader(b.id);
    if (state.mode !== 'mobile') focusInput();
  });
  const section = isSection(b);
  const count = section && s ? s.blocks.filter((x) => !isHeader(x) && !x.archived).length : null;
  const el = h('div', { class: `trv-header${section ? ' trv-section-block' : ''}${b.archived ? ' archive' : ''}${state.sectionHeader === b.id ? ' foc' : ''}`,
    dataset: { bloc: b.id, f: `e${b.id}` }, tabindex: '-1', 'aria-label': section ? tp('te.sec_aria', { titre: headerTitle(b) }) : null },
  section ? sectionBody(b) : renderedText(b.id, b.content, 'msg-body trv-md'),
  h('div', { class: 'trv-header-footer' },
    h('div', { class: 'trv-meta' }, [section ? (count !== null ? `${tn('docs.blocks', count)} · ` : 'section · ') : null,
      `#${b.id} · ${authorName(b.author)} · `, versionsButton(b), b.archived ? tp('te.archived_suffix') : null]),
    h('div', { class: 'trv-header-g' }, blockActions(b), rq)));
  el.addEventListener('click', (ev: MouseEvent) => {
    if ((ev.target as Element).closest('button, a')) return;
    chooseHeader(b.id);
  });
  return el;
}

function chooseHeaderOf(ctx: DeckCardHeadCtx, id: number) {
  const { state, draw, openSheet } = ctx;
  state.sectionHeader = id;
  draw();
  if (state.mode === 'mobile') openSheet(true);
}

function sectionAttachmentOf(ctx: DeckCardHeadCtx, b: DeckBlock) {
  const { renders, content } = ctx;
  if (!b.attachment) return null;
  const p = b.attachment;
  return (renders.take(`s${b.id}|${p.id}|${p.deleted ? 'x' : ''}`, () => {
    const image = classifyDeckAttachment(p) === 'image';
    const caption = image && b.caption ? h('div', { class: 'trv-leg' }, renderInline(b.caption)) : null;
    return h('div', { class: image ? 'trv-section-img' : 'trv-section-file' }, content(b, 'm'), caption);
   }) as HTMLElement);
}

function sectionBodyOf(ctx: DeckCardHeadCtx, b: DeckBlock) {
  const { renderedText, sectionAttachment } = ctx;
  const d = headerBody(b);
  const attachment = sectionAttachment(b);
  const image = attachment && attachment.classList.contains('trv-section-img');
  return h('div', { class: `trv-section-c${image ? ' with-image' : ''}` },
    h('div', { class: 'trv-sect-tx' }, h('h2', { class: 'trv-section-t', text: headerTitle(b) }),
      d ? renderedText(b.id, d, 'msg-body trv-md trv-section-d') : null),
    attachment);
}

function blockActionsOf(ctx: DeckCardHeadCtx, b: DeckBlock) {
  const { blockMenuButton, propositionsMark } = ctx;
  const g = [propositionsMark(b), blockMenuButton(b)].filter(Boolean);
  return g.length ? h('span', { class: 'trv-gb' }, g) : null;
}

function blockMenuButtonOf(ctx: DeckCardHeadCtx, b: DeckBlock) {
  const { historyDialog } = ctx;
  const actions = blockMenuActions(b);
  if (!actions.length) return null;
  const defs = {
    full: { key: 'full', icon: 'agrandir', label: tp('te.full_screen'), run: () => fullScreenOf(ctx, b) },
    history: { key: 'history', icon: 'doc', label: tp('te.history_ver', { v: b.version || 1 }),
      run: () => historyDialog(b.id) },
  };
  if (actions.length === 1) {
    const only = defs[actions[0]];
    const btn = h('button', { class: 'trv-menu3-b trv-menu3-direct', type: 'button',
      dataset: { f: `x${b.id}-${only.key}` }, 'aria-label': only.label, title: only.label }, ic(only.icon));
    btn.addEventListener('click', (ev: MouseEvent) => { ev.stopPropagation(); only.run(); });
    return btn;
  }
  const items = actions.map((k) => defs[k]);
  const what = isLiveSection(b) ? tp('trv.the_section', { nom: headerTitle(b) }) : tp('te.the_block', { id: b.id });
  const x = h('button', { class: 'trv-menu3-b', type: 'button', dataset: { f: `x${b.id}` },
    'aria-label': tp('te.more_actions_on', { quoi: what }), 'aria-haspopup': 'menu', 'aria-expanded': 'false',
    title: tp('te.more_actions') }, ic('points'));
  const menu = h('div', { class: 'trv-menu3', role: 'menu', hidden: true, 'aria-label': tp('te.more_actions_on', { quoi: what }) });
  const ctrl = bindMenu({
    trigger: x,
    panel: menu,
    label: tp('te.more_actions_on', { quoi: what }),
    outsideIgnore: '.trv-menu3-frame',
    onOpen: () => x.classList.add('on'),
    onClose: () => x.classList.remove('on'),
  });
  for (const it of items) {
    const y = h('button', { class: 'trv-menu3-i', type: 'button', role: 'menuitem',
      dataset: { f: `x${b.id}-${it.key}` } },
    ic(it.icon), h('span', { class: 'trv-menu3-t' }, h('span', { text: it.label })));
    y.addEventListener('click', (ev: MouseEvent) => {
      ev.stopPropagation();
      ctrl.close(false);
      it.run();
    });
    menu.appendChild(y);
  }
  return h('span', { class: 'trv-menu3-frame' }, x, menu);
}

function propositionsMarkOf(ctx: DeckCardHeadCtx, b: DeckBlock) {
  const { propositionDialog } = ctx;
  const n = openOnesOf(b).length;
  if (!n || b.archived) return null;
  const x = h('button', { class: 'trv-prop', type: 'button', dataset: { f: `p${b.id}` }, title: tp('te.read_decide'),
    'aria-label': tp('te.props_block_aria', { p: proposalsLabel(n), id: b.id }) }, ic('proposition'), h('span', { text: proposalsLabel(n) }));
  x.addEventListener('click', (ev: MouseEvent) => { ev.stopPropagation(); propositionDialog(b.id); });
  return x;
}

function previousVerdictAndDiffOf(ctx: DeckCardHeadCtx, b: DeckBlock) {
  const { state } = ctx;
  const pv = b && b.previous_verdict;
  const hasDiff = b && b.type !== 'attachment' && typeof b.previous_content === 'string'
    && b.previous_content !== (b.content || '') && !state.hideDiff;
  if (!pv && !hasDiff) return null;
  const nodes = [];
  if (pv && pv.status) {
    const ch = blockChoices(b).find((c) => c.key === pv.status);
    const stLabel = ch ? ch.label : pv.status;
    nodes.push(h('div', { class: 'trv-prev-verdict' },
      h('span', { class: 'trv-prev-verdict-badge', text: tp('te.prev_verdict', { v: pv.version, st: stLabel }) })));
  }
  if (hasDiff) {
    const d = blockLineDiff(b.previous_content, b.content || '');
    if (d.lines.length) {
      const signs = { ajout: '+', retrait: '−', contexte: ' ', saut: '…' };
      const prevV = (pv && pv.version) || Math.max(1, (b.version || 2) - 1);
      nodes.push(h('details', { class: 'trv-diff trv-ver-diff', open: !!pv },
        h('summary', { class: 'trv-diff-b' },
          h('span', { class: 'trv-ver-diff-t', text: tp('te.ver_diff_label', { v: prevV }) }),
          h('span', { class: 'add-act', text: `+${d.ajouts}` }),
          h('span', { class: 're', text: `−${d.retraits}` })),
        d.lines.map((l) => h('div', { class: `trv-diff-l ${l.genre}` },
          h('span', { class: 'trv-diff-s', 'aria-hidden': 'true', text: signs[(l.genre as keyof typeof signs)] }),
          h('span', { class: 'trv-diff-t', text: l.genre === 'saut' ? '' : l.texte })))));
    }
  }
  return nodes.length ? h('div', { class: 'trv-ver-banner' }, ...nodes) : null;
}

function versionsButtonOf(ctx: DeckCardHeadCtx, b: DeckBlock) {
  return h('span', { text: `version ${b.version}` });
}

function historyDialogOf(ctx: DeckCardHeadCtx, id: number) {
  const { tid, block, openWindow, closeWindow } = ctx;
  const b0 = block(id);
  if (!b0) return;
  openWindow(tp('te.hist_dlg_title', { nom: windowName(b0) }), (box) => {
    box.addEventListener('submit', (ev) => ev.preventDefault());
    const list = h('ol', { class: 'trv-hist' }, h('li', { class: 'faint', text: tp('common.loading') }));
    const close = h('button', { class: 'btn', type: 'button', text: tp('common.close') });
    close.addEventListener('click', () => closeWindow());
    api('GET', versionsPath(tid, id)).then((r: Routes['GET /api/v3/ui/threads/{thread_id}/blocks/{block_id}/versions']) => {
      if (!list.isConnected) return;
      const versionItems = responseVersions((r as { versions?: import('../../../tests/front/types/api.generated.js').Apiv3BlockVersionItem[] }));
      clear(list).append(...recentVersions(versionItems).map((v) => {
        const l = versionLine(v, nameIt, blockChoices(b0));
        const hasAttachment = versionHasAttachment(v);
        const text = ['add', 'edit'].includes(v.operation) ? (hasAttachment ? v.caption : v.content) : null;
        return h('li', { class: `trv-hist-l${l.proposition ? ' prop' : ''}` },
          h('span', { class: 'trv-hist-v', text: `v${v.version}` }),
          h('div', { class: 'trv-hist-c' },
            h('div', { class: 'trv-hist-q' }, h('b', { text: l.quoi }), h('span', { class: 'faint', text: when(v.at) })),
            l.proposition ? h('span', { class: 'trv-hist-p' }, ic('proposition'), l.proposition) : null,
            text ? h('details', { class: 'trv-hist-d' }, h('summary', { text: hasAttachment ? tp('te.see_caption') : tp('te.see_text') }),
              h('pre', { class: 'trv-fen-pre', text: text })) : null));
      }));
    }, (e) => { if (list.isConnected) clear(list).append(h('li', {}, errorBox(e))); });
    return [list, h('div', { class: 'trv-fen-a' }, close)];
  }, 'large');
}

function mediaViewerOf(ctx: DeckCardHeadCtx, b: DeckBlock) {
  const { state, tid, content } = ctx;
  const write = (_id: number, text: string | undefined, cssClass: string) => h('div', { class: cssClass }, renderText(text));
  const draw = (s: DeckSlide) => {
    const el = s.kind !== 'written' ? content(s.block, 'l', write)
      : write(s.block.id, s.block.content, 'msg-body trv-md');
    queueMicrotask(renderMermaid);
    return el;
  };
  const slides = deckSlides(state.blocks).map((s) => (s.kind === 'image' || s.kind === 'video' ? s : { ...s, render: () => draw(s) }));
  return { liste: ((slides as unknown) as import('../viewer/viewer-pure.js').ViewerImage[]), index: slideIndexForBlock(slides, b.id, ctx.panelOf(b.id)), answerable: false, assemblage: videoWorkshopOf(ctx, b),
    player: (v: import('../viewer/viewer-pure.js').ViewerImage) => videoReader(tid, (v as Attachment)),
    miniature: (id: number | string) => thumbnail(tid, id, 's') };
}

function fullScreenOf(ctx: DeckCardHeadCtx, b: DeckBlock) {
  // Viewer reads its own slide list; dummy attachment is ignored.
  enlargeImage(ctx.tid, ({} as Attachment), mediaViewerOf(ctx, b));
}

function videoWorkshopOf(ctx: DeckCardHeadCtx, b: DeckBlock) {
  const { state, tid, block, canWrite, panelOf, decide, sendRemark, draw, brs } = ctx;
  if (!canWrite()) return null;
  return {
    draft: {
      read: (id: number) => brs.read(Number(id)),
      keep: (id: number, t: string) => brs.type(Number(id), t),
    },
    leave: () => draw(true),
    choix: (id: number) => (choicesElsewhere(state.doc) ? [] : blockChoices(block(panelOf(id)))).map((c, i, all) => (
      { cle: c.key, libelle: c.label, raccourci: choiceShortcut(c, i, all), classe: statusClass(c.key) })),
    canWrite: canWrite(),
    libelleRemarques: remarksLabel,
    lire: (id: number) => {
      const x = block(id);
      const p = block(panelOf(id));
      return { status: p ? p.status : null, remarks: slideRemarksCount(x, p) };
    },
    note: (id: number) => state.notes.get(panelOf(id)) || null,
    decider: (id: number, key: string) => decide(panelOf(id), key, false),
    remarquer: remarkFromFullScreen(sendRemark, draw),
    onKey: (k: string, id: number) => keyStroke(k, choicesElsewhere(state.doc) ? [] : blockChoices(block(panelOf(id)))),
    classeDe: statusClass,
    miniature: (id: number) => thumbnail(tid, id, 's'),
    contexte: () => ({
      blocks: state.blocks || [],
      remarks: state.remarks || [],
      round: state.selectedRound || state.latestRound || 1,
    }),
  };
}

export function createDeckCardHead({
  boardCols, center, state, words, isNatureReading, seg, banner, draftBanner, laidOut, card, renderBlockModal, readOnlyReasonFor, brs, openBlockModal, focusInput, renderedText, draw, openSheet, renders, tid, content, propositionDialog, block, openWindow, closeWindow, canWrite, panelOf, decide, sendRemark, drawTable,
}: DeckCardHeadArgs) {
  const ctx = ({ boardCols, center, state, words, isNatureReading, seg, banner, draftBanner, laidOut, card, renderBlockModal, readOnlyReasonFor, brs, openBlockModal, focusInput, renderedText, draw, openSheet, renders, tid, content, propositionDialog, block, openWindow, closeWindow, canWrite, panelOf, decide, sendRemark, drawTable } as DeckCardHeadCtx);
  const drawCenter: DeckDeps['drawCenter'] = (v) => drawCenterOf(ctx, v);
  const header: DeckDeps['header'] = (b, s) => headerOf(ctx, b, s);
  const chooseHeader: Forwarded = (id) => chooseHeaderOf(ctx, id);
  const sectionAttachment: Forwarded = (b) => sectionAttachmentOf(ctx, b);
  const sectionBody: DeckDeps['sectionBody'] = (b) => sectionBodyOf(ctx, b);
  const blockActions: Forwarded = (b) => blockActionsOf(ctx, b);
  const blockMenuButton: DeckCardHeadCtx['blockMenuButton'] = (b) => blockMenuButtonOf(ctx, b);
  const propositionsMark: DeckDeps['propositionsMark'] = (b) => propositionsMarkOf(ctx, b);
  const previousVerdictAndDiff: DeckDeps['previousVerdictAndDiff'] = (b) => previousVerdictAndDiffOf(ctx, b);
  const versionsButton: DeckDeps['versionsButton'] = (b) => versionsButtonOf(ctx, b);
  const historyDialog: DeckDeps['historyDialog'] = (id) => historyDialogOf(ctx, id);
  const mediaViewer: DeckDeps['mediaViewer'] = (b) => mediaViewerOf(ctx, b);
  const fullScreen: DeckDeps['fullScreen'] = (b) => fullScreenOf(ctx, b);
  Object.assign(ctx, { drawCenter, header, chooseHeader, sectionAttachment, sectionBody, blockActions, blockMenuButton, propositionsMark, previousVerdictAndDiff, versionsButton, historyDialog, mediaViewer, fullScreen });





  return { drawCenter, header, chooseHeader, sectionAttachment, sectionBody, blockActions, propositionsMark, previousVerdictAndDiff, versionsButton, historyDialog, mediaViewer, fullScreen };
}
