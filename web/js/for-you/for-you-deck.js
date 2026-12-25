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
import { deckBoardCount, deckCoverId, deckKindKey, deckPanels } from './for-you-deck-pure.js';
import { forYouCorner, threadBut } from './for-you-shared.js';

/** @typedef {import('./for-you-deck-pure.js').DeckEntry} DeckEntry */
/** @typedef {import('./for-you-deck-pure.js').Deck} Deck */
/** @typedef {import('../decks/decks-blocks-pure.js').DeckBlock} DeckBlock */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3DeckDetailResponse} DeckDetail */

/** The main action of the card: what it opens, said by the reading rule of the kind.
 * @param {Deck} deck
 * @param {string} path
 */
function openButton(deck, path) {
  const key = deckKindKey(deck) === 'pt.deck_pill' ? 'msg.open_deck' : 'msg.open_doc';
  return h('button', { class: 'btn primary pt-dk-open', type: 'button', text: tp(key), onclick: () => navigate(path) });
}

/**
 * The first image of the document, at its own proportions; a click and Enter open it. Until
 * the server sends the image (or says there is none usable), the title stands in for it.
 * @param {DeckEntry} entry
 * @param {string} path
 * @returns {HTMLElement}
 */
function deckCover(entry, path) {
  const { deck } = entry;
  const title = h('p', { class: 'pt-dk-name faint', text: deck.title });
  const id = deckCoverId(deck);
  if (!id) return title;
  const img = h('img', { class: 'pt-dk-img', alt: '' });
  thumbnail(deck.thread_id, id, 'l')
    .then((url) => { img.src = url; })
    // no image to show: the title says what the document is, the button opens it
    .catch(() => { /** @type {HTMLElement} */ (img.closest('.pt-dk-cover')).replaceWith(title); });
  return h('button', { class: 'pt-dk-cover', type: 'button', 'aria-label': tp('msg.open'), onclick: () => navigate(path) }, img);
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
 * The boards of the document, the only count the pile's read does not carry; without the
 * server's answer the card keeps quiet, the document still says it.
 * @param {DeckEntry} entry
 * @param {(blocks: DeckBlock[] | null | undefined) => void} tell
 */
async function loadBoards(entry, tell) {
  try {
    /** @type {DeckDetail} */
    const doc = /** @type {DeckDetail} */ (await api('GET', `/api/v3/ui/threads/${entry.thread_id}/decks/${entry.deck.id}`));
    tell(/** @type {DeckBlock[]} */ (/** @type {unknown} */ ((doc && doc.blocks) || [])));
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
  const panels = h('ul', { class: 'pt-dk-panels' });
  loadBoards(entry, (blocks) => {
    facts.setBoards(blocks);
    panels.replaceChildren(...panelRows(blocks));
    window.dispatchEvent(new Event('pt-boards-read'));
  });
  // an image makes the card taller than the pile's frame: it takes its height and scrolls
  const tall = deckCoverId(deck) ? ' tall' : '';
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
    panels,
    deckCover(entry, path),
    openButton(deck, path));
}
