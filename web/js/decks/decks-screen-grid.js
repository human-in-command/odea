/*
 * Odea v2 — decks-screen-grid.js: list/grid view switching, thumbnail preview cards,
 * desktop grid, and mobile grid rendering extracted from decks-screen.js.
 */

import { clear, h, when } from '../core/core.js';
import { authorName, renderMermaid } from '../messages/messages.js';
import { icon, thumbnail } from '../attachments/attachments.js';
import { rendered } from '../attachments/attachments-pure.js';
import { tn, tp } from '../i18n/i18n-pure.js';
import {
  summary, attachmentKey, accounts, isSection, filterId, summaryLabel, accountLabel,
  remarksLabel, blockSign, filteredView, fileOf, proposalsLabel, openOnesOf,
  textPreview, gridColumns, keepView, decideRestLabel,
} from './decks-pure.js';
import { STATUS_ICON, ic, localStorage, shortName } from './decks-screen-shared.js';

/** @typedef {import('./decks-screen-shared.js').DeckBlock} DeckBlock */
/** @typedef {import('./decks-screen-shared.js').DeckView} DeckView */

/** @typedef {import('./decks-screen-shared.js').DeckDeps} DeckDeps */

/** @typedef {import('./decks-screen-shared.js').Forwarded} Forwarded */

/**
 * What `createDeckGrid` receives, and what its functions share.
 * @typedef {Pick<DeckDeps, 'state' | 'tid' | 'center' | 'stack' | 'mToggle' | 'mProg' | 'mSom' | 'mSec' | 'filterM' | 'actionsM' | 'brs' | 'renders' | 'choice' | 'words' | 'isNatureReading' | 'modeDoc' | 'setCurrent' | 'choose' | 'draw' | 'updateHelp' | 'banner' | 'draftBanner' | 'header' | 'pill' | 'note' | 'decision' | 'propositionsMark' | 'visible' | 'aShow' | 'openSheet'>} DeckGridArgs
 * @typedef {DeckGridArgs & { setView: (...args: Parameters<((a0: string, a1: boolean) => void)>) => ReturnType<typeof setViewOf>,
 *   openInList: (...args: Parameters<((a0: number) => void)>) => ReturnType<typeof openInListOf>,
 *   gridSummary: (...args: Parameters<(() => void)>) => ReturnType<typeof gridSummaryOf>,
 *   thumbnailPreview: (...args: Parameters<((a0: DeckBlock) => void)>) => ReturnType<typeof thumbnailPreviewOf>,
 *   blockThumbnail: (...args: Parameters<((a0: DeckBlock) => void)>) => ReturnType<typeof blockThumbnailOf>,
 *   drawGrid: (...args: Parameters<((a0: DeckView, a1: HTMLElement) => void)>) => ReturnType<typeof drawGridOf>,
 *   gridGroups: (...args: Parameters<(() => void)>) => ReturnType<typeof gridGroupsOf>,
 *   viewsColumns: (...args: Parameters<(() => void)>) => ReturnType<typeof viewsColumnsOf>,
 *   drawMobileGrid: (...args: Parameters<((a0: DeckView) => void)>) => ReturnType<typeof drawMobileGridOf> }} DeckGridCtx
 */

/**
 * Change view; `keep`: the person's choice (toggle, G), not opening a block in the list
 * from its thumbnail.
 * @param {DeckGridCtx} ctx
 * @param {string} view
 * @param {boolean} keep
 */
function setViewOf(ctx, view, keep) {
  const { state, center, stack, isNatureReading, modeDoc, draw, updateHelp } = ctx;
  if (view === 'planche' || view === tp('te.sc_list')) {
    state.forcedMode = 'planche';
    state.view = tp('te.sc_list');
    if (keep) keepView(localStorage(), tp('te.sc_list'));
  } else if (view === tp('te.sc_grid') && !isNatureReading()) {
    state.forcedMode = tp('te.sc_grid');
    state.view = tp('te.sc_grid');
    if (keep) keepView(localStorage(), tp('te.sc_grid'));
  }
  if (modeDoc() === tp('te.sc_grid') && state.mode === 'mobile') state.filter = 'tout';
  state.atEnd = false;
  updateHelp();
  draw(true);
  const id = state.current;
  const el = id !== null ? (state.mode === 'mobile' ? stack : center).querySelector(`[data-bloc="${id}"]`) : null;
  if (el && el.scrollIntoView && state.mode === 'bureau') el.scrollIntoView({ block: 'nearest' });
}

/**
 * Open a block in the list from its thumbnail (Enter, double click, tap).
 * @param {DeckGridCtx} ctx
 * @param {number} id
 */
function openInListOf(ctx, id) {
  const { setCurrent, choose, setView } = ctx;
  setCurrent(id);
  setView(tp('te.sc_list'), false);
  choose(id, true);
}

/**
 * The summary at the head of the grid: decided / total, the bar, and what each choice
 * says.
 * @param {DeckGridCtx} ctx
 */
function gridSummaryOf(ctx) {
  const { state, mToggle, choice } = ctx;
  const ch = choice();
  const b = summary(state.blocks, ch);
  const shares = [...ch.map((c) => accountLabel(c.key, b.counts[filterId(c.key)], ch)), accountLabel('commente', b.counts.commente, ch)];
  return h('div', { class: 'trv-g-summary' },
    h('b', { class: 'trv-g-summary-n' }, summaryLabel(b), h('small', { text: tp(b.total > 1 ? 'te.blocks_decided_many' : 'te.blocks_decided_one') })),
    h('div', { class: 'trv-prog', role: 'img', 'aria-label': tn('trv.blocks_decided_of', b.decided, { total: b.total }) },
      b.parts.map((p) => h('i', { class: p.cssClass, style: `width:${p.pct}%` }))),
    h('span', { class: 'trv-g-summary-d' }, state.mode === 'mobile' ? null : `${shares.join(' · ')} · `,
      h('b', { text: accountLabel('to_review', b.counts.to_review, ch) })),
    state.mode === 'mobile' ? mToggle : null);
}

/**
 * The face of a thumbnail: the image (m thumbnail), page 1 of a PDF, the start of a text;
 * its kind top left.
 * @param {DeckGridCtx} ctx
 * @param {DeckBlock} b
 */
function thumbnailPreviewOf(ctx, b) {
  const { tid, renders } = ctx;
  // an attachment block carries its file; the empty object only guards a malformed one
  const p = /** @type {import('./decks-blocks-pure.js').DeckAttachment} */ (b.attachment || {});
  if (b.type !== 'attachment') {
    const a = textPreview(b);
    return h('div', { class: 'trv-v-ap md' }, h('span', { class: 'trv-v-genre', text: tp('te.kind_text') }),
      a.title ? h('b', { text: a.title }) : null, h('p', { text: a.excerpt }));
  }
  return renders.take(`g${attachmentKey(b)}`, () => {
    const image = /^image\//.test(p.type || '') && !p.deleted;
    const pdf = p.type === 'application/pdf' && !p.deleted;
    // a video shows its server thumbnail and the play sign; a sound, its speaker; both
    // play with the block open
    const media = p.deleted ? null : rendered(fileOf(p));
    const video = media === 'video';
    const kind = p.deleted ? tp('docs.st_deleted') : image ? String(p.type).replace('image/', '').replace('jpeg', 'jpg') : pdf ? 'pdf'
      : video ? tp('te.kind_video') : media === 'audio' ? 'audio' : p.type === 'application/zip' ? 'zip' : tp('docs.file_noun');
    const ap = h('div', { class: `trv-v-ap ${image || pdf || video ? 'img' : 'file'}${video ? ' vid' : ''}` }, h('span', { class: 'trv-v-genre', text: kind }));
    if (image || pdf || video) {
      const img = h('img', { class: 'trv-v-img', alt: '', draggable: 'false' });
      ap.appendChild(img);
      if (video) ap.appendChild(h('span', { class: 'pfc-reading', 'aria-hidden': 'true' }, icon('lecture', '22')));
      thumbnail(tid, p.id, 'm', 1).then((/** @type {string} */ u) => { img.src = u; ap.classList.add('pret'); }, () => {
        if (video) { img.remove(); return; }
        ap.classList.replace('img', 'file');
        img.remove();
        ap.appendChild(icon(pdf ? 'pdf' : 'fichier', '28'));
      });
    } else {
      ap.append(icon(kind === 'zip' ? 'archive' : kind === 'audio' ? 'audio' : 'fichier', '28'), h('span', { class: 'trv-v-name', text: p.name || 'fichier' }));
    }
    return ap;
  });
}

/**
 * A thumbnail: its status as a tag (choice color) and edge, discarded dimmed; the chosen
 * thumbnail carries the decision buttons of the list and the remark (desktop).
 * @param {DeckGridCtx} ctx
 * @param {DeckBlock} b
 */
function blockThumbnailOf(ctx, b) {
  const { state, brs, choice, choose, pill, note, decision, propositionsMark, openInList, thumbnailPreview } = ctx;
  const ch = choice();
  const s = b.archived ? { key: 'archive', label: tp('te.archived_cap') } : (blockSign(b, ch) || { key: 'to_review', label: tp('trv.st_to_see') });
  const chosen = b.id === state.current && state.sectionHeader === null;
  const n = (b.remarks || []).length;
  const np = openOnesOf(b).length;
  // a text carries its title at the head of the thumbnail; an attachment, its caption at
  // the foot
  const signs = [
    np && !b.archived ? h('span', { class: 'trv-v-prop', title: proposalsLabel(np), 'aria-label': proposalsLabel(np) }, ic('proposition'), String(np)) : null,
    n ? h('span', { class: 'trv-v-rq', 'aria-label': remarksLabel(n) }, ic('bulle'), String(n)) : null,
    brs.has(b.id) ? h('i', { class: 'trv-rq-br', title: tp('te.unsent_remark_tip') }) : null];
  const sig = h('span', { class: 'trv-v-s', text: `${authorName(b.author)} · ${when(b.modified_at || b.created_at)} · v${b.version}` });
  const art = h('article', { class: `trv-v st-${s.key}${chosen ? ' foc' : ''}${b.status === 'discarded' && !b.archived ? ' ecarte' : ''}${b.archived ? ' archive' : ''}`,
    dataset: { bloc: b.id, f: `c${b.id}` }, tabindex: '-1', 'aria-label': `${tp('te.block_n', { id: b.id })}, ${s.label.toLowerCase()}` },
  h('div', { class: 'trv-v-frame' }, thumbnailPreview(b),
    h('span', { class: `trv-v-st st-${s.key}` }, STATUS_ICON[s.key] ? ic(STATUS_ICON[s.key]) : pill(s.key), h('span', { class: 'trv-v-st-l', text: s.label })),
    h('span', { class: 'trv-num trv-v-num', text: `#${b.id}` })),
  h('div', { class: 'trv-v-p' },
    b.type === 'attachment' ? [h('div', { class: 'trv-v-t' }, h('b', { text: shortName(b) }), signs), sig]
      : h('div', { class: 'trv-v-t' }, sig, signs),
    chosen && state.mode === 'bureau' ? [note(b), decision(b), np ? h('div', { class: 'trv-v-g' }, propositionsMark(b)) : null] : null));
  art.addEventListener('click', (/** @type {MouseEvent} */ ev) => {
    if (/** @type {Element} */ (ev.target).closest('button, a')) return;
    if (state.mode === 'mobile') openInList(b.id); else choose(b.id, false);
  });
  art.addEventListener('dblclick', (/** @type {MouseEvent} */ ev) => {
    if (/** @type {Element} */ (ev.target).closest('button, a') || state.mode !== 'bureau') return;
    openInList(b.id);
  });
  return art;
}

/**
 * The grid in `zone`: the summary, then sections as full-width intertitles and their
 * thumbnails.
 * @param {DeckGridCtx} ctx
 * @param {DeckView} v
 * @param {HTMLElement} zone
 */
function drawGridOf(ctx, v, zone) {
  const { state, words, banner, draftBanner, header, gridSummary, blockThumbnail } = ctx;
  const scroll = zone.scrollTop;
  clear(zone);
  zone.appendChild(gridSummary());
  if (!state.blocks.length) {
    zone.appendChild(h('p', { class: 'faint trv-empty', text: tp('te.no_blocks_yet', { ce: words().Ce }) }));
    return;
  }
  for (const ban of [banner(v), draftBanner(v)]) if (ban) zone.appendChild(ban);
  const g = h('div', { class: 'trv-grid', style: `--cols:${gridColumns(state.mode)}` });
  for (const s of v.sections) {
    if (s.head) g.appendChild(h('div', { class: 'trv-g-title' }, header(s.head, s)));
    for (const b of s.blocks) g.appendChild(isSection(b) ? h('div', { class: 'trv-g-title' }, header(b)) : blockThumbnail(b));
  }
  zone.appendChild(g);
  zone.scrollTop = scroll;
  renderMermaid();
}

/**
 * The thumbnail ids of each section, for the arrows.
 * @param {DeckGridCtx} ctx
 */
function gridGroupsOf(ctx) {
  const { visible } = ctx;
  return visible().sections.map((s) => s.blocks.filter((b) => !isSection(b)).map((b) => b.id));
}

/**
 * The columns the grid shows (fewer on a narrow desktop).
 * @param {DeckGridCtx} ctx
 */
function viewsColumnsOf(ctx) {
  const { state, center, stack } = ctx;
  const g = (state.mode === 'mobile' ? stack : center).querySelector('.trv-grid');
  const n = g ? getComputedStyle(g).gridTemplateColumns.split(' ').filter(Boolean).length : 0;
  return n || gridColumns(state.mode);
}

/**
 * The phone in grid: two columns, status as an icon; at the bottom, the discussion and
 * "Decide the N to see", which switches to cards.
 * @param {DeckGridCtx} ctx
 * @param {DeckView} v
 */
function drawMobileGridOf(ctx, v) {
  const { state, stack, mProg, mSom, mSec, filterM, actionsM, choice, words, banner, draftBanner, aShow, openSheet, setView, drawGrid } = ctx;
  mProg.hidden = true;
  mSom.hidden = true;
  mSec.hidden = true;
  clear(mSec);
  const ban = [banner(v), draftBanner(v)].filter(Boolean);
  clear(filterM);
  filterM.hidden = true;
  stack.dataset.bloc = '';
  drawGrid({ ...v }, stack);
  if (ban.length) stack.insertBefore(h('div', { class: 'trv-g-ban' }, ban), stack.children[1] || null);
  const n = (state.remarks || []).length;
  const remainder = accounts(aShow(), choice()).to_review;
  const bDisc = h('button', { class: 'btn trv-m-disc', type: 'button', dataset: { f: 'o-disc' }, 'aria-label': `${tp('te.disc_of', { du: words().du })} : ${remarksLabel(n)}` },
    ic('bulle'), h('span', { text: n ? `${tp('te.discussion')} · ${n}` : tp('te.discussion') }));
  bDisc.addEventListener('click', () => { state.target = null; state.composerSig = ''; openSheet(true); });
  const bTr = h('button', { class: 'btn primary trv-m-decide', type: 'button', dataset: { f: 'o-trancher' } },
    h('span', { text: decideRestLabel(remainder) }));
  bTr.addEventListener('click', () => {
    state.filter = remainder ? 'to_review' : 'tout';
    const first = filteredView(aShow(), state.filter, choice()).cards[0];
    state.lastChosen = null;
    state.current = first ? first.id : null;
    setView(tp('te.sc_list'), false);
  });
  clear(actionsM).append(h('div', { class: 'trv-g-footer' }, bDisc, bTr));
}

/** @param {DeckGridArgs} deps */
export function createDeckGrid({
  state, tid, center, stack, mToggle, mProg, mSom, mSec, filterM, actionsM,
  brs, renders, choice, words, isNatureReading, modeDoc, setCurrent, choose,
  draw, updateHelp, banner, draftBanner, header, pill, note, decision,
  propositionsMark, visible, aShow, openSheet,
}) {
  // the methods join just below
  const ctx = /** @type {DeckGridCtx} */ ({ state, tid, center, stack, mToggle, mProg, mSom, mSec, filterM, actionsM, brs, renders, choice, words, isNatureReading, modeDoc, setCurrent, choose, draw, updateHelp, banner, draftBanner, header, pill, note, decision, propositionsMark, visible, aShow, openSheet });
  /** @type {Forwarded} */
  const setView = (view, keep) => setViewOf(ctx, view, keep);
  /** @type {DeckGridCtx['openInList']} */
  const openInList = (id) => openInListOf(ctx, id);
  /** @type {DeckGridCtx['gridSummary']} */
  const gridSummary = () => gridSummaryOf(ctx);
  /** @type {DeckGridCtx['thumbnailPreview']} */
  const thumbnailPreview = (b) => thumbnailPreviewOf(ctx, b);
  /** @type {DeckGridCtx['blockThumbnail']} */
  const blockThumbnail = (b) => blockThumbnailOf(ctx, b);
  /** @type {DeckGridCtx['drawGrid']} */
  const drawGrid = (v, zone) => drawGridOf(ctx, v, zone);
  /** @type {DeckGridCtx['gridGroups']} */
  const gridGroups = () => gridGroupsOf(ctx);
  /** @type {DeckGridCtx['viewsColumns']} */
  const viewsColumns = () => viewsColumnsOf(ctx);
  /** @type {DeckGridCtx['drawMobileGrid']} */
  const drawMobileGrid = (v) => drawMobileGridOf(ctx, v);
  Object.assign(ctx, { setView, openInList, gridSummary, thumbnailPreview, blockThumbnail, drawGrid, gridGroups, viewsColumns, drawMobileGrid });









  return { setView, openInList, drawGrid, gridGroups, viewsColumns, drawMobileGrid };
}
