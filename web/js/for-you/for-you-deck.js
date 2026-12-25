/*
 * Odea v2 — the user's interface, for-you-deck.js:
 * the card of a deck in the "For You" pile: its title, what the document is and holds,
 * and its first image; the answer is given in the document, which "Open" shows.
 *
 * Imports `for-you-shared.js`; never imports `for-you.js` or sibling `for-you-*.js` DOM modules.
 */

import { ago, api, h, navigate } from '../core/core.js';
import { tp, tn } from '../i18n/i18n-pure.js';
import { t } from '../i18n/i18n.js';
import { initials } from '../core/formats-pure.js';
import { thumbnail } from '../attachments/attachments.js';
import { pendingRemarkCount } from '../decks/decks-round-pure.js';
import { shownBlocks } from '../decks/decks-version-pure.js';
import { deckBlockImageIds, deckBoardCount, deckExcerpt, deckImageMarks, deckKindKey, deckPanels, deckPreviewIds, thumbWindow } from './for-you-deck-pure.js';
import { forYouCorner, threadBut } from './for-you-shared.js';

/** @typedef {import('./for-you-deck-pure.js').DeckEntry} DeckEntry */
/** @typedef {import('./for-you-deck-pure.js').Deck} Deck */
/** @typedef {import('../decks/decks-blocks-pure.js').DeckBlock} DeckBlock */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3UIDeckDetailResponse} DeckDetail */

/** The main action of the card: what it opens, said by the reading rule of the kind.
 * @param {Deck} deck
 * @param {string} path
 */
function openButton(deck, path) {
  const key = deckKindKey(deck) === 'pt.deck_pill' ? 'msg.open_deck' : 'msg.open_doc';
  return h('button', { class: 'btn primary pt-dk-open', type: 'button', text: tp(key), onclick: () => navigate(path) });
}

/**
 * The images of the document as thumbnails in three columns; a single image is larger. It starts
 * from the card's previews and is drawn again from the document once read, its panel number and
 * caption beside each. A failing image keeps its place.
 * @param {DeckEntry} entry
 * @param {string} path
 */
function deckThumbs(entry, path) {
  const { deck } = entry;
  const slot = h('div', { class: 'pt-dk-slot' });
  /** @type {Map<number, { panel: number, caption: string }>} */
  let marks = new Map();
  /** @type {Map<number, HTMLElement>} */
  let labels = new Map();
  /** @type {Map<number, { cell: HTMLElement, label: HTMLElement }>} */
  const made = new Map();
  const captionOf = (/** @type {number} */ id) => {
    const mark = marks.get(id);
    return mark ? [String(mark.panel), mark.caption].filter(Boolean).join(' · ') : '';
  };
  const make = (/** @type {number} */ id) => {
    const img = h('img', { alt: '' });
    const label = h('figcaption', { class: 'pt-dk-thumb-cap', text: captionOf(id) });
    const cell = h('figure', { class: 'pt-dk-thumb' },
      h('button', { class: 'pt-dk-thumb-open', type: 'button', 'aria-label': tp('msg.open'), onclick: () => navigate(path) }, img),
      label);
    thumbnail(deck.thread_id, id, 'l')
      .then((url) => { img.src = url; })
      .catch(() => { cell.classList.add('pt-dk-thumb-missing'); });
    const entry = { cell, label };
    made.set(id, entry);
    return entry;
  };
  const show = (/** @type {number[]} */ all) => {
    const { ids, more } = thumbWindow(all);
    labels = new Map();
    const cells = ids.map((id) => {
      const { cell, label } = /** @type {{ cell: HTMLElement, label: HTMLElement }} */ (made.get(id) || make(id));
      labels.set(id, label);
      return cell;
    });
    if (more) cells.push(h('figure', { class: 'pt-dk-thumb pt-dk-more', text: `+ ${more}` }));
    slot.replaceChildren(h('div', { class: ids.length === 1 ? 'pt-dk-thumbs one' : 'pt-dk-thumbs' }, cells));
  };
  const initial = deckPreviewIds(deck);
  show(initial);
  return {
    el: slot,
    count: initial.length,
    setDoc: (/** @type {DeckBlock[] | null | undefined} */ blocks, /** @type {Map<number, { panel: number, caption: string }>} */ found, /** @type {boolean} */ hides) => {
      const all = deckBlockImageIds(blocks);
      marks = found;
      if (all.length || hides) show(all);
      for (const [id, label] of labels) label.textContent = captionOf(id);
    },
  };
}

/**
 * The counts of the card, filled as they are known: the kind and the decisions come with
 * the pile's read, the boards with the document.
 * @param {Deck} deck
 * @returns {{ el: HTMLElement, setBoards: (blocks: DeckBlock[] | null | undefined) => void }}
 */
function deckFacts(deck) {
  const head = tp(deckKindKey(deck));
  const boards = h('span', { class: 'pt-dk-boards' });
  const decisions = h('span', { class: 'pt-dk-boards', text: ` · ${tn('pt.deck_decisions_short', deck.decisions)}` });
  const el = h('p', { class: 'pt-dk-facts' },
    h('b', { class: 'pt-dk-kind', text: head }),
    boards,
    decisions);
  return { el, setBoards: (blocks) => { boards.textContent = blocks ? ` · ${tn('pt.deck_boards', deckBoardCount(blocks))}` : ''; } };
}

/**
 * @param {DeckBlock[] | null | undefined} blocks
 * @returns {HTMLElement[]}
 */
function panelRows(blocks) {
  const { panels, more } = deckPanels(blocks);
  const rows = panels.map((p) => h('li', { class: 'pt-dk-panel' },
    h('span', { class: 'pt-dk-ptitle', text: p.title || t('pt.deck_panel_untitled') }),
    h('span', { class: p.choices ? 'pt-dk-pchoices' : 'pt-dk-pchoices faint',
      text: p.choices ? tn('pt.deck_panel_choices', p.choices) : t('pt.deck_panel_to_read') })));
  if (more) rows.push(h('li', { class: 'pt-dk-panel faint', text: t('pt.deck_panel_more', { n: more }) }));
  return rows;
}

/**
 * The document of the deck, read once the card is drawn: its panels, its images and the
 * remarks not yet sent. Without the server's answer the card keeps quiet, the document still says it.
 * @param {DeckEntry} entry
 * @param {(doc: DeckDetail) => void} tell
 */
async function loadDoc(entry, tell) {
  try {
    /** @type {DeckDetail} */
    const doc = /** @type {DeckDetail} */ (await api('GET', `/api/v3/ui/threads/${entry.thread_id}/decks/${entry.deck.id}`));
    tell(doc || /** @type {DeckDetail} */ ({}));
  } catch (e) {
    // a refused read leaves the counts as they are: nothing is guessed
  }
}

/**
 * A deck as a card of the pile: who delivered it, since when, in which thread, and its
 * title; then what the document is and holds, its first image, and "Open". It leaves the
 * pile once the server has the answer, given in the document.
 * @param {DeckEntry} entry
 */
export function deckCard(entry) {
  const { deck } = entry;
  const tid = deck.thread_id;
  const path = `/threads/${tid}/doc/t${deck.id}`;
  const author = deck.author || tp('pt.an_agent');
  const facts = deckFacts(deck);
  const thumbs = deckThumbs(entry, path);
  const excerpt = deckExcerpt(deck);
  const panels = h('ul', { class: 'pt-dk-panels' });
  const unsent = h('p', { class: 'pt-dk-unsent' });
  loadDoc(entry, (doc) => {
    const all = /** @type {DeckBlock[]} */ (/** @type {unknown} */ (doc.blocks || []));
    const blocks = shownBlocks(all, doc.version_view, null);
    facts.setBoards(blocks);
    panels.replaceChildren(...panelRows(blocks));
    thumbs.setDoc(blocks, deckImageMarks(blocks), blocks.length < all.length);
    const pending = pendingRemarkCount(/** @type {any} */ (doc));
    unsent.textContent = pending ? tn('pt.deck_unsent', pending) : '';
    window.dispatchEvent(new Event('pt-boards-read'));
  });
  // images make the card taller than the pile's frame: it takes its height and scrolls
  const tall = thumbs.count ? ' tall' : '';
  return h('article', { class: `pt-card above pt-dk${tall}`, dataset: { rid: String(entry.request_id) }, 'aria-label': deck.title },
    h('div', { class: 'pt-stamp tard', 'aria-hidden': 'true', text: tp('pt.later') }),
    h('div', { class: 'pt-stamp suiv', 'aria-hidden': 'true', text: tp('pt.next_card') }),
    h('div', { class: 'pt-stamp ok', 'aria-hidden': 'true', text: tp('pt.stamp_sent') }),
    h('div', { class: 'pt-cwho' },
      h('span', { class: 'pt-av', 'aria-hidden': 'true', text: initials(author) }),
      h('b', { class: 'pt-cname', text: author }),
      h('button', { class: 'pt-cfil', type: 'button', title: threadBut(tid),
        text: `· ${deck.thread_subject || `#${tid}`}`, onclick: () => navigate(`/threads/${tid}`) }),
      forYouCorner(deck, h('span', { class: 'pt-cage', text: ago(entry.created_at) }))),
    h('h2', { class: 'pt-ctitle', text: deck.title }),
    facts.el,
    excerpt ? h('p', { class: 'pt-dk-excerpt', text: excerpt }) : null,
    thumbs.el,
    panels,
    unsent,
    openButton(deck, path));
}
