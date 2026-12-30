
import { appendAll, clear, h } from '../core/core.ts';
import { authorName, renderText } from '../messages/messages.ts';
import { readableSize, SIZE_MAX } from '../attachments/attachments-pure.ts';
import { pageCategory, isAttachedDocument } from '../documents/documents-pure.ts';
import { attachedThreadsList } from '../documents/documents-paths-pure.ts';
import { filterBanner, currentBlock, hiddenDrafts, statusClass, shownTextBefore, textKey, accounts, panelContents, filtersOf, usefulFilters, keptBeforeFilter, keptRenders } from './decks-pure.ts';
import { markCorrected } from './decks-screen-correction.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { openOnesOf } from './decks-pure.ts';
import { maxDocumentVersion } from './decks-pure.ts';
import { isInPreparation, nextVersionLabel, panelProgressSignature, preparationAgentsLabel, preparationOf } from './decks-progress-pure.ts';

export type DeckView = import('./decks-screen-shared.ts').DeckView;
export type DeckDeps = import('./decks-screen-shared.ts').DeckDeps;
export type FocusWanted = import('./decks-screen-shared.ts').FocusWanted;

export type DeckDrawArgs = Pick<DeckDeps, 'local' | 'isPastRound' | 'state' | 'modeDoc' | 'boardCols' | 'laidOut' | 'choice' | 'brs' | 'left' | 'center' | 'stack' | 'actionsM' | 'mSom' | 'bModal' | 'hostName' | 'composition' | 'docId' | 'drawActions' | 'drawAnswer' | 'visible' | 'drawBack' | 'updateHelp' | 'drawLeft' | 'drawCenter' | 'drawMobile' | 'paintCardPassages' | 'drawRemarks' | 'title' | 'onTitle' | 'words' | 'thread' | 'colsBar' | 'sizeBar' | 'bDiff' | 'bOne' | 'drawOne' | 'isNatureReading' | 'seg' | 'aShow' | 'segG' | 'choose' | 'openSheet' | 'focusInput' | 'bMenu' | 'menu' | 'menuCtrl' | 'read' | 'canWrite' | 'chooseFiles' | 'detachAction' | 'confirmArchiver' | 'canFile' | 'sectionDialog' | 'listAction' | 'goNext' | 'reclassify'>;
export type DeckDrawCtx = DeckDrawArgs & Pick<DeckDeps, 'renderedText' | 'draw' | 'banner' | 'draftBanner'> & { renderedZones: HTMLElement[], renders: DeckDeps['renders'],
   fingerprint: (...args: Parameters<(() => void)>) => ReturnType<typeof fingerprintOf>,
   focusKey: (...args: Parameters<(() => void)>) => ReturnType<typeof focusKeyOf>,
   setFocus: (...args: Parameters<((a0: FocusWanted | null, a1: boolean) => void)>) => ReturnType<typeof setFocusOf>,
   syncLiveDrafts: (...args: Parameters<(() => void)>) => ReturnType<typeof syncLiveDraftsOf>,
   drawTop: (...args: Parameters<(() => void)>) => ReturnType<typeof drawTopOf>,
   filters: (...args: Parameters<((a0: Record<string, number>, a1: () => void) => void)>) => ReturnType<typeof filterButtonsOf>,
   returnValue: (...args: Parameters<((a0: number) => void)>) => ReturnType<typeof returnValueOf>,
   drawMenu: (...args: Parameters<(() => void)>) => ReturnType<typeof drawMenuOf>,
   menuActions: (...args: Parameters<(() => void)>) => ReturnType<typeof menuActionsOf>,
   setFilter: (...args: Parameters<((a0: string) => void)>) => ReturnType<typeof setFilterOf> };

function syncMenuOpenState(menuCtrl: ReturnType<typeof import('../core/menu.ts').bindMenu>, bMenu: HTMLElement, menu: HTMLElement, isOpen: boolean) {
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

function pill(status: string) {
  return h('span', { class: `trv-sd st-${status === 'none' ? 'none' : statusClass(status)}`, 'aria-hidden': 'true' });
}

function fingerprintOf(ctx: DeckDrawCtx) {
  const { local, isPastRound, state, modeDoc, boardCols, laidOut, choice, brs } = ctx;
  const prep = preparationOf(state.doc);
  return [local.threadState || '', isPastRound() ? 1 : 0, state.filter, state.sinceFeedback ? 1 : 0, modeDoc(), boardCols(), laidOut() ? 1 : 0, state.hideDiff ? 1 : 0, [...state.openInputs].join('.'), state.oneAtATime ? 1 : 0, choice().map((c) => c.key).join(','), state.archives, state.doc && state.doc.archived_at ? 1 : 0, state.current, state.lastChosen, state.sectionHeader, state.target, state.mode, state.atEnd, state.later.size, [...state.openRemarks].join('.'),
    state.reader ? `${state.reader.state}:${state.reader.remaining}:${state.reader.unsent ? 1 : 0}` : '',
    prep ? `${prep.version}:${prep.written_panels}:${prep.total_panels}:${prep.agents}` : '',
    (state.remarks || []).map((r) => `${r.id}${r.resolved_at ? 'r' : ''}`).join(','), state.remarksError ? 1 : 0, ...state.blocks.map((b) =>
    `${b.id}:${b.version}:${b.beside ? 1 : 0}:${b.status}:${b.previous_verdict ? b.previous_verdict.version : ''}:${b.archived ? 1 : 0}:${(b.remarks || []).length}:${state.notes.get(b.id) || ''}:${state.sending.has(b.id) ? 1 : 0}:${brs.has(b.id) ? 1 : 0}:${openOnesOf(b).join('.')}:${b.correction && !b.correction.rewritten ? b.correction.from_version : ''}:${panelProgressSignature(b)}:${b.favorite ? 1 : 0}`)].join('|');
}

function focusKeyOf(ctx: DeckDrawCtx) {
  const { state, renderedZones } = ctx;
  const a = document.activeElement;
  if (!a || !renderedZones.some((z) => z.contains(a))) return null;
  const el = (a.closest('[data-f]') as HTMLElement|null);
  if (!el) return null;
  const c = (el.closest('.trv-card, .trv-trow') as HTMLElement|null);
  const txt = (el.tagName === 'TEXTAREA' || el.tagName === 'INPUT') ? (el as HTMLTextAreaElement|HTMLInputElement) : null;
  return {
    f: el.dataset.f,
    repli: c && c !== el ? c.dataset.f : (state.current !== null ? `c${state.current}` : null),
    selStart: txt && typeof txt.selectionStart === 'number' ? txt.selectionStart : null,
    selEnd: txt && typeof txt.selectionEnd === 'number' ? txt.selectionEnd : null,
  };
}

// Use preventScroll + nearest so Chrome never centers the focused element.
function setFocusOf(ctx: DeckDrawCtx, target: FocusWanted | null, scroll: boolean) {
  const { hostName } = ctx;
  if (!target) return;
  const found = (f: string | null | undefined) => (f ? (hostName.querySelector(`[data-f="${f}"]`) as HTMLInputElement | null) : null);
  let el = found(target.f);
  if (!el || el.disabled || el.offsetParent === null) el = found(target.repli);
  if (!el || el === document.activeElement) return;
  el.focus({ preventScroll: true });
  if (target.selStart !== null && target.selStart !== undefined && typeof el.setSelectionRange === 'function') {
    try { el.setSelectionRange(target.selStart, target.selEnd ?? target.selStart); } catch (e) {}
  }
  if (scroll && target.defiler !== false && el.scrollIntoView) el.scrollIntoView({ block: 'nearest' });
}

function syncLiveDraftsOf(ctx: DeckDrawCtx) {
  const { state, brs, hostName, composition, docId } = ctx;
  for (const ta of (hostName.querySelectorAll('textarea[data-bloc]') as NodeListOf<HTMLTextAreaElement & { _lastVal?: string }>)) {
    const bid = Number(ta.dataset.bloc);
    if (Number.isFinite(bid) && ta.value !== ta._lastVal) {
      ta._lastVal = ta.value;
      brs.keep(bid, ta.value);
    }
  }
  const compTa = (composition.querySelector('textarea.trv-composition-text') as (HTMLTextAreaElement & { _lastVal?: string }) | null);
  if (compTa && compTa.value !== compTa._lastVal) {
    compTa._lastVal = compTa.value;
    if (state.target != null) brs.keep(state.target, compTa.value);
    else brs.keepDocument(docId, compTa.value);
  }
}

function renderedTextOf(ctx: DeckDrawCtx, id: number, text: string | undefined, cssClass: string) {
  const { renders, state } = ctx;
  const before = shownTextBefore(state.blocks.find((b) => b.id === id), text);
  return (renders.take(textKey(id, cssClass, before === null ? text : `${text}\u0000${before}`), () => {
    const el = h('div', { class: cssClass }, renderText(text));
    if (before !== null) markCorrected(el, before);
    return el;
  }) as Node);
}

function drawOf(ctx: DeckDrawCtx, force?: boolean) {
  const { state, boardCols, center, stack, hostName, drawActions, drawAnswer, visible, drawBack, updateHelp, drawLeft, drawCenter, drawMobile, drawOne, paintCardPassages, drawRemarks, fingerprint, focusKey, setFocus, syncLiveDrafts, drawTop, renders } = ctx;
  syncLiveDrafts();
  drawActions();
  hostName.classList.toggle('board-multi', state.mode === 'bureau' && boardCols() > 1);
  const v = visible();
  const list = v.cards.map((b) => b.id);
  state.current = currentBlock(list, state.current, state.lastChosen);
  const one = state.oneAtATime && !isInPreparation(state.doc);
  hostName.classList.toggle('one-at-a-time', one);
  const sig = fingerprint();
  drawBack();
  drawTop();
  updateHelp();
  const wanted = state.focus;
  state.focus = null;
  // Draw answer after panel selection and visible cards settle.
  if (!force && sig === state.sig) { drawAnswer(); setFocus(wanted, true); return; }
  const before = focusKey();
  state.sig = sig;
  renders.render(() => { if (one) drawOne(v); else if (state.mode === 'bureau') { drawLeft(); drawCenter(v); } else drawMobile(v); });
  paintCardPassages(state.mode === 'bureau' ? center : stack);
  drawRemarks();
  drawAnswer();
  setFocus(wanted || before, !!wanted);
}

function drawTopOf(ctx: DeckDrawCtx) {
  const { state, laidOut, choice, title, onTitle, words, thread, colsBar, sizeBar, bDiff, bOne, isNatureReading, seg, aShow, segG, filters } = ctx;
  const d = state.doc;
  if (!d) return;
  title.textContent = d.title;
  title.title = d.title;
  const inPrep = isInPreparation(d);
  const prep = preparationOf(d);
  const nextVer = nextVersionLabel(d);
  const vmax = maxDocumentVersion(state.blocks);
  if (inPrep) {
    const versionPart = tp('docs.round_n', { n: prep?.version || d.round || 1 }).toLowerCase();
    const tail = [versionPart, preparationAgentsLabel(prep), thread && thread.subject].filter(Boolean).join(' · ');
    appendAll(clear(onTitle), [
      h('span', { class: 'trv-draft-mark', text: tp('docs.state_draft') }),
      tail ? document.createTextNode(` · ${tail}`) : null,
    ]);
  } else {
    const base = [`${words().Noun} #${d.id}${vmax > 1 ? ` · v${vmax}` : ''}`, thread && thread.subject, d.owner && authorName(d.owner)]
      .filter(Boolean).join(' · ');
    if (nextVer) {
      clear(onTitle).append(
        document.createTextNode(`${base} `),
        h('span', { class: 'trv-next-prep-badge', text: nextVer }),
      );
    } else {
      onTitle.textContent = base;
    }
  }
  colsBar.hidden = true;
  const hasImages = (state.blocks || []).some((b) => b && b.type === 'attachment');
  sizeBar.hidden = inPrep || laidOut() || !hasImages || state.mode !== 'bureau';
  bDiff.hidden = inPrep || !(vmax > 1);
  bOne.hidden = inPrep;
  bOne.classList.toggle('on', state.oneAtATime);
  bOne.setAttribute('aria-pressed', String(state.oneAtATime));
  bDiff.classList.toggle('on', !state.hideDiff);
  if (inPrep || isNatureReading()) { seg.hidden = true; return; }
  seg.hidden = false;
  const c = accounts(aShow(), choice());
  const sigSeg = `${state.filter}|${JSON.stringify(filtersOf(choice()))}|${JSON.stringify(c)}`;
  if (seg.dataset.sig === sigSeg) return;
  seg.dataset.sig = sigSeg;
  clear(segG).append(...filters(c, () => {}));
}

function filterButtonsOf(ctx: DeckDrawCtx, c: Record<string, number>, before: () => void) {
  const { state, choice, setFilter } = ctx;
  return usefulFilters(filtersOf(choice()), c, state.filter).map(([key, lib]) => {
    const b = h('button', { class: `trv-filter${state.filter === key ? ' on' : ''}`, type: 'button',
      'aria-pressed': String(state.filter === key), dataset: { filtre: key }, title: tp('te.show_filter_tip', { lib: lib.toLowerCase() }) },
    h('span', { text: lib }), h('b', { class: 'trv-chip-n', text: String(c[key]) }));
    b.addEventListener('click', () => { before(); setFilter(key); });
    return b;
  });
}

function bannerOf(ctx: DeckDrawCtx, v: DeckView) {
  const { state, choice, aShow, setFilter } = ctx;
  const x = filterBanner(state.filter, v.cards.length, accounts(aShow(), choice()).tout, filtersOf(choice()));
  if (!x) return null;
  const b = h('button', { class: 'btn trv-bandeau-b', type: 'button', text: x.action });
  b.addEventListener('click', () => setFilter('tout'));
  return h('div', { class: `trv-banner${x.empty ? ' vide' : ''}`, role: 'status' }, h('span', { text: x.text }), b);
}

function draftBannerOf(ctx: DeckDrawCtx, v: DeckView) {
  const { state, brs, returnValue } = ctx;
  const x = hiddenDrafts(state.filter, v.cards.flatMap(panelContents).map((b) => b.id), state.blocks.map((b) => b.id), brs.blocks());
  if (!x) return null;
  const b = h('button', { class: 'btn trv-bandeau-b', type: 'button', text: x.action, dataset: { f: 'revenir' },
    'aria-label': tp('te.back_block_aria', { id: x.id }) });
  b.addEventListener('click', () => returnValue((x.id as number)));
  return h('div', { class: 'trv-banner trv-banner-br', role: 'status' }, h('span', { text: x.text }), b);
}

function returnValueOf(ctx: DeckDrawCtx, id: number) {
  const { state, choose, openSheet, focusInput } = ctx;
  state.sinceFeedback = false;
  state.filter = 'tout';
  state.atEnd = false;
  choose(id, true);
  if (state.mode === 'mobile') openSheet(true); else focusInput();
}

function drawMenuOf(ctx: DeckDrawCtx) {
  const { state, choice, words, thread, aShow, bMenu, menu, menuCtrl, read, canWrite, chooseFiles, detachAction, confirmArchiver, canFile, sectionDialog, filters, drawMenu, menuActions } = ctx;
  if (!syncMenuOpenState(menuCtrl, bMenu, menu, state.menu)) return;
  const arch = h('button', { class: `chip trv-arch${state.archives ? ' on' : ''}`, type: 'button', role: 'menuitem', 'aria-pressed': String(state.archives),
    text: state.archives ? tp('te.hide_archived') : tp('te.show_archived') });
  arch.addEventListener('click', () => { state.archives = !state.archives; state.menu = false; drawMenu(); read(); });
  const mFilters = state.mode === 'mobile' ? h('div', { class: 'trv-menu-filters' },
    h('span', { class: 'trv-seg-l', text: tp('te.show') }),
    h('div', { class: 'trv-seg-g', role: 'group', 'aria-label': tp('te.show_blocks_aria') },
      filters(accounts(aShow(), choice()), () => { state.menu = false; drawMenu(); }))) : null;
  const addition = canWrite() ? h('button', { class: 'chip trv-arch trv-ajout-m', type: 'button', role: 'menuitem', text: tp('te.add_file_dots'),
    title: tp('te.add_file_tip', { au: words().au, max: readableSize(SIZE_MAX) }) }) : null;
  if (addition) addition.addEventListener('click', () => { state.menu = false; drawMenu(); chooseFiles(); });
  const attached = isAttachedDocument(state.doc);
  const archiver = attached
    ? h('button', { class: 'chip trv-arch', type: 'button', role: 'menuitem', text: tp('docs.detach_from_thread'),
      title: tp('docs.detach_tip') })
    : (canWrite() ? h('button', { class: 'chip trv-arch', type: 'button', role: 'menuitem', text: tp('dt.archive_all_dots'),
      title: tp('te.arch_all_tip', { le: words().Le }) }) : null);
  if (archiver) archiver.addEventListener('click', () => (attached ? detachAction(null) : confirmArchiver()));
  const section = canFile() ? h('button', { class: 'chip trv-arch', type: 'button', role: 'menuitem', text: tp('te.add_section_dots'),
    title: tp('te.add_section_tip') }) : null;
  if (section) section.addEventListener('click', () => { state.menu = false; drawMenu(); sectionDialog(); });
  clear(menu).append(...[...menuActions(), sharedInMenu(state, drawMenu, detachAction), mFilters, section, addition, archiver, arch].filter(Boolean));
}

function sharedInMenu(state: import('./decks-screen-work.ts').DeckState, drawMenu: () => void, detachAction: (targetThread: number | null) => unknown) {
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

function menuActionsOf(ctx: DeckDrawCtx) {
  const { state, listAction, goNext, reclassify, drawMenu } = ctx;
  const d = state.doc;
  if (!d || d.archived_at) return [];
  const cat = pageCategory(d);
  const filed = !!(state.human && state.human.state === 'filed');
  const tel = state.mode === 'mobile';
  const item = (text: string, help: string, run: () => unknown) => {
    const b = h('button', { class: 'chip trv-arch trv-liste-m', type: 'button', role: 'menuitem', text: text, title: help });
    b.addEventListener('click', () => { state.menu = false; drawMenu(); run(); });
    return b;
  };
  const out = [];
  if (tel && cat === 'pour_toi' && !filed && state.next) {
    out.push(item(tp('te.next_btn'), tp('te.next_tip', { titre: state.next.title }), goNext));
  }
  if (filed) out.push(item(tp('dt.put_back'), tp('te.put_back_tip'), () => listAction('unfile')));
  if (cat !== 'trancher') {
    if (!filed && (!state.human || state.human.state !== 'new')) {
      out.push(item(tp('te.mark_new_quoted'), tp('te.mark_new_tip'), () => listAction('new')));
    }
    // Unfiled agent notes already show "It's for me" in the action bar.
    if (cat !== 'note') out.push(item(tp('te.is_agent_note'), tp('te.is_agent_note_tip'), () => reclassify('agents')));
    else if (filed) out.push(item(tp('dt.is_for_me'), tp('te.for_me_tip'), () => reclassify('human')));
  }
  return out;
}

// Remember chosen block across filter changes so it restores when visible again.
function setFilterOf(ctx: DeckDrawCtx, key: string) {
  const { state, draw } = ctx;
  state.lastChosen = keptBeforeFilter(state.current, state.lastChosen);
  state.filter = key;
  state.atEnd = false;
  state.current = state.lastChosen;
  draw();
}

export function createDeckDraw({
  local, isPastRound, state, modeDoc, boardCols, laidOut, choice, brs, left, center, stack, actionsM, mSom, bModal, hostName, composition, docId, drawActions, drawAnswer, visible, drawBack, updateHelp, drawLeft, drawCenter, drawMobile, paintCardPassages, drawRemarks, title, onTitle, words, thread, colsBar, sizeBar, bDiff, bOne, drawOne, isNatureReading, seg, aShow, segG, choose, openSheet, focusInput, bMenu, menu, menuCtrl, read, canWrite, chooseFiles, detachAction, confirmArchiver, canFile, sectionDialog, listAction, goNext, reclassify,
}: DeckDrawArgs) {
  // Cache heavy media/markdown nodes across redraws so scroll anchoring never jumps.
  const renders = keptRenders();
  const ctx = ({ local, isPastRound, state, modeDoc, boardCols, laidOut, choice, brs, left, center, stack, actionsM, mSom, bModal, hostName, composition, docId, drawActions, drawAnswer, visible, drawBack, updateHelp, drawLeft, drawCenter, drawMobile, paintCardPassages, drawRemarks, title, onTitle, words, thread, colsBar, sizeBar, bDiff, bOne, drawOne, isNatureReading, seg, aShow, segG, choose, openSheet, focusInput, bMenu, menu, menuCtrl, read, canWrite, chooseFiles, detachAction, confirmArchiver, canFile, sectionDialog, listAction, goNext, reclassify,
    // Key focusable elements with data-f so focus survives redraws.
    renderedZones: [left, center, stack, actionsM, mSom, bModal],
    renders,
  } as DeckDrawCtx);
  const fingerprint: DeckDrawCtx['fingerprint'] = () => fingerprintOf(ctx);
  const focusKey: DeckDrawCtx['focusKey'] = () => focusKeyOf(ctx);
  const setFocus: DeckDrawCtx['setFocus'] = (target, scroll) => setFocusOf(ctx, target, scroll);
  const syncLiveDrafts: DeckDrawCtx['syncLiveDrafts'] = () => syncLiveDraftsOf(ctx);
  const renderedText: DeckDeps['renderedText'] = (id, text, cssClass) => renderedTextOf(ctx, id, text, cssClass);
  const draw: DeckDeps['draw'] = (force) => drawOf(ctx, force);
  const drawTop: DeckDrawCtx['drawTop'] = () => drawTopOf(ctx);
  const filters: DeckDrawCtx['filters'] = (c, before) => filterButtonsOf(ctx, c, before);
  const banner: DeckDeps['banner'] = (v) => bannerOf(ctx, v);
  const draftBanner: DeckDeps['draftBanner'] = (v) => draftBannerOf(ctx, v);
  const returnValue: DeckDrawCtx['returnValue'] = (id) => returnValueOf(ctx, id);
  const drawMenu: DeckDrawCtx['drawMenu'] = () => drawMenuOf(ctx);
  const menuActions: DeckDrawCtx['menuActions'] = () => menuActionsOf(ctx);
  const setFilter: DeckDrawCtx['setFilter'] = (key) => setFilterOf(ctx, key);
  Object.assign(ctx, { fingerprint, focusKey, setFocus, syncLiveDrafts, renderedText, draw, drawTop, filters, banner, draftBanner, returnValue, drawMenu, menuActions, setFilter });
  return { syncLiveDrafts, renders, renderedText, draw, banner, draftBanner, drawMenu, pill };
}
