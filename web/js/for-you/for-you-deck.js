
import { ago, api, h, navigate } from '../core/core.js';
import { tp, tn } from '../i18n/i18n-pure.js';
import { t } from '../i18n/i18n.js';
import { initials } from '../core/formats-pure.js';
import { thumbnail } from '../attachments/attachments.js';
import { pendingRemarkCount } from '../decks/decks-round-pure.js';
import { shownBlocks } from '../decks/decks-version-pure.js';
import { deckBlockImageIds, deckBoardCount, deckExcerpt, deckImageMarks, deckKindKey, deckPanels, deckPreviewIds, deckRichPanels, deckSignature, thumbWindow } from './for-you-deck-pure.js';
import { readableExcerpt } from './for-you-pure.js';
import { forYouCorner, threadBut } from './for-you-shared.js';

/** @typedef {import('./for-you-deck-pure.js').DeckEntry} DeckEntry */
/** @typedef {import('./for-you-deck-pure.js').Deck} Deck */
/** @typedef {import('../decks/decks-blocks-pure.js').DeckBlock} DeckBlock */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3UIDeckDetailResponse} DeckDetail */

/**
 * @param {Deck} deck
 * @param {string} path
 */
function openButton(deck, path) {
  const key = deckKindKey(deck) === 'pt.deck_pill' ? 'msg.open_deck' : 'msg.open_doc';
  return h('button', { class: 'btn primary pt-dk-open', type: 'button', text: tp(key), onclick: () => navigate(path) });
}

/**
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
 * @param {DeckBlock[] | null | undefined} blocks
 * @param {number} tid
 * @param {string} path
 * @returns {HTMLElement[]}
 */
export function richPanelCards(blocks, tid, path) {
  return deckRichPanels(blocks).map((p) => {
    const imgs = p.imageIds.map((id) => {
      const img = h('img', { alt: p.title || '', loading: 'lazy' });
      thumbnail(tid, id, 'l').then((url) => { img.src = url; }).catch(() => { img.remove(); });
      return h('span', { class: 'p2-dk-panel-thumb' }, img);
    });
    const text = p.excerpt ? readableExcerpt(p.excerpt) : '';
    const badgeCls = p.verdict ? 'p2-dk-panel-badge is-verdict'
      : (p.choices ? 'p2-dk-panel-badge' : 'p2-dk-panel-badge faint');
    const badgeText = p.verdict || (p.choices ? tn('pt.deck_panel_choices', p.choices) : t('pt.deck_panel_to_read'));
    return h('button', { class: 'p2-dk-panel-card', type: 'button', onclick: () => navigate(path) },
      h('span', { class: 'p2-dk-panel-top' },
        h('span', { class: 'p2-dk-panel-num', text: `#${p.number}` }),
        h('span', { class: 'p2-dk-panel-title', text: p.title || t('pt.deck_panel_untitled') }),
        h('span', { class: badgeCls, text: badgeText })),
      text ? h('span', { class: 'p2-dk-panel-body', text }) : null,
      imgs.length ? h('span', { class: 'p2-dk-panel-thumbs' }, imgs) : null);
  });
}

/** @typedef {{ sig: string | null, promise: Promise<DeckDetail>, value: DeckDetail | null }} DeckCacheEntry */

/** @type {Map<string, DeckCacheEntry>} */
const docCache = new Map();

/**
 * @param {number} tid
 * @param {number} docId
 * @param {{ fresh?: boolean, signature?: string | null }} [opts]
 * @returns {Promise<DeckDetail>}
 */
export function loadDeckDetail(tid, docId, { fresh = false, signature = null } = {}) {
  const key = `${tid}:${docId}`;
  const hit = docCache.get(key);
  if (!fresh && hit && (signature == null || hit.sig === signature)) return hit.promise;
  /** @type {DeckCacheEntry} */
  const entry = { sig: signature, promise: /** @type {Promise<DeckDetail>} */ (/** @type {unknown} */ (null)), value: null };
  const req = Promise.resolve()
    .then(() => api('GET', `/api/v3/ui/threads/${tid}/decks/${docId}`))
    .then((doc) => {
      const resolved = /** @type {DeckDetail} */ (doc || {});
      if (docCache.get(key) === entry) entry.value = resolved;
      return resolved;
    })
    .catch(() => {
      if (docCache.get(key) === entry) docCache.delete(key);
      return /** @type {DeckDetail} */ ({});
    });
  entry.promise = req;
  docCache.set(key, entry);
  return req;
}

/**
 * @param {number} tid
 * @param {number} docId
 * @param {string} signature
 * @returns {DeckDetail | null}
 */
function cachedDeckDetail(tid, docId, signature) {
  const hit = docCache.get(`${tid}:${docId}`);
  return hit && hit.sig === signature ? hit.value : null;
}

/**
 * @returns {HTMLElement}
 */
function deckLoading() {
  return h('div', { class: 'pt-dk-loading', role: 'status', 'aria-live': 'polite' },
    h('span', { class: 'pt-dk-loading-label', text: tp('te.loading_panels') }),
    h('div', { class: 'pt-dk-skeleton', 'aria-hidden': 'true' },
      h('span', { class: 'pt-dk-skel-row' }),
      h('span', { class: 'pt-dk-skel-row short' })));
}

/**
 * @param {DeckEntry} entry
 */
export function deckCard(entry) {
  const { deck } = entry;
  const tid = deck.thread_id;
  const path = `/threads/${tid}/doc/t${deck.id}`;
  const author = deck.author || tp('pt.an_agent');
  const facts = deckFacts(deck);
  const thumbs = deckThumbs(entry, path);
  const excerpt = readableExcerpt(deckExcerpt(deck));
  const richPanels = h('div', { class: 'p2-dk-panels-rich' });
  const panels = h('ul', { class: 'pt-dk-panels' });
  const unsent = h('p', { class: 'pt-dk-unsent' });
  const sig = deckSignature(deck);
  const cached = cachedDeckDetail(tid, deck.id, sig);
  const loading = cached ? null : deckLoading();
  const tall = thumbs.count ? ' tall' : '';
  const card = h('article', {
    class: `pt-card above pt-dk${tall}${loading ? ' is-loading' : ''}`,
    dataset: { rid: String(entry.request_id) },
    'aria-label': deck.title,
    ...(loading ? { 'aria-busy': 'true' } : {}),
  },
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
    h('div', { class: 'pt-cbody' },
      excerpt ? h('p', { class: 'pt-dk-excerpt', text: excerpt }) : null,
      loading,
      richPanels,
      thumbs.el),
    panels,
    unsent,
    openButton(deck, path));

  /**
   * @param {DeckDetail} doc
   * @param {boolean} notify
   */
  const applyDoc = (doc, notify) => {
    const all = /** @type {DeckBlock[]} */ (/** @type {unknown} */ (doc.blocks || []));
    const blocks = shownBlocks(all, doc.version_view, null);
    facts.setBoards(blocks);
    panels.replaceChildren(...panelRows(blocks));
    richPanels.replaceChildren(...richPanelCards(blocks, tid, path));
    thumbs.setDoc(blocks, deckImageMarks(blocks), blocks.length < all.length);
    const pending = pendingRemarkCount(/** @type {any} */ (doc));
    unsent.textContent = pending ? tn('pt.deck_unsent', pending) : '';
    if (loading) {
      loading.remove();
      card.classList.remove('is-loading');
      if (typeof card.removeAttribute === 'function') card.removeAttribute('aria-busy');
      else card.setAttribute('aria-busy', 'false');
    }
    if (notify) window.dispatchEvent?.(new Event('pt-boards-read'));
  };

  if (cached) applyDoc(cached, false);
  else loadDeckDetail(tid, deck.id, { signature: sig }).then((doc) => applyDoc(doc, true));
  return card;
}
