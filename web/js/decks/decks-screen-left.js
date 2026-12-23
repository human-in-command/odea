/*
 * Odea v2 — the user's interface, decks-screen-left.js:
 * the left column of the deck screen: the list of blocks and sections, the contents, the status marks, and the swipe on a row.
 *
 * Native ES module, no build tool; entry point and loading rules: decks-screen.js.
 */

import { clear, h } from '../core/core.js';
import { summary, blockChoices, statusClass, depositMove, isHeader, isSection, isLiveSection, filterId, accountLabel, remarksLabel, blockSign, outlineShown } from './decks-pure.js';
import { tn, tp } from '../i18n/i18n-pure.js';
import { proposalsLabel, openOnesOf } from './decks-pure.js';
import { ic, shortName } from './decks-screen-shared.js';
import { choiceHolder } from './decks-screen-work.js';
import { diagramRanks } from './decks-table-pure.js';

/** @typedef {import('./decks-screen-work.js').DeckState} DeckState */
/** @typedef {import('./decks-screen-work.js').ScreenBlock} ScreenBlock */
/** @typedef {import('./decks-screen-work.js').DeckWords} DeckWords */
/** @typedef {import('./decks-screen-work.js').DeckDrafts} DeckDrafts */
/** @typedef {import('./decks-blocks-pure.js').DeckSection} DeckSection */
/** @typedef {import('./decks-blocks-pure.js').DeckView} DeckView */
/** @typedef {import('./decks-choices-pure.js').DeckChoice} DeckChoice */

/**
 * @typedef {{
 *   hostName: HTMLElement, left: HTMLElement, docId: number, state: DeckState,
 *   brs: DeckDrafts, showBlock: (id: number) => void, canFile: () => boolean,
 *   file: (id: number, after: number, withBlocks: boolean) => Promise<string | null>,
 *   doSignal: (message: string) => void,
 * }} RowContext
 */

/**
 * @typedef {RowContext & {
 *   visible: () => DeckView, words: () => DeckWords, choose: (id: number, scroll: boolean) => void,
 *   grid: () => boolean, choice: () => DeckChoice[], pill: (status: string) => Node | null,
 * }} LeftContext
 */

/**
 * The rows of the contents: the draft sign, a section group, and the swipe that files a row.
 * @param {RowContext} ctx
 */
function createContentsRows({ left, docId, state, showBlock, canFile, file, doSignal }) {
  /** The sign of a remark typed and not yet sent. */
  function draftMark() {
    return h('span', { class: 'trv-draft', title: tp('te.unsent_remark_tip'), text: tp('te.draft_low') });
  }

  /**
   * A contents group: the section title (it shows it), the chevron that folds its blocks,
   * then its blocks. The fold lives for the life of the screen, without redrawing.
   */
  function tocGroup(
    /** @type {DeckSection & { head: ScreenBlock }} */ s, /** @type {HTMLElement[]} */ items,
    /** @type {boolean} */ isActive, /** @type {string} */ current,
  ) {
    const id = s.head.id;
    const folded = state.replies.has(id);
    const n = s.blocks.filter((b) => !isHeader(b)).length;
    const list = h('div', { class: 'trv-som-gl', id: `trv-som-g${docId}-${id}`, hidden: folded });
    list.append(...items);
    const fold = h('button', { class: 'trv-som-fold', type: 'button', 'aria-expanded': String(!folded), 'aria-controls': list.id,
      'aria-label': tp(folded ? 'te.expand_sec' : 'te.collapse_sec', { titre: s.title }), title: tp(folded ? 'te.expand' : 'tm.collapse') }, ic('pli'));
    const bTitle = h('button', { class: `trv-som-b trv-som-st${isActive ? ' on' : ''}${s.head.archived ? ' archive' : ''}`, type: 'button',
      'aria-current': isActive ? current : null, title: s.title, dataset: { f: `m${id}`, bloc: id } },
    h('span', { class: 'n', text: s.title }), n ? h('span', { class: 't', 'aria-label': tn('docs.blocks', n), text: String(n) }) : null);
    bTitle.addEventListener('click', () => showBlock(id));
    wireSwipe(bTitle, s.head);
    const g = h('div', { class: `trv-som-g${folded ? ' replie' : ''}` },
      h('div', { class: 'trv-som-gt' }, items.length ? fold : h('span', { class: 'trv-som-fold', 'aria-hidden': 'true' }), bTitle), list);
    fold.addEventListener('click', () => {
      const r = !state.replies.has(id);
      if (r) state.replies.add(id); else state.replies.delete(id);
      list.hidden = r;
      g.classList.toggle('replie', r);
      fold.setAttribute('aria-expanded', String(!r));
      fold.setAttribute('aria-label', tp(r ? 'te.expand_sec' : 'te.collapse_sec', { titre: s.title }));
      fold.title = tp(r ? 'te.expand' : 'tm.collapse');
    });
    return g;
  }

  /**
   * Drag a contents line onto another (desktop, v65 server): a block files after the target;
   * a section leaves with its blocks after the targeted section.
   */
  function wireSwipe(/** @type {HTMLElement} */ el, /** @type {ScreenBlock} */ b) {
    if (!canFile() || b.archived || state.mode !== 'bureau') return;
    const what = { id: b.id, section: isLiveSection(b) };
    el.draggable = true;
    el.addEventListener('dragstart', (ev) => {
      state.dragged = what;
      if (ev.dataTransfer) { ev.dataTransfer.effectAllowed = 'move'; ev.dataTransfer.setData('text/plain', `#${b.id}`); }
      el.classList.add('swipe');
    });
    el.addEventListener('dragend', () => {
      state.dragged = null;
      el.classList.remove('swipe');
      for (const x of left.querySelectorAll('.cible')) x.classList.remove('cible');
    });
    el.addEventListener('dragover', (ev) => {
      if (!depositMove(state.dragged, what)) return;
      ev.preventDefault();
      if (ev.dataTransfer) ev.dataTransfer.dropEffect = 'move';
      el.classList.add('cible');
    });
    el.addEventListener('dragleave', () => el.classList.remove('cible'));
    el.addEventListener('drop', (ev) => {
      el.classList.remove('cible');
      const d = depositMove(state.dragged, what);
      if (!d) return;
      ev.preventDefault();
      const id = /** @type {{ id: number }} */ (state.dragged).id; // depositMove gave a move: a row is swiped
      state.dragged = null;
      file(id, d.after, !!d.with_blocks).then((refusal) => { if (refusal) doSignal(refusal); });
    });
  }

  return { draftMark, tocGroup, wireSwipe };
}

/**
 * the left column of the deck screen: the list of blocks and sections, the contents, the status marks, and the swipe on a row.
 * @param {LeftContext} ctx
 */
export function createDeckLeft({
  visible, hostName, left, docId, words, state, brs, choose, grid, choice, pill, showBlock, canFile, file,
  doSignal,
}) {
  const ctx = {
    visible, hostName, left, docId, words, state, brs, choose, grid, choice, pill, showBlock, canFile, file,
    doSignal,
  };
  const { draftMark, tocGroup, wireSwipe } = createContentsRows(ctx);
  function drawLeft() {
    hostName.classList.remove('read-alone');
    // in grid, the summary goes at the head of thumbnails and the grid serves as contents
    if (grid()) { clear(left); return; }
    left.hidden = false;
    const ch = choice();
    const b = summary(state.blocks, ch);
    const bar = h('div', { class: 'trv-prog', role: 'img', 'aria-label': tn('trv.blocks_decided_of', b.decided, { total: b.total }) },
      b.parts.map((p) => h('i', { class: p.cssClass, style: `width:${p.pct}%` })));
    // counters, not buttons: filtering goes through "Show"
    // "N commented" next to the choices, before "to see"
    const counters = h('div', { class: 'trv-cpt' }, [...ch.map((c) => c.key), 'commente', 'to_review'].map((s) =>
      h('span', { class: `trv-pill st-${statusClass(s)}` }, pill(s),
        accountLabel(s, b.counts[s === 'to_review' || s === 'commente' ? s : filterId(s)], ch))));
    // "In this document", the cards under their section title, each group foldable
    const som = h('nav', { class: 'trv-som', 'aria-labelledby': `trv-som-t${docId}` },
      h('div', { class: 'trv-som-k', id: `trv-som-t${docId}`, text: tp('te.in_ce', { ce: words().ce }) }));
    // The diagrams are numbered as in the table: "Diagram 1", "Diagram 2"…
    const ranks = diagramRanks(state.blocks);
    const item = (/** @type {ScreenBlock} */ x) => {
      const l = h('button', { class: `trv-som-b${x.id === state.current && state.sectionHeader === null ? ' on' : ''}${x.archived ? ' archive' : ''}`,
        type: 'button', 'aria-current': x.id === state.current && state.sectionHeader === null ? 'true' : null, title: shortName(x, false, ranks.get(x.id)),
        dataset: { f: `m${x.id}`, bloc: x.id } },
      isSection(x) ? ic('section') : pill(x.archived ? 'archive' : ((blockSign(x, blockChoices(choiceHolder(x))) || {}).key || x.status || 'none')),
      h('span', { class: 'n', text: `#${x.id} · ${shortName(x, false, ranks.get(x.id))}` }),
      brs.has(x.id) ? draftMark() : null,
      openOnesOf(x).length && !x.archived ? h('span', { class: 'trv-som-p', title: proposalsLabel(openOnesOf(x).length),
        'aria-label': proposalsLabel(openOnesOf(x).length) }) : null);
      l.addEventListener('click', () => (isHeader(x) ? showBlock(x.id) : choose(x.id, true)));
      wireSwipe(l, x);
      return l;
    };
    for (const s of visible().sections) {
      som.appendChild(s.head ? tocGroup(/** @type {DeckSection & { head: ScreenBlock }} */ (s), s.blocks.map(item), state.sectionHeader === s.head.id, 'true')
        : h('div', { class: 'trv-som-gl' }, s.blocks.map(item)));
    }
    const scroll = left.scrollTop;
    const showToc = outlineShown(state.blocks);
    left.hidden = !showToc;
    hostName.classList.toggle('no-toc', !showToc);
    if (!showToc) { clear(left); return; }
    // Single progress counter lives in the bottom bar: keep only the clean outline here.
    clear(left).append(som);
    left.scrollTop = scroll;
  }

  return { drawLeft };
}
