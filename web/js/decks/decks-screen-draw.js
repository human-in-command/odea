/*
 * Odea v2 — the user's interface, decks-screen-draw.js:
 * the drawing of the deck screen: focus kept across a redraw, the draft banners, the top of the screen, the menu and its actions, the filters, and the rendering of the three zones.
 *
 * Native ES module, no build tool; entry point and loading rules: decks-screen.js.
 */

import { clear, h } from '../core/core.js';
import { authorName, renderText } from '../messages/messages.js';
import { readableSize, SIZE_MAX } from '../attachments/attachments-pure.js';
import { pageCategory, isAttachedDocument } from '../documents/documents-pure.js';
import { attachedThreadsList } from '../documents/documents-paths-pure.js';
import { filterBanner, currentBlock, hiddenDrafts, statusClass, textKey, accounts, panelContents, filtersOf, usefulFilters, keptBeforeFilter, keptRenders, leftToReview } from './decks-pure.js';
import { tp } from '../i18n/i18n-pure.js';
import { openOnesOf } from './decks-pure.js';
import { maxDocumentVersion } from './decks-pure.js';

/** @typedef {import('./decks-screen-shared.js').DeckView} DeckView */
/** @typedef {import('./decks-screen-shared.js').DeckDeps} DeckDeps */
/** @typedef {import('./decks-screen-shared.js').FocusWanted} FocusWanted */

/**
 * What `createDeckDraw` receives, and what its functions share.
 * @typedef {Pick<DeckDeps, 'local' | 'isPastRound' | 'state' | 'modeDoc' | 'boardCols' | 'laidOut' | 'choice' | 'brs' | 'left' | 'center' | 'stack' | 'actionsM' | 'mSom' | 'bModal' | 'hostName' | 'composition' | 'docId' | 'signalDoc' | 'drawActions' | 'drawAnswer' | 'visible' | 'drawBack' | 'updateHelp' | 'drawLeft' | 'drawCenter' | 'drawMobile' | 'paintCardPassages' | 'drawRemarks' | 'title' | 'onTitle' | 'words' | 'thread' | 'colsBar' | 'sizeBar' | 'bDiff' | 'isNatureReading' | 'seg' | 'aShow' | 'segG' | 'choose' | 'openSheet' | 'focusInput' | 'bMenu' | 'menu' | 'menuCtrl' | 'read' | 'canWrite' | 'chooseFiles' | 'detachAction' | 'confirmArchiver' | 'canFile' | 'sectionDialog' | 'openThread' | 'togglePin' | 'listAction' | 'goNext' | 'reclassify'>} DeckDrawArgs
 * @typedef {DeckDrawArgs & Pick<DeckDeps, 'renderedText' | 'draw' | 'banner' | 'draftBanner'> & { renderedZones: HTMLElement[], renders: DeckDeps['renders'],
 *   fingerprint: (...args: Parameters<(() => void)>) => ReturnType<typeof fingerprintOf>,
 *   focusKey: (...args: Parameters<(() => void)>) => ReturnType<typeof focusKeyOf>,
 *   setFocus: (...args: Parameters<((a0: FocusWanted | null, a1: boolean) => void)>) => ReturnType<typeof setFocusOf>,
 *   syncLiveDrafts: (...args: Parameters<(() => void)>) => ReturnType<typeof syncLiveDraftsOf>,
 *   updateRest: (...args: Parameters<(() => void)>) => ReturnType<typeof updateRestOf>,
 *   drawTop: (...args: Parameters<(() => void)>) => ReturnType<typeof drawTopOf>,
 *   filters: (...args: Parameters<((a0: Record<string, number>, a1: () => void) => void)>) => ReturnType<typeof filterButtonsOf>,
 *   returnValue: (...args: Parameters<((a0: number) => void)>) => ReturnType<typeof returnValueOf>,
 *   drawMenu: (...args: Parameters<(() => void)>) => ReturnType<typeof drawMenuOf>,
 *   menuActions: (...args: Parameters<(() => void)>) => ReturnType<typeof menuActionsOf>,
 *   setFilter: (...args: Parameters<((a0: string) => void)>) => ReturnType<typeof setFilterOf> }} DeckDrawCtx
 */

/** @param {ReturnType<typeof import('../core/menu.js').bindMenu>} menuCtrl @param {HTMLElement} bMenu @param {HTMLElement} menu @param {boolean} isOpen */
function syncMenuOpenState(menuCtrl, bMenu, menu, isOpen) {
  if (!isOpen) {
    if (menuCtrl.isOpen()) menuCtrl.close(false);
    bMenu.setAttribute('aria-expanded', 'false');
    menu.hidden = true;
    return false;
  }
  if (!menuCtrl.isOpen()) menuCtrl.open({ focus: false });
  bMenu.setAttribute('aria-expanded', 'true');
  menu.hidden = false;
  return true;
}

/** @param {string} status */
function pill(status) {
  return h('span', { class: `trv-sd st-${status === 'none' ? 'none' : statusClass(status)}`, 'aria-hidden': 'true' });
}

/**
 * @param {DeckDrawCtx} ctx
 */
function fingerprintOf(ctx) {
  const { local, isPastRound, state, modeDoc, boardCols, laidOut, choice, brs } = ctx;
  return [local.threadState || '', isPastRound() ? 1 : 0, state.filter, state.sinceFeedback ? 1 : 0, modeDoc(), boardCols(), laidOut() ? 1 : 0, state.hideDiff ? 1 : 0, [...state.openInputs].join('.'), choice().map((c) => c.key).join(','), state.archives, state.doc && state.doc.archived_at ? 1 : 0, state.current, state.lastChosen, state.sectionHeader, state.target, state.mode, state.atEnd, state.later.size, [...state.openRemarks].join('.'),
    (state.remarks || []).map((r) => `${r.id}${r.resolved_at ? 'r' : ''}`).join(','), state.remarksError ? 1 : 0, ...state.blocks.map((b) =>
    `${b.id}:${b.version}:${b.beside ? 1 : 0}:${b.status}:${b.previous_verdict ? b.previous_verdict.version : ''}:${b.archived ? 1 : 0}:${(b.remarks || []).length}:${state.notes.get(b.id) || ''}:${state.sending.has(b.id) ? 1 : 0}:${brs.has(b.id) ? 1 : 0}:${openOnesOf(b).join('.')}`)].join('|');
}

/**
 * @param {DeckDrawCtx} ctx
 */
function focusKeyOf(ctx) {
  const { state, renderedZones } = ctx;
  const a = document.activeElement;
  if (!a || !renderedZones.some((z) => z.contains(a))) return null;
  const el = /** @type {HTMLElement|null} */ (a.closest('[data-f]'));
  if (!el) return null;
  const c = /** @type {HTMLElement|null} */ (el.closest('.trv-card, .trv-trow'));
  const txt = (el.tagName === 'TEXTAREA' || el.tagName === 'INPUT') ? /** @type {HTMLTextAreaElement|HTMLInputElement} */ (el) : null;
  return {
    f: el.dataset.f,
    repli: c && c !== el ? c.dataset.f : (state.current !== null ? `c${state.current}` : null),
    selStart: txt && typeof txt.selectionStart === 'number' ? txt.selectionStart : null,
    selEnd: txt && typeof txt.selectionEnd === 'number' ? txt.selectionEnd : null,
  };
}

// Focus never scrolls by itself (Chrome centers the element): at most "nearest", and not
// for a mouse action.
/**
 * @param {DeckDrawCtx} ctx
 * @param {FocusWanted | null} target
 * @param {boolean} scroll
 */
function setFocusOf(ctx, target, scroll) {
  const { hostName } = ctx;
  if (!target) return;
  const found = (/** @type {string | null | undefined} */ f) => (f ? /** @type {HTMLInputElement | null} */ (hostName.querySelector(`[data-f="${f}"]`)) : null);
  let el = found(target.f);
  if (!el || el.disabled || el.offsetParent === null) el = found(target.repli);
  if (!el || el === document.activeElement) return;
  el.focus({ preventScroll: true });
  if (target.selStart !== null && target.selStart !== undefined && typeof el.setSelectionRange === 'function') {
    try { el.setSelectionRange(target.selStart, target.selEnd ?? target.selStart); } catch (e) {}
  }
  if (scroll && target.defiler !== false && el.scrollIntoView) el.scrollIntoView({ block: 'nearest' });
}

/**
 * Flush any modified block or document textarea values into drafts before a DOM re-render.
 * @param {DeckDrawCtx} ctx
 */
function syncLiveDraftsOf(ctx) {
  const { state, brs, hostName, composition, docId } = ctx;
  for (const ta of /** @type {NodeListOf<HTMLTextAreaElement & { _lastVal?: string }>} */ (hostName.querySelectorAll('textarea[data-bloc]'))) {
    const bid = Number(ta.dataset.bloc);
    if (Number.isFinite(bid) && ta.value !== ta._lastVal) {
      ta._lastVal = ta.value;
      brs.keep(bid, ta.value);
    }
  }
  const compTa = /** @type {(HTMLTextAreaElement & { _lastVal?: string }) | null} */ (composition.querySelector('textarea.trv-composition-text'));
  if (compTa && compTa.value !== compTa._lastVal) {
    compTa._lastVal = compTa.value;
    if (state.target != null) brs.keep(state.target, compTa.value);
    else brs.keepDocument(docId, compTa.value);
  }
}

/**
 * @param {DeckDrawCtx} ctx
 * @param {number} id
 * @param {string | undefined} text
 * @param {string} cssClass
 */
function renderedTextOf(ctx, id, text, cssClass) {
  const { renders } = ctx;
  // an absent text renders as empty; `take` returns what the builder made: an element
  return /** @type {Node} */ (renders.take(textKey(id, cssClass, /** @type {string} */ (text)),
  () => h('div', { class: cssClass }, renderText(text))));
}

/**
 * The breadcrumb sign follows each decision and remark, without rereading the document.
 * @param {DeckDrawCtx} ctx
 */
function updateRestOf(ctx) {
  const { state, signalDoc } = ctx;
  const n = leftToReview(state.doc, state.blocks);
  if (n === null || !state.doc || n === state.doc.to_review) return;
  state.doc = { ...state.doc, to_review: n };
  signalDoc();
}

// -- rendering
/**
 * @param {DeckDrawCtx} ctx
 * @param {boolean} [force]
 */
function drawOf(ctx, force) {
  const { state, boardCols, center, stack, hostName, drawActions, drawAnswer, visible, drawBack, updateHelp, drawLeft, drawCenter, drawMobile, paintCardPassages, drawRemarks, fingerprint, focusKey, setFocus, syncLiveDrafts, updateRest, drawTop, renders } = ctx;
  syncLiveDrafts();
  updateRest();
  drawActions();
  hostName.classList.toggle('board-multi', state.mode === 'bureau' && boardCols() > 1);
  const v = visible();
  const list = v.cards.map((b) => b.id);
  state.current = currentBlock(list, state.current, state.lastChosen);
  const sig = fingerprint();
  drawBack();
  drawTop();
  updateHelp();
  const wanted = state.focus;
  state.focus = null;
  // the answer reads the chosen panel and the cards in view: drawn once both are settled
  if (!force && sig === state.sig) { drawAnswer(); setFocus(wanted, true); return; }
  const before = focusKey();
  state.sig = sig;
  renders.render(() => { if (state.mode === 'bureau') { drawLeft(); drawCenter(v); } else drawMobile(v); });
  paintCardPassages(state.mode === 'bureau' ? center : stack);
  drawRemarks();
  drawAnswer();
  setFocus(wanted || before, !!wanted);
}

/**
 * @param {DeckDrawCtx} ctx
 */
function drawTopOf(ctx) {
  const { state, laidOut, choice, title, onTitle, words, thread, colsBar, sizeBar, bDiff, isNatureReading, seg, aShow, segG, filters } = ctx;
  const d = state.doc;
  if (!d) return;
  title.textContent = d.title;
  title.title = d.title;
  const vmax = maxDocumentVersion(state.blocks);
  onTitle.textContent = [`${words().Noun} #${d.id}${vmax > 1 ? ` · v${vmax}` : ''}`, thread && thread.subject, d.owner && authorName(d.owner)]
    .filter(Boolean).join(' · ');
  colsBar.hidden = true;
  const hasImages = (state.blocks || []).some((b) => b && b.type === 'attachment');
  sizeBar.hidden = laidOut() || !hasImages || state.mode !== 'bureau';
  bDiff.hidden = !(vmax > 1);
  bDiff.classList.toggle('on', !state.hideDiff);
  if (isNatureReading()) { seg.hidden = true; return; }
  seg.hidden = false;
  const c = accounts(aShow(), choice());
  const sigSeg = `${state.filter}|${JSON.stringify(filtersOf(choice()))}|${JSON.stringify(c)}`;
  if (seg.dataset.sig === sigSeg) return;
  seg.dataset.sig = sigSeg;
  clear(segG).append(...filters(c, () => {}));
}

/**
 * The buttons of the "Show" selector (header on desktop, menu on phones).
 * @param {DeckDrawCtx} ctx
 * @param {Record<string, number>} c
 * @param {() => void} before
 */
function filterButtonsOf(ctx, c, before) {
  const { state, choice, setFilter } = ctx;
  return usefulFilters(filtersOf(choice()), c, state.filter).map(([key, lib]) => {
    const b = h('button', { class: `trv-filter${state.filter === key ? ' on' : ''}`, type: 'button',
      'aria-pressed': String(state.filter === key), dataset: { filtre: key }, title: tp('te.show_filter_tip', { lib: lib.toLowerCase() }) },
    h('span', { text: lib }), h('b', { class: 'trv-chip-n', text: String(c[key]) }));
    b.addEventListener('click', () => { before(); setFilter(key); });
    return b;
  });
}

/**
 * The banner of the set filter: what it shows, or why nothing, and "Show all".
 * @param {DeckDrawCtx} ctx
 * @param {DeckView} v
 */
function bannerOf(ctx, v) {
  const { state, choice, aShow, setFilter } = ctx;
  const x = filterBanner(state.filter, v.cards.length, accounts(aShow(), choice()).tout, filtersOf(choice()));
  if (!x) return null;
  const b = h('button', { class: 'btn trv-bandeau-b', type: 'button', text: x.action });
  b.addEventListener('click', () => setFilter('tout'));
  return h('div', { class: `trv-banner${x.empty ? ' vide' : ''}`, role: 'status' }, h('span', { text: x.text }), b);
}

/**
 * The banner of a draft waiting on a block the filter hides: "Go back to it" removes the
 * filter and opens that block with its input.
 * @param {DeckDrawCtx} ctx
 * @param {DeckView} v
 */
function draftBannerOf(ctx, v) {
  const { state, brs, returnValue } = ctx;
  const x = hiddenDrafts(state.filter, v.cards.flatMap(panelContents).map((b) => b.id), state.blocks.map((b) => b.id), brs.blocks());
  if (!x) return null;
  const b = h('button', { class: 'btn trv-bandeau-b', type: 'button', text: x.action, dataset: { f: 'revenir' },
    'aria-label': tp('te.back_block_aria', { id: x.id }) });
  // block ids are numbers; the draft keys of a hidden block are its numeric id
  b.addEventListener('click', () => returnValue(/** @type {number} */ (x.id)));
  return h('div', { class: 'trv-banner trv-banner-br', role: 'status' }, h('span', { text: x.text }), b);
}

/**
 * @param {number} id
 * @param {DeckDrawCtx} ctx
 * @param {number} id
 */
function returnValueOf(ctx, id) {
  const { state, choose, openSheet, focusInput } = ctx;
  state.sinceFeedback = false;
  state.filter = 'tout';
  state.atEnd = false;
  choose(id, true);
  if (state.mode === 'mobile') openSheet(true); else focusInput();
}

/**
 * @param {DeckDrawCtx} ctx
 */
function drawMenuOf(ctx) {
  const { state, choice, words, thread, aShow, bMenu, menu, menuCtrl, read, canWrite, chooseFiles, detachAction, confirmArchiver, canFile, sectionDialog, filters, drawMenu, menuActions } = ctx;
  if (!syncMenuOpenState(menuCtrl, bMenu, menu, state.menu)) return;
  const arch = h('button', { class: `chip trv-arch${state.archives ? ' on' : ''}`, type: 'button', role: 'menuitem', 'aria-pressed': String(state.archives),
    text: state.archives ? tp('te.hide_archived') : tp('te.show_archived') });
  arch.addEventListener('click', () => { state.archives = !state.archives; state.menu = false; drawMenu(); read(); });
  const mFilters = state.mode === 'mobile' ? h('div', { class: 'trv-menu-filters' },
    h('span', { class: 'trv-seg-l', text: tp('te.show') }),
    h('div', { class: 'trv-seg-g', role: 'group', 'aria-label': tp('te.show_blocks_aria') },
      filters(accounts(aShow(), choice()), () => { state.menu = false; drawMenu(); }))) : null;
  // add a file to the document (on phones, the only access)
  const addition = canWrite() ? h('button', { class: 'chip trv-arch trv-ajout-m', type: 'button', role: 'menuitem', text: tp('te.add_file_dots'),
    title: tp('te.add_file_tip', { au: words().au, max: readableSize(SIZE_MAX) }) }) : null;
  if (addition) addition.addEventListener('click', () => { state.menu = false; drawMenu(); chooseFiles(); });
  // "Archive" becomes "Archive for everyone…", confirmed on the origin thread;
  // on an attached thread, replace it with "Detach from this thread".
  const attached = isAttachedDocument(state.doc);
  const archiver = attached
    ? h('button', { class: 'chip trv-arch', type: 'button', role: 'menuitem', text: tp('docs.detach_from_thread'),
      title: tp('docs.detach_tip') })
    : (canWrite() ? h('button', { class: 'chip trv-arch', type: 'button', role: 'menuitem', text: tp('dt.archive_all_dots'),
      title: tp('te.arch_all_tip', { le: words().Le }) }) : null);
  if (archiver) archiver.addEventListener('click', () => (attached ? detachAction(null) : confirmArchiver()));
  // add a section, where one is
  const section = canFile() ? h('button', { class: 'chip trv-arch', type: 'button', role: 'menuitem', text: tp('te.add_section_dots'),
    title: tp('te.add_section_tip') }) : null;
  if (section) section.addEventListener('click', () => { state.menu = false; drawMenu(); sectionDialog(); });
  clear(menu).append(...[...menuActions(), sharedInMenu(state, drawMenu, detachAction), mFilters, section, addition, archiver, arch].filter(Boolean));
}

/**
 * On a phone, the threads the document is shared in, with their links and Detach (the banner of a computer).
 * @param {import('./decks-screen-work.js').DeckState} state
 * @param {() => void} drawMenu
 * @param {(targetThread: number | null) => unknown} detachAction
 */
function sharedInMenu(state, drawMenu, detachAction) {
  const shared = state.mode === 'mobile' && state.doc ? attachedThreadsList(state.doc) : [];
  if (!shared.length) return null;
  return h('div', { class: 'trv-menu-shared' },
    h('span', { class: 'trv-seg-l', text: tp('docs.shared_in_label') }),
    ...shared.map((link) => {
      const subj = link.thread_subject ? ` ${link.thread_subject}` : '';
      const ro = link.access_mode === 'read' ? ` (${tp('docs.attached_readonly')})` : '';
      const detach = h('button', { class: 'chip trv-arch', type: 'button', role: 'menuitem', text: tp('docs.detach_btn'),
        title: tp('docs.detach_target_tip', { id: link.thread_id }) });
      detach.addEventListener('click', () => { state.menu = false; drawMenu(); detachAction(Number(link.thread_id)); });
      return h('div', { class: 'trv-menu-shared-l' },
        h('a', { href: `/threads/${link.thread_id}`, text: `#${link.thread_id}${subj}${ro}` }), detach);
    }));
}

/**
 * the list actions in the ⋯ menu: those the phone bar does not show, Mark "new" again, Put
 * back in my list, It is a note / It is for me.
 * @param {DeckDrawCtx} ctx
 */
function menuActionsOf(ctx) {
  const { state, openThread, togglePin, listAction, goNext, reclassify, drawMenu } = ctx;
  const d = state.doc;
  if (!d || d.archived_at) return [];
  const cat = pageCategory(d);
  const filed = !!(state.human && state.human.state === 'filed');
  const tel = state.mode === 'mobile';
  const item = (/** @type {string} */ text, /** @type {string} */ help, /** @type {() => unknown} */ run) => {
    const b = h('button', { class: 'chip trv-arch trv-liste-m', type: 'button', role: 'menuitem', text: text, title: help });
    b.addEventListener('click', () => { state.menu = false; drawMenu(); run(); });
    return b;
  };
  const out = [];
  if (openThread()) {
    const ep = !!d.pinned_at;
    const bEp = item(ep ? tp('te.pinned_unpin') : tp('te.pin_in_thread'),
      ep ? tp('te.pin_on_touch_tip')
        : tp('de.pin_off_tip'),
      togglePin);
    bEp.classList.toggle('on', ep);
    bEp.setAttribute('aria-pressed', String(ep));
    out.push(bEp);
  }
  if (tel && cat === 'pour_toi' && !filed && state.next) {
    out.push(item(tp('te.next_btn'), tp('te.next_tip', { titre: state.next.title }), goNext));
  }
  if (filed) out.push(item(tp('dt.put_back'), tp('te.put_back_tip'), () => listAction('unfile')));
  if (cat !== 'trancher') {
    if (!filed && (!state.human || state.human.state !== 'new')) {
      out.push(item(tp('te.mark_new_quoted'), tp('te.mark_new_tip'), () => listAction('new')));
    }
    // a not-filed note already has "It's for me" in the bar
    if (cat !== 'note') out.push(item(tp('te.is_agent_note'), tp('te.is_agent_note_tip'), () => reclassify('agents')));
    else if (filed) out.push(item(tp('dt.is_for_me'), tp('te.for_me_tip'), () => reclassify('human')));
  }
  return out;
}

/**
 * Changing filter loses neither the chosen block nor its draft: the block comes back as
 * soon as a filter shows it; hidden, it stays on the right.
 */
/**
 * @param {string} key
 * @param {DeckDrawCtx} ctx
 * @param {string} key
 */
function setFilterOf(ctx, key) {
  const { state, draw } = ctx;
  state.lastChosen = keptBeforeFilter(state.current, state.lastChosen);
  state.filter = key;
  state.atEnd = false;
  state.current = state.lastChosen;
  draw();
}

/**
 * the drawing of the deck screen: focus kept across a redraw, the draft banners, the top of the screen, the menu and its actions, the filters, and the rendering of the three zones.
 * @param {DeckDrawArgs} deps
 */
export function createDeckDraw({
  local, isPastRound, state, modeDoc, boardCols, laidOut, choice, brs, left, center, stack, actionsM, mSom, bModal, hostName, composition, docId, signalDoc, drawActions, drawAnswer, visible, drawBack, updateHelp, drawLeft, drawCenter, drawMobile, paintCardPassages, drawRemarks, title, onTitle, words, thread, colsBar, sizeBar, bDiff, isNatureReading, seg, aShow, segG, choose, openSheet, focusInput, bMenu, menu, menuCtrl, read, canWrite, chooseFiles, detachAction, confirmArchiver, canFile, sectionDialog, openThread, togglePin, listAction, goNext, reclassify,
}) {
  // The heavy bodies of a block (loaded image, rendered Markdown and its diagrams) pass from
  // one rendering to the next: recreated, the scroll put back on the shortened column capped
  // out, then the browser's anchoring restarted it ("it goes up, it goes down").
  const renders = keptRenders();
  // the methods join just below
  const ctx = /** @type {DeckDrawCtx} */ ({ local, isPastRound, state, modeDoc, boardCols, laidOut, choice, brs, left, center, stack, actionsM, mSom, bModal, hostName, composition, docId, signalDoc, drawActions, drawAnswer, visible, drawBack, updateHelp, drawLeft, drawCenter, drawMobile, paintCardPassages, drawRemarks, title, onTitle, words, thread, colsBar, sizeBar, bDiff, isNatureReading, seg, aShow, segG, choose, openSheet, focusInput, bMenu, menu, menuCtrl, read, canWrite, chooseFiles, detachAction, confirmArchiver, canFile, sectionDialog, openThread, togglePin, listAction, goNext, reclassify,
    // -- focus: each element a rendering recreates carries a key (`data-f`); the element that
    // had focus gets it back after rendering (it used to fall back onto the page).
    // `etat.focus`: the target wanted by an action.
    renderedZones: [left, center, stack, actionsM, mSom, bModal],
    renders,
  });
  /** @type {DeckDrawCtx['fingerprint']} */
  const fingerprint = () => fingerprintOf(ctx);
  /** @type {DeckDrawCtx['focusKey']} */
  const focusKey = () => focusKeyOf(ctx);
  /** @type {DeckDrawCtx['setFocus']} */
  const setFocus = (target, scroll) => setFocusOf(ctx, target, scroll);
  /** @type {DeckDrawCtx['syncLiveDrafts']} */
  const syncLiveDrafts = () => syncLiveDraftsOf(ctx);
  /** @type {DeckDeps['renderedText']} */
  const renderedText = (id, text, cssClass) => renderedTextOf(ctx, id, text, cssClass);
  /** @type {DeckDrawCtx['updateRest']} */
  const updateRest = () => updateRestOf(ctx);
  /** @type {DeckDeps['draw']} */
  const draw = (force) => drawOf(ctx, force);
  /** @type {DeckDrawCtx['drawTop']} */
  const drawTop = () => drawTopOf(ctx);
  /** @type {DeckDrawCtx['filters']} */
  const filters = (c, before) => filterButtonsOf(ctx, c, before);
  /** @type {DeckDeps['banner']} */
  const banner = (v) => bannerOf(ctx, v);
  /** @type {DeckDeps['draftBanner']} */
  const draftBanner = (v) => draftBannerOf(ctx, v);
  /** @type {DeckDrawCtx['returnValue']} */
  const returnValue = (id) => returnValueOf(ctx, id);
  /** @type {DeckDrawCtx['drawMenu']} */
  const drawMenu = () => drawMenuOf(ctx);
  /** @type {DeckDrawCtx['menuActions']} */
  const menuActions = () => menuActionsOf(ctx);
  /** @type {DeckDrawCtx['setFilter']} */
  const setFilter = (key) => setFilterOf(ctx, key);
  Object.assign(ctx, { fingerprint, focusKey, setFocus, syncLiveDrafts, renderedText, updateRest, draw, drawTop, filters, banner, draftBanner, returnValue, drawMenu, menuActions, setFilter });
  return { syncLiveDrafts, renders, renderedText, draw, banner, draftBanner, drawMenu, pill };
}
