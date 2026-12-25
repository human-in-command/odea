/*
 * Odea v2 — the user's interface, decks-screen-card-head.js:
 * the center of the deck screen and the head of a card: the central zone, the header and section blocks, their attachments, the actions menu, the proposals marks, the versions and history, and the video workshop.
 *
 * Native ES module, no build tool; entry point and loading rules: decks-screen.js.
 */

import { choicesElsewhere } from './decks-answer-pure.js';
import { api, clear, errorBox, h, when } from '../core/core.js';
import { bindMenu, fillMenuItems } from '../core/menu.js';
import { authorName, renderInline, renderText, renderMermaid } from '../messages/messages.js';
import { thumbnail, videoReader, enlargeImage } from '../attachments/attachments.js';
import { blockChoices, statusClass, headerBody, isHeader, isSection, isCard, isContent, isLiveSection, deckSlides, remarksLabel, choiceShortcut, rows as rowList, laidOutRows, headerTitle, keyStroke, classifyDeckAttachment } from './decks-pure.js';
import { tn, tp } from '../i18n/i18n-pure.js';
import { blockLineDiff, versionsPath, proposalsLabel, versionLine, openOnesOf, recentVersions, responseVersions, versionHasAttachment } from './decks-pure.js';
import { blockCommentButtonState, readingMarkers, readOffset } from './decks-pure.js';
import { remarkFromFullScreen } from './decks-remarks-pure.js';
import { ic, windowName, nameIt } from './decks-screen-shared.js';
import { tableGroups, tableSegments } from './decks-table-pure.js';
/** @typedef {import('../attachments/attachments-types-pure.js').Attachment} Attachment */
// A deck file is read as an attachment by the shared renderers: its id is a string until it is saved,
// and its name, type and size are optional (DeckFile, decks-attachments-pure.js). The casts below only
// state that; nothing changes at run time.

/** @typedef {import('./decks-screen-shared.js').DeckBlock} DeckBlock */
/** @typedef {import('./decks-screen-shared.js').DeckSection} DeckSection */
/** @typedef {import('./decks-screen-shared.js').DeckView} DeckView */
/** @typedef {import('./decks-screen-shared.js').DeckDeps} DeckDeps */
/** @typedef {import('./decks-attachments-pure.js').DeckSlide} DeckSlide */

/** @typedef {import('../../../tests/front/types/api.generated.js').Routes} Routes */

/** @typedef {import('./decks-screen-shared.js').Forwarded} Forwarded */

/**
 * What `createDeckCardHead` receives, and what its functions share.
 * @typedef {Pick<DeckDeps, 'boardCols' | 'center' | 'state' | 'words' | 'isNatureReading' | 'seg' | 'banner' | 'draftBanner' | 'laidOut' | 'card' | 'renderBlockModal' | 'readOnlyReasonFor' | 'brs' | 'openBlockModal' | 'focusInput' | 'renderedText' | 'draw' | 'openSheet' | 'renders' | 'tid' | 'content' | 'canFile' | 'canCorrect' | 'correctDialog' | 'moveDialog' | 'propositionDialog' | 'block' | 'openWindow' | 'closeWindow' | 'canWrite' | 'panelOf' | 'decide' | 'sendRemark' | 'drawTable'>} DeckCardHeadArgs
 * @typedef {DeckCardHeadArgs & Pick<DeckDeps, 'drawCenter' | 'header' | 'chooseHeader' | 'sectionAttachment' | 'sectionBody' | 'blockActions' | 'propositionsMark' | 'previousVerdictAndDiff' | 'versionsButton' | 'historyDialog' | 'mediaViewer' | 'fullScreen'> & { blockMenuButton: (...args: Parameters<((a0: DeckBlock) => void)>) => ReturnType<typeof blockMenuButtonOf> }} DeckCardHeadCtx
 */

// The scroll of a zone stays on what is read through a rendering: its markers (blocks,
// highlighted passages, text elements) are measured before, and put back after.
const MARKERS_SEL = '.trv-bl[data-bloc], .trv-card[data-bloc], .trv-part[data-bloc], .trv-trow[data-bloc], mark.trv-pas[data-p], '
  + '.doc-body p, .doc-body li, .doc-body h1, .doc-body h2, .doc-body h3, .doc-body h4, .doc-body pre, .doc-body blockquote, .doc-body table, .doc-body img';
/** @param {HTMLElement} el */
function markerKey(el) {
  if (el.tagName === 'MARK') return `m${el.dataset.p}`;
  if (!el.closest('.doc-body')) return `b${el.dataset.bloc}`;
  const b = /** @type {HTMLElement|null} */ (el.closest('[data-bloc]'));
  return `t${b ? b.dataset.bloc : ''}|${el.tagName}|${el.tagName === 'IMG' ? el.getAttribute('src') : (el.textContent || '').slice(0, 200)}`;
}
/** @param {HTMLElement} zone */
function measureMarkers(zone) {
  const base = zone.getBoundingClientRect().top;
  return [.../** @type {NodeListOf<HTMLElement>} */ (zone.querySelectorAll(MARKERS_SEL))].filter((el) => el.getClientRects().length)
    .map((el) => ({ key: markerKey(el), top: el.getBoundingClientRect().top - base }));
}
/**
 * Before a rendering of `zone`: what is being read there (the commented passage first);
 * returns the function that, after rendering, puts it back.
 */
/** @param {HTMLElement} zone */
function keepReading(zone) {
  const scroll = zone.scrollTop;
  const a = document.activeElement;
  const input = a && a.tagName === 'TEXTAREA' ? /** @type {HTMLElement|null} */ (a.closest('.trv-pc[data-p]')) : null;
  const markers = zone.clientHeight ? readingMarkers(measureMarkers(zone), zone.clientHeight, input ? `m${input.dataset.p}` : null) : [];
  return () => {
    zone.scrollTop = scroll;
    const d = markers.length ? readOffset(markers, measureMarkers(zone)) : null;
    if (d) zone.scrollTop = scroll + d;
  };
}

/**
 * The blocks of a section as cards: tiles when several columns hold images, rows otherwise.
 * @param {DeckCardHeadCtx} ctx
 * @param {HTMLElement} sec
 * @param {DeckBlock[]} blocks
 * @param {number} cols
 * @param {boolean} arranged the author placed the panels
 */
function appendCards(ctx, sec, blocks, cols, arranged) {
  const { state, card, header } = ctx;
  const isImageBlock = (/** @type {DeckBlock} */ b) => !!(b && b.type === 'attachment' && b.attachment && classifyDeckAttachment(b.attachment) === 'image');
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

/**
 * @param {DeckCardHeadCtx} ctx
 * @param {DeckView} v
 */
function drawCenterOf(ctx, v) {
  const { boardCols, center, state, words, isNatureReading, seg, banner, draftBanner, laidOut, renderBlockModal, header } = ctx;
  const cols = boardCols();
  const putBack = keepReading(center);
  clear(center);
  if (!state.blocks.length) {
    center.appendChild(h('p', { class: 'faint trv-empty', text: tp('te.no_blocks_yet', { ce: words().Ce }) }));
    return;
  }
  // Filters sit right above the blocks.
  if (!isNatureReading() && !seg.hidden) {
    center.appendChild(h('div', { class: 'trv-filters-bar' }, seg));
  }
  for (const ban of [banner(v), draftBanner(v)]) if (ban) center.appendChild(ban);
  // a row of panels anywhere widens every chapter: their edges stay in line
  const rowsOf = new Map(laidOut() ? v.sections.map((s) => [s, laidOutRows(s.blocks, state.blocks)]) : []);
  const wide = [...rowsOf.values()].flat().some((r) => r.length > 1) ? 2 : cols;
  // panels sharing their choices are one table (desktop list only)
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

/**
 * A section heading: a click chooses it and shows its remarks on the right, without status
 * buttons. A real section reads as an intertitle (its title, description, number of
 * blocks) and can be moved. `s`: its group, if it opens the view.
 * @param {DeckCardHeadCtx} ctx
 * @param {DeckBlock} b
 * @param {DeckSection | null} [s]
 */
function headerOf(ctx, b, s = null) {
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
  el.addEventListener('click', (/** @type {MouseEvent} */ ev) => {
    if (/** @type {Element} */ (ev.target).closest('button, a')) return;
    chooseHeader(b.id);
  });
  return el;
}

/**
 * Choose a heading: its remarks on the right (on phones, the sheet).
 * @param {DeckCardHeadCtx} ctx
 * @param {number} id
 */
function chooseHeaderOf(ctx, id) {
  const { state, draw, openSheet } = ctx;
  state.sectionHeader = id;
  draw();
  if (state.mode === 'mobile') openSheet(true);
}

/**
 * The title and description of a section; also the attachment it carries: the context
 * image, beside its text, caption below; a PDF or archive as a card under the text. The
 * frame passes from one rendering to the next (like blocks).
 * @param {DeckCardHeadCtx} ctx
 * @param {DeckBlock} b
 */
function sectionAttachmentOf(ctx, b) {
  const { renders, content } = ctx;
  if (!b.attachment) return null;
  const p = b.attachment;
  // `take` returns what the builder made: here, always an element
  return /** @type {HTMLElement} */ (renders.take(`s${b.id}|${p.id}|${p.deleted ? 'x' : ''}`, () => {
    // the image of a section opens in the deck's sequence (it counts there, at its place);
    // the bar: the remark only, a section is not decided
    const image = classifyDeckAttachment(p) === 'image';
    const caption = image && b.caption ? h('div', { class: 'trv-leg' }, renderInline(b.caption)) : null;
    return h('div', { class: image ? 'trv-section-img' : 'trv-section-file' }, content(b, 'm'), caption);
   }));
}

/**
 * @param {DeckCardHeadCtx} ctx
 * @param {DeckBlock} b
 */
function sectionBodyOf(ctx, b) {
  const { renderedText, sectionAttachment } = ctx;
  const d = headerBody(b);
  const attachment = sectionAttachment(b);
  const image = attachment && attachment.classList.contains('trv-section-img');
  return h('div', { class: `trv-section-c${image ? ' with-image' : ''}` },
    h('div', { class: 'trv-sect-tx' }, h('h2', { class: 'trv-section-t', text: headerTitle(b) }),
      d ? renderedText(b.id, d, 'msg-body trv-md trv-section-d') : null),
    attachment);
}

/**
 * The actions of a block, beside its signature: its open proposals, and, in a deck to
 * decide, the ⋯ menu holding Correct, Move and history: the card only shows the human
 * deciding and commenting.
 * @param {DeckCardHeadCtx} ctx
 * @param {DeckBlock} b
 */
function blockActionsOf(ctx, b) {
  const { blockMenuButton, propositionsMark } = ctx;
  const g = [propositionsMark(b), blockMenuButton(b)].filter(Boolean);
  return g.length ? h('span', { class: 'trv-gb' }, g) : null;
}

/**
 * The ⋯ menu of the block: Correct the text, Move…, History (version N). Only one open at
 * a time via the shared menu controller.
 * @param {DeckCardHeadCtx} ctx
 * @param {DeckBlock} b
 */
function blockMenuButtonOf(ctx, b) {
  const { canFile, canCorrect, correctDialog, moveDialog, historyDialog } = ctx;
  const items = [
    !b.archived && (isCard(b) || isContent(b) || b.attachment) ? { key: 'full', icon: 'agrandir', label: tp('te.full_screen'), run: () => fullScreenOf(ctx, b) } : null,
    canCorrect(b) ? { key: 'corriger', icon: 'crayon', label: tp('te.edit_text'), note: tp('te.applies_now'),
      run: () => correctDialog(b.id) } : null,
    canFile() && !b.archived ? { key: 'deplacer', icon: 'deplacer', label: tp('te.move_dots'),
      run: () => moveDialog(b.id) } : null,
    { key: 'historique', icon: 'doc', label: tp('te.history_ver', { v: b.version }),
      run: () => historyDialog(b.id) },
  ].flatMap((x) => (x ? [x] : []));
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
    ic(it.icon), h('span', { class: 'trv-menu3-t' }, h('span', { text: it.label }),
      it.note ? h('small', { class: 'trv-menu3-n', text: it.note }) : null));
    y.addEventListener('click', (/** @type {MouseEvent} */ ev) => {
      ev.stopPropagation();
      ctrl.close(false);
      it.run();
    });
    menu.appendChild(y);
  }
  return h('span', { class: 'trv-menu3-frame' }, x, menu);
}

/**
 * The discreet sign of a block carrying open proposals: it opens them.
 * @param {DeckCardHeadCtx} ctx
 * @param {DeckBlock} b
 */
function propositionsMarkOf(ctx, b) {
  const { propositionDialog } = ctx;
  const n = openOnesOf(b).length;
  if (!n || b.archived) return null;
  const x = h('button', { class: 'trv-prop', type: 'button', dataset: { f: `p${b.id}` }, title: tp('te.read_decide'),
    'aria-label': tp('te.props_block_aria', { p: proposalsLabel(n), id: b.id }) }, ic('proposition'), h('span', { text: proposalsLabel(n) }));
  x.addEventListener('click', (/** @type {MouseEvent} */ ev) => { ev.stopPropagation(); propositionDialog(b.id); });
  return x;
}

/**
 * "version N" of the signature opens the block history; in a deck to decide, history lives
 * in the block ⋯: the text is no longer clickable.
 */
/**
 * Previous verdict badge + inline diff when a decided block was updated in place.
 * @param {DeckCardHeadCtx} ctx
 * @param {DeckBlock} b
 */
function previousVerdictAndDiffOf(ctx, b) {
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
          h('span', { class: 'trv-diff-s', 'aria-hidden': 'true', text: signs[/** @type {keyof typeof signs} */ (l.genre)] }),
          h('span', { class: 'trv-diff-t', text: l.genre === 'saut' ? '' : l.texte })))));
    }
  }
  return nodes.length ? h('div', { class: 'trv-ver-banner' }, ...nodes) : null;
}

/**
 * @param {DeckCardHeadCtx} ctx
 * @param {DeckBlock} b
 */
function versionsButtonOf(ctx, b) {
  return h('span', { text: `version ${b.version}` });
}

/**
 * The history of a block: its versions, most recent first; the one a proposal wrote says
 * so.
 * @param {DeckCardHeadCtx} ctx
 * @param {number} id
 */
function historyDialogOf(ctx, id) {
  const { tid, block, openWindow, closeWindow } = ctx;
  const b0 = block(id);
  if (!b0) return;
  openWindow(tp('te.hist_dlg_title', { nom: windowName(b0) }), (box) => {
    box.addEventListener('submit', (ev) => ev.preventDefault());
    const list = h('ol', { class: 'trv-hist' }, h('li', { class: 'faint', text: tp('common.loading') }));
    const close = h('button', { class: 'btn', type: 'button', text: tp('common.close') });
    close.addEventListener('click', () => closeWindow());
    api('GET', versionsPath(tid, id)).then((/** @type {Routes['GET /api/v3/ui/threads/{thread_id}/blocks/{block_id}/versions']} */ r) => {
      if (!list.isConnected) return;
      // cast: the generated lists may be null, which the helper reads as empty
      const versionItems = responseVersions(/** @type {{ versions?: import('../../../tests/front/types/api.generated.js').Apiv3BlockVersionItem[] }} */ (r));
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

/**
 * The full-screen viewer opened from block `b`: every slide of the deck, with the remarks and
 * the choices of the block beside it. What is not an image or a video is drawn by the page's
 * own renderers, only once shown.
 * @param {DeckCardHeadCtx} ctx
 * @param {DeckBlock} b
 */
function mediaViewerOf(ctx, b) {
  const { state, tid, content } = ctx;
  const write = (/** @type {number} */ _id, /** @type {string | undefined} */ text, /** @type {string} */ cssClass) => h('div', { class: cssClass }, renderText(text));
  const draw = (/** @type {DeckSlide} */ s) => {
    const el = s.kind !== 'written' ? content(s.block, 'l', write)
      : write(s.block.id, s.block.content, 'msg-body trv-md');
    queueMicrotask(renderMermaid);
    return el;
  };
  const slides = deckSlides(state.blocks).map((s) => (s.kind === 'image' || s.kind === 'video' ? s : { ...s, render: () => draw(s) }));
  return { liste: /** @type {import('../viewer/viewer-pure.js').ViewerImage[]} */ (/** @type {unknown} */ (slides)), index: Math.max(0, slides.findIndex((s) => s.bloc === b.id)), answerable: false, assemblage: videoWorkshopOf(ctx, b),
    player: (/** @type {import('../viewer/viewer-pure.js').ViewerImage} */ v) => videoReader(tid, /** @type {Attachment} */ (v)),
    miniature: (/** @type {number | string} */ id) => thumbnail(tid, id, 's') };
}

/**
 * Opens block `b` full screen, whatever it holds.
 * @param {DeckCardHeadCtx} ctx
 * @param {DeckBlock} b
 */
function fullScreenOf(ctx, b) {
  // the viewer reads its own list: the attachment argument is not looked at
  enlargeImage(ctx.tid, /** @type {Attachment} */ ({}), mediaViewerOf(ctx, b));
}

/**
 * The context the viewer places under the image of a block (a bar under the image): the
 * choices of the shown block with their shortcut and color (none for a section or a panel
 * without choices), the remark on the block, and the card actions: the
 * same POST as from the screen, the block state reread after each action. Without writing
 * (closed thread, archived document), no bar at all.
 * @param {DeckCardHeadCtx} ctx
 * @param {DeckBlock} b
 */
function videoWorkshopOf(ctx, b) {
  const { state, tid, block, canWrite, panelOf, decide, sendRemark, draw, brs } = ctx;
  if (!canWrite()) return null;
  return {
    draft: {
      read: (/** @type {number} */ id) => brs.read(Number(id)),
      keep: (/** @type {number} */ id, /** @type {string} */ t) => brs.type(Number(id), t),
    },
    leave: () => draw(true),
    choix: (/** @type {number} */ id) => (choicesElsewhere(state.doc) ? [] : blockChoices(block(panelOf(id)))).map((c, i, all) => (
      { cle: c.key, libelle: c.label, raccourci: choiceShortcut(c, i, all), classe: statusClass(c.key) })),
    peutEcrire: canWrite(),
    libelleRemarques: remarksLabel,
    lire: (/** @type {number} */ id) => { const x = block(id); const p = block(panelOf(id)); return { statut: p ? p.status : null, remarques: x ? (x.remarks || []).length : 0 }; },
    note: (/** @type {number} */ id) => state.notes.get(panelOf(id)) || null,
    decider: (/** @type {number} */ id, /** @type {string} */ key) => decide(panelOf(id), key, false),
    remarquer: remarkFromFullScreen(sendRemark, draw),
    touche: (/** @type {string} */ k, /** @type {number} */ id) => keyStroke(k, choicesElsewhere(state.doc) ? [] : blockChoices(block(panelOf(id)))),
    classeDe: statusClass,
    miniature: (/** @type {number} */ id) => thumbnail(tid, id, 's'),
    contexte: () => ({
      blocs: state.blocks || [],
      remarques: state.remarks || [],
      round: state.selectedRound || state.latestRound || 1,
    }),
  };
}

/**
 * the center of the deck screen and the head of a card: the central zone, the header and section blocks, their attachments, the actions menu, the proposals marks, the versions and history, and the video workshop.
 * @param {DeckCardHeadArgs} deps
 */
export function createDeckCardHead({
  boardCols, center, state, words, isNatureReading, seg, banner, draftBanner, laidOut, card, renderBlockModal, readOnlyReasonFor, brs, openBlockModal, focusInput, renderedText, draw, openSheet, renders, tid, content, canFile, canCorrect, correctDialog, moveDialog, propositionDialog, block, openWindow, closeWindow, canWrite, panelOf, decide, sendRemark, drawTable,
}) {
  // the methods join just below
  const ctx = /** @type {DeckCardHeadCtx} */ ({ boardCols, center, state, words, isNatureReading, seg, banner, draftBanner, laidOut, card, renderBlockModal, readOnlyReasonFor, brs, openBlockModal, focusInput, renderedText, draw, openSheet, renders, tid, content, canFile, canCorrect, correctDialog, moveDialog, propositionDialog, block, openWindow, closeWindow, canWrite, panelOf, decide, sendRemark, drawTable });
  /** @type {DeckDeps['drawCenter']} */
  const drawCenter = (v) => drawCenterOf(ctx, v);
  /** @type {DeckDeps['header']} */
  const header = (b, s) => headerOf(ctx, b, s);
  /** @type {Forwarded} */
  const chooseHeader = (id) => chooseHeaderOf(ctx, id);
  /** @type {Forwarded} */
  const sectionAttachment = (b) => sectionAttachmentOf(ctx, b);
  /** @type {DeckDeps['sectionBody']} */
  const sectionBody = (b) => sectionBodyOf(ctx, b);
  /** @type {Forwarded} */
  const blockActions = (b) => blockActionsOf(ctx, b);
  /** @type {DeckCardHeadCtx['blockMenuButton']} */
  const blockMenuButton = (b) => blockMenuButtonOf(ctx, b);
  /** @type {DeckDeps['propositionsMark']} */
  const propositionsMark = (b) => propositionsMarkOf(ctx, b);
  /** @type {DeckDeps['previousVerdictAndDiff']} */
  const previousVerdictAndDiff = (b) => previousVerdictAndDiffOf(ctx, b);
  /** @type {DeckDeps['versionsButton']} */
  const versionsButton = (b) => versionsButtonOf(ctx, b);
  /** @type {DeckDeps['historyDialog']} */
  const historyDialog = (id) => historyDialogOf(ctx, id);
  /** @type {DeckDeps['mediaViewer']} */
  const mediaViewer = (b) => mediaViewerOf(ctx, b);
  /** @type {DeckDeps['fullScreen']} */
  const fullScreen = (b) => fullScreenOf(ctx, b);
  Object.assign(ctx, { drawCenter, header, chooseHeader, sectionAttachment, sectionBody, blockActions, blockMenuButton, propositionsMark, previousVerdictAndDiff, versionsButton, historyDialog, mediaViewer, fullScreen });





  // -- proposals (v65 server)








  return { drawCenter, header, chooseHeader, sectionAttachment, sectionBody, blockActions, propositionsMark, previousVerdictAndDiff, versionsButton, historyDialog, mediaViewer, fullScreen };
}
