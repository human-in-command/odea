
import { ago, api, h, navigate } from '../core/core.ts';
import { tp, tn } from '../i18n/i18n-pure.ts';
import { t } from '../i18n/i18n.ts';
import { initials } from '../core/formats-pure.ts';
import { thumbnail } from '../attachments/attachments.ts';
import { pendingRemarkCount } from '../decks/decks-round-pure.ts';
import { shownBlocks } from '../decks/decks-version-pure.ts';
import { deckBlockImageIds, deckBoardCount, deckExcerpt, deckImageMarks, deckKindKey, deckPanels, deckPreviewIds, deckRichPanels, deckSignature, thumbWindow } from './for-you-deck-pure.ts';
import { readableExcerpt } from './for-you-pure.ts';
import { forYouCorner, threadBut } from './for-you-shared.ts';

export type DeckEntry = import('./for-you-deck-pure.ts').DeckEntry;
export type Deck = import('./for-you-deck-pure.ts').Deck;
export type DeckBlock = import('../decks/decks-blocks-pure.ts').DeckBlock;
export type DeckDetail = import('../../../tests/front/types/api.generated.js').Apiv3UIDeckDetailResponse;

function openButton(deck: Deck, path: string) {
  const key = deckKindKey(deck) === 'pt.deck_pill' ? 'msg.open_deck' : 'msg.open_doc';
  return h('button', { class: 'btn primary pt-dk-open', type: 'button', text: tp(key), onclick: () => navigate(path) });
}

function deckThumbs(entry: DeckEntry, path: string) {
  const { deck } = entry;
  const slot = h('div', { class: 'pt-dk-slot' });
  let marks: Map<number, { panel: number, caption: string }> = new Map();
  let labels: Map<number, HTMLElement> = new Map();
  const made: Map<number, { cell: HTMLElement, label: HTMLElement }> = new Map();
  const captionOf = (id: number) => {
    const mark = marks.get(id);
    return mark ? [String(mark.panel), mark.caption].filter(Boolean).join(' · ') : '';
  };
  const make = (id: number) => {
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
  const show = (all: number[]) => {
    const { ids, more } = thumbWindow(all);
    labels = new Map();
    const cells = ids.map((id) => {
      const { cell, label } = (made.get(id) || make(id) as { cell: HTMLElement, label: HTMLElement });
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
    setDoc: (blocks: DeckBlock[] | null | undefined, found: Map<number, { panel: number, caption: string }>, hides: boolean) => {
      const all = deckBlockImageIds(blocks);
      marks = found;
      if (all.length || hides) show(all);
      for (const [id, label] of labels) label.textContent = captionOf(id);
    },
  };
}

function deckFacts(deck: Deck): { el: HTMLElement, setBoards: (blocks: DeckBlock[] | null | undefined) => void } {
  const head = tp(deckKindKey(deck));
  const boards = h('span', { class: 'pt-dk-boards' });
  const decisions = h('span', { class: 'pt-dk-boards', text: ` · ${tn('pt.deck_decisions_short', deck.decisions)}` });
  const el = h('p', { class: 'pt-dk-facts' },
    h('b', { class: 'pt-dk-kind', text: head }),
    boards,
    decisions);
  return { el, setBoards: (blocks) => { boards.textContent = blocks ? ` · ${tn('pt.deck_boards', deckBoardCount(blocks))}` : ''; } };
}

function panelRows(blocks: DeckBlock[] | null | undefined): HTMLElement[] {
  const { panels, more } = deckPanels(blocks);
  const rows = panels.map((p) => h('li', { class: 'pt-dk-panel' },
    h('span', { class: 'pt-dk-ptitle', text: p.title || t('pt.deck_panel_untitled') }),
    h('span', { class: p.choices ? 'pt-dk-pchoices' : 'pt-dk-pchoices faint',
      text: p.choices ? tn('pt.deck_panel_choices', p.choices) : t('pt.deck_panel_to_read') })));
  if (more) rows.push(h('li', { class: 'pt-dk-panel faint', text: t('pt.deck_panel_more', { n: more }) }));
  return rows;
}

export function richPanelCards(blocks: DeckBlock[] | null | undefined, tid: number, path: string): HTMLElement[] {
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

export type DeckCacheEntry = { sig: string | null, promise: Promise<DeckDetail>, value: DeckDetail | null };

const docCache: Map<string, DeckCacheEntry> = new Map();

export function loadDeckDetail(tid: number, docId: number, { fresh = false, signature = null }: { fresh?: boolean, signature?: string | null } = {}): Promise<DeckDetail> {
  const key = `${tid}:${docId}`;
  const hit = docCache.get(key);
  if (!fresh && hit && (signature == null || hit.sig === signature)) return hit.promise;
  const entry: DeckCacheEntry = { sig: signature, promise: ((null as unknown) as Promise<DeckDetail>), value: null };
  const req = Promise.resolve()
    .then(() => api('GET', `/api/v3/ui/threads/${tid}/decks/${docId}`))
    .then((doc) => {
      const resolved = (doc || {} as DeckDetail);
      if (docCache.get(key) === entry) entry.value = resolved;
      return resolved;
    })
    .catch(() => {
      if (docCache.get(key) === entry) docCache.delete(key);
      return ({} as DeckDetail);
    });
  entry.promise = req;
  docCache.set(key, entry);
  return req;
}

function cachedDeckDetail(tid: number, docId: number, signature: string): DeckDetail | null {
  const hit = docCache.get(`${tid}:${docId}`);
  return hit && hit.sig === signature ? hit.value : null;
}

function deckLoading(): HTMLElement {
  return h('div', { class: 'pt-dk-loading', role: 'status', 'aria-live': 'polite' },
    h('span', { class: 'pt-dk-loading-label', text: tp('te.loading_panels') }),
    h('div', { class: 'pt-dk-skeleton', 'aria-hidden': 'true' },
      h('span', { class: 'pt-dk-skel-row' }),
      h('span', { class: 'pt-dk-skel-row short' })));
}

export function deckCard(entry: DeckEntry) {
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

  const applyDoc = (doc: DeckDetail, notify: boolean) => {
    const all = ((doc.blocks || [] as unknown) as DeckBlock[]);
    const blocks = shownBlocks(all, doc.version_view, null);
    facts.setBoards(blocks);
    panels.replaceChildren(...panelRows(blocks));
    richPanels.replaceChildren(...richPanelCards(blocks, tid, path));
    thumbs.setDoc(blocks, deckImageMarks(blocks), blocks.length < all.length);
    const pending = pendingRemarkCount((doc as any));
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
