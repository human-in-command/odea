/*
 * Odea v2 — viewer-deck-pane.js:
 * Review-deck side panel inside the full-screen image viewer: the question and the advice of
 * the panel, its choices (the recommended one marked as on the page), the subject of the remark,
 * the remark composer with draft persistence, the block history and remarks, and the panel
 * collapse/expand toggle. On a phone there is no panel button: a strip at the bottom holds the
 * question, the choices and the comment button, and the panel only opens for the remark or the
 * choices.
 *
 * Native ES module, no build tool; leaf module imported by `viewer.js`.
 */

import { tp } from '../i18n/i18n-pure.js';
import { appendAll, clear, h, doSessionName, when } from '../core/core.js';
import { recommendedKey } from '../decks/decks-answer-pure.js';
import { blockContext, viewerChoiceShortcut } from './viewer-pure.js';
import { panelAdvice, panelOfBlock, panelQuestion, remarkSubject } from './viewer-advice-pure.js';

/**
 * @typedef {import('./viewer-pure.js').ViewerImage} ViewerImage
 * @typedef {import('./viewer-pure.js').DeckBlock} DeckBlock
 * @typedef {import('./viewer-pure.js').DeckRemark} DeckRemark
 */

/**
 * A choice of the review, as the workshop offers it on a block.
 * @typedef {{ cle: string, libelle: string, classe?: string }} DeckChoice
 */

/**
 * The state of a block: its status (`statut`) and its remarks (their count or list).
 * @typedef {{ statut: string | null, remarques: unknown }} DeckState
 */

/**
 * The document assembly the panel works on: it gives the choices, state, remarks and the
 * actions of a block. Built by the document screens (`decks-screen-card-head.js`).
 * @typedef {{
 *   choix: (bid: string) => DeckChoice[],
 *   lire: (bid: string) => DeckState,
 *   libelleRemarques: (remarques: unknown) => string,
 *   contexte?: () => { blocs?: DeckBlock[], remarques?: DeckRemark[] } | null,
 *   note: (bid: string) => string | null,
 *   decider: (bid: string, key: string) => Promise<unknown>,
 *   remarquer: (bid: string, text: string) => Promise<unknown>,
 *   peutEcrire: boolean,
 *   classeDe?: (status: string) => string,
 *   miniature?: (id: number | string) => unknown,
 *   touche?: (key: string, bid: string) => { statut?: string } | null
 * }} DeckAssembly
 */

/**
 * The options of `createDeckPane`: the document `tid` and its assembly `A`, the image shown
 * (`getItem`), the button that reopens the folded panel, the viewer root (`getRoot`), the
 * measure and strip updates of the viewer, and the icons.
 * @typedef {{
 *   tid: number | string, A: DeckAssembly, getItem: () => Partial<ViewerImage>,
 *   paneButton: HTMLElement, getRoot: () => HTMLElement | null, measure: () => void,
 *   updateStrip: () => void, icons: Record<string, () => Element>
 * }} PaneOptions
 */

// A remark begun on the image of a block survives closing the view (Escape closes it with
// one press): it comes back at the next opening, for the life of the page.
/** @type {Map<string, string>} */
const remDrafts = new Map();

// The panel of a deck image, folded or not, from one opening to the next.
const KEY_PANE = 'odea.visio.volet';

export function foldedPane() {
  try { return localStorage.getItem(KEY_PANE) === 'replie'; } catch (e) { return false; }
}

/**
 * @param {boolean} folded
 */
function recordPane(folded) {
  try {
    if (folded) localStorage.setItem(KEY_PANE, 'replie');
    else localStorage.removeItem(KEY_PANE);
  } catch (e) { /* in memory */ }
}

/**
 * The live state of one panel: its elements, the assembly and the flags of a pending action.
 * @typedef {{
 *   opts: PaneOptions, tid: number | string, A: DeckAssembly, err: HTMLElement, remAccount: HTMLElement,
 *   remN: HTMLElement, input: HTMLTextAreaElement, choiceRow: HTMLElement, buttons: HTMLButtonElement[],
 *   stripButtons: HTMLButtonElement[], choicesOfBlock: string | null, sendValue: boolean, sendButton: HTMLButtonElement,
 *   voQ: HTMLElement, voAdv: HTMLElement, qBlock: HTMLElement, remAbout: HTMLElement,
 *   voLeg: HTMLElement, voSection: HTMLElement, voHist: HTMLElement, voRemT: HTMLElement,
 *   voRem: HTMLElement, body: HTMLElement, foldValue: HTMLElement,
 *   stripEl: HTMLElement, stripQ: HTMLElement, stripRow: HTMLElement, stripNote: HTMLButtonElement,
 *   stripAnswer: HTMLButtonElement
 * }} PaneState
 */

/**
 * Creates the elements of the panel (not yet wired).
 * @param {PaneOptions} opts
 * @returns {PaneState}
 */
function createPaneState(opts) {
  const { tid, A } = opts;
  const err = h('p', { class: 'video-err', role: 'alert', hidden: true });
  const remAccount = h('span', { class: 'video-rem-c' });
  const remN = h('span', { class: 'video-rem-n', 'aria-hidden': 'true', text: '0' });
  const input = /** @type {HTMLTextAreaElement} */ (h('textarea', { class: 'video-rem-i', rows: '3', autocomplete: 'off',
    placeholder: tp('visio.remark_enter_ph'), 'aria-label': tp('visio.remark_aria'),
    title: tp('visio.remark_tip') }));
  const choiceRow = h('div', { class: 'video-choice', role: 'group', 'aria-label': tp('visio.decide_block_aria'), hidden: true });
  const sendButton = h('button', { class: 'btn primary video-rem-e', type: 'button',
    disabled: true, title: tp('visio.send_remark_tip') }, h('span', { text: tp('visio.note_btn') }));
  // the question and the advice of the panel, above its choices (in the panel and on the strip)
  const voQ = h('p', { class: 'video-q', hidden: true });
  const voAdv = h('p', { class: 'video-q-adv', hidden: true });
  const qBlock = h('div', { class: 'video-q-block', hidden: true }, voQ, voAdv);
  const remAbout = h('p', { class: 'video-rem-about' });
  // Content of the panel: caption, section, block history, remarks of the shown block
  const voLeg = h('p', { class: 'video-vo-leg' });
  const voSection = h('div', { class: 'video-vo-sec' });
  const voHist = h('div', { class: 'video-vo-hist', hidden: true });
  const voRemT = h('div', { class: 'video-vo-k' }, h('span', { text: tp('visio.remarks') }), remAccount);
  const voRem = h('ol', { class: 'video-vo-rem' });
  const body = h('div', { class: 'video-vo-body' }, voLeg, voSection, voHist, voRemT, voRem);
  const foldValue = h('button', { class: 'video-b visio-vo-replier', type: 'button',
    title: tp('visio.collapse_panel_tip') });
  foldValue.appendChild(opts.icons.suiv());
  foldValue.appendChild(h('span', { class: 'video-b-t', text: tp('visio.collapse') }));
  opts.paneButton.appendChild(opts.icons.prec());
  opts.paneButton.appendChild(h('span', { class: 'video-b-t', text: tp('visio.panel') }));
  // the phone strip: the question, the comment button, the choices, and the answer button that
  // stands in for the choices when the strip would take a third of the screen
  const stripQ = h('p', { class: 'video-deck-q', hidden: true });
  const stripNote = h('button', { class: 'video-deck-note', type: 'button', title: tp('visio.comment_tip') },
    h('span', { text: tp('visio.comment_btn') }));
  const stripAnswer = h('button', { class: 'video-deck-answer', type: 'button', hidden: true },
    h('span', { text: tp('visio.answer_btn') }));
  const stripRow = h('div', { class: 'video-deck-ch', role: 'group', 'aria-label': tp('visio.decide_block_aria'), hidden: true });
  const stripEl = h('div', { class: 'video-deck-strip' },
    h('div', { class: 'video-deck-top' }, stripQ, stripAnswer, stripNote), stripRow);
  return {
    opts, tid, A, err, remAccount, remN, input, choiceRow, buttons: [], stripButtons: [], choicesOfBlock: null,
    sendValue: false, sendButton, voQ, voAdv, qBlock, remAbout, voLeg, voSection, voHist, voRemT, voRem, body, foldValue,
    stripEl, stripQ, stripRow, stripNote, stripAnswer,
  };
}

/**
 * @param {PaneState} S
 * @param {string} m
 */
function say(S, m) { S.err.textContent = m || ''; S.err.hidden = !m; }

/**
 * @param {PaneState} S
 */
function inputHeight(S) {
  const input = S.input;
  if (!input.isConnected || !input.getClientRects().length) return;
  input.style.height = 'auto';
  const edge = input.offsetHeight - input.clientHeight;
  input.style.height = `${input.scrollHeight + edge}px`;
}

/**
 * @param {PaneState} S
 * @returns {string | null}
 */
function currentBlock(S) {
  const bid = S.opts.getItem().bloc;
  return bid ?? null;
}

/**
 * What the panel says of the block shown: the panel holding it (its question, its advice, its
 * recommended choice). Empty when the assembly does not give the deck.
 * @param {PaneState} S
 * @param {string} bid
 * @returns {{ question: string, advice: string, reco: string | null }}
 */
function deckOf(S, bid) {
  const { blocs } = (S.A.contexte && S.A.contexte()) || { blocs: null };
  const panel = panelOfBlock(Array.isArray(blocs) ? /** @type {*} */ (blocs) : null, bid);
  return {
    question: panelQuestion(panel),
    advice: panelAdvice(panel),
    reco: panel ? recommendedKey(/** @type {*} */ (panel)) : null,
  };
}

/**
 * One choice button, in the panel (with its number key) or on the strip (without it). The
 * recommended one carries the mark of the page; `markRecommended` keeps it up to date.
 * @param {PaneState} S
 * @param {DeckChoice} c
 * @param {number} idx
 * @param {DeckChoice[]} all
 * @param {boolean} compact
 * @returns {HTMLButtonElement}
 */
function choiceButton(S, c, idx, all, compact) {
  const sc = viewerChoiceShortcut(c, idx, all);
  const label = c.libelle;
  const b = /** @type {HTMLButtonElement} */ (h('button', { class: `video-ch st-${c.classe || 'neutre'}`, type: 'button', dataset: { key: c.cle, label, sc },
    'aria-pressed': 'false', title: `${label} (${sc})` },
  h('span', { class: 'video-ch-l', text: label }),
  compact ? null : h('kbd', { class: 'video-ch-k', 'aria-hidden': 'true', text: sc }),
  h('span', { class: 'video-ch-reco', text: tp('pt.recommended_badge'), hidden: true })));
  b.addEventListener('click', (ev) => { ev.stopPropagation(); decide(S, c.cle); });
  return b;
}

/**
 * Draws the choices of the block (panel and strip), when the block changes.
 * @param {PaneState} S
 * @param {string} bid
 */
function drawChoices(S, bid) {
  const list = S.A.choix(bid);
  S.buttons = list.map((c, idx, all) => choiceButton(S, c, idx, all, false));
  S.stripButtons = list.map((c, idx, all) => choiceButton(S, c, idx, all, true));
  clear(S.choiceRow).append(...S.buttons);
  clear(S.stripRow).append(...S.stripButtons);
  S.choiceRow.hidden = !S.buttons.length;
  S.stripRow.hidden = !S.stripButtons.length;
  S.choiceRow.classList.toggle('many', S.buttons.length > 3);
  S.stripRow.classList.toggle('many', S.stripButtons.length > 3);
}

/**
 * The recommended choice carries its mark and its name says so (as on the page); the others not.
 * @param {PaneState} S
 * @param {string | null} reco
 */
function markRecommended(S, reco) {
  for (const b of [...S.buttons, ...S.stripButtons]) {
    const label = b.dataset.label || '';
    const sc = b.dataset.sc || '';
    const on = !!reco && b.dataset.key === reco;
    b.classList.toggle('reco', on);
    const badge = b.querySelector('.video-ch-reco');
    if (badge) /** @type {HTMLElement} */ (badge).hidden = !on;
    b.title = on ? tp('te.choice_recommended', { label }) : `${label} (${sc})`;
  }
  // the group of choices is named by the question of its panel
  const name = S.voQ.hidden ? '' : S.voQ.textContent || '';
  S.choiceRow.setAttribute('aria-label', name || tp('visio.decide_block_aria'));
  S.stripRow.setAttribute('aria-label', name || tp('visio.decide_block_aria'));
}

/**
 * @param {PaneState} S
 */
function updateButtons(S) {
  const off = S.sendValue || !S.A.peutEcrire;
  for (const b of [...S.buttons, ...S.stripButtons]) b.disabled = off;
  S.stripAnswer.disabled = off;
  S.input.disabled = off;
  S.sendButton.disabled = off || !S.input.value.trim();
}

/**
 * Fills the question, the advice, the caption, the subject of the remark, the section, the
 * history and the remarks of the shown block.
 * @param {PaneState} S
 * @param {{ question: string, advice: string }} deck
 */
function content(S, deck) {
  const p = S.opts.getItem();
  const bid = currentBlock(S);
  S.voQ.textContent = deck.question;
  S.voQ.hidden = !deck.question;
  S.voAdv.textContent = deck.advice;
  S.voAdv.hidden = !deck.advice;
  S.qBlock.hidden = !deck.question && !deck.advice;
  S.stripQ.textContent = deck.question;
  S.stripQ.hidden = !deck.question;
  const subject = remarkSubject(/** @type {*} */ (p));
  S.remAbout.textContent = !subject ? tp('visio.remark_about_block')
    : subject.kind === 'caption' ? tp('visio.remark_about', { what: subject.text })
      : tp('visio.remark_about_rank', { n: subject.n });
  const leg = (p.titre || '').trim();
  S.voLeg.textContent = leg || p.name || '';
  S.voLeg.classList.toggle('sans', !leg);
  /** @type {{ blocs?: DeckBlock[], remarques?: DeckRemark[] }} */
  const rawCtx = (S.A.contexte && S.A.contexte()) || {};
  const c = bid !== null && Array.isArray(rawCtx.blocs)
    ? blockContext(rawCtx.blocs, rawCtx.remarques, bid)
    : { section: null, remarques: null };
  clear(S.voSection);
  S.voSection.hidden = !c.section;
  if (c.section) {
    appendAll(S.voSection, [h('div', { class: 'video-vo-k', text: tp('visio.section') }),
      c.section.titre ? h('p', { class: 'video-vo-st', text: c.section.titre }) : null,
      c.section.texte ? h('p', { class: 'video-vo-sx', text: c.section.texte }) : null]);
  }
  clear(S.voHist);
  const blk = bid !== null && Array.isArray(rawCtx.blocs)
    ? rawCtx.blocs.find((x) => x && x.id === bid) : null;
  if (blk) {
    const ver = blk.version || 1;
    const who = blk.author ? doSessionName(blk.author) : (p.auteur ? doSessionName(p.auteur) : '');
    const dt = blk.modified_at || blk.created_at || p.created_at || '';
    const metaLine = [`v${ver}`, who, dt ? when(dt) : ''].filter(Boolean).join(' · ');
    S.voHist.hidden = false;
    S.voHist.append(
      h('div', { class: 'video-vo-k', text: tp('te.block_history') }),
      h('p', { class: 'video-vo-hl', text: `${metaLine} — ${tp('visio.added')}` }),
    );
  } else {
    S.voHist.hidden = true;
  }
  clear(S.voRem);
  if (Array.isArray(c.remarques)) {
    S.voRemT.hidden = false;
    S.voRem.hidden = !c.remarques.length;
    for (const r of c.remarques) {
      S.voRem.appendChild(h('li', { class: 'video-vo-r' },
        h('div', { class: 'video-vo-rh' }, h('b', { text: r.author ? doSessionName(r.author) : '' }),
          h('span', { text: r.created_at ? when(r.created_at) : '' })),
        h('p', { class: 'video-vo-rt', text: r.body })));
    }
  } else {
    S.voRem.hidden = true;
  }
}

/**
 * On a phone the strip takes what it needs: when it would take more than a third of the
 * screen, its choices give way to one answer button, which opens them. The row of choices
 * stacks, one under the other, when its names do not fit side by side. Both are measured from
 * the unfolded strip, so the decision does not flap.
 * @param {PaneState} S
 */
function layoutStrip(S) {
  const root = S.opts.getRoot();
  const row = S.stripRow;
  S.stripEl.classList.remove('tall');
  row.classList.remove('stack');
  if (!row.hidden && row.scrollWidth > row.clientWidth + 1) row.classList.add('stack');
  const screen = root ? root.clientHeight : 0;
  const tall = !!screen && S.stripEl.offsetHeight > screen / 3;
  S.stripEl.classList.toggle('tall', tall);
  S.stripAnswer.hidden = !tall || S.stripButtons.length === 0;
}

/**
 * The state of the shown block (set status, remarks), reread after each action.
 * @param {PaneState} S
 */
function reread(S) {
  const bid = currentBlock(S);
  if (bid === null) return;
  const e = S.A.lire(bid);
  if (bid !== S.choicesOfBlock) { S.choicesOfBlock = bid; drawChoices(S, bid); }
  const deck = deckOf(S, bid);
  for (const b of [...S.buttons, ...S.stripButtons]) {
    const on = e.statut === b.dataset.key;
    b.classList.toggle('on', on);
    b.setAttribute('aria-pressed', String(on));
  }
  markRecommended(S, deck.reco);
  S.remAccount.textContent = S.A.libelleRemarques(e.remarques);
  content(S, deck);
  updateButtons(S);
  S.opts.updateStrip();
  layoutStrip(S);
  S.opts.measure();
}

/**
 * @param {PaneState} S
 * @param {string} key
 */
async function decide(S, key) {
  const bid = currentBlock(S);
  if (bid === null || S.sendValue || !S.A.peutEcrire) return;
  S.sendValue = true;
  say(S, '');
  updateButtons(S);
  try { await S.A.decider(bid, key); } finally { S.sendValue = false; }
  say(S, S.A.note(bid) || '');
  reread(S);
}

/**
 * Sends the text of the composer as a remark on the shown block.
 * @param {PaneState} S
 */
async function send(S) {
  const bid = currentBlock(S);
  const t = S.input.value.trim();
  if (bid === null || !t || S.sendValue || !S.A.peutEcrire) return;
  S.sendValue = true;
  say(S, '');
  updateButtons(S);
  try {
    await S.A.remarquer(bid, t);
    remDrafts.delete(`${S.tid}|${bid}`);
    S.input.value = '';
    S.remN.textContent = '0';
    inputHeight(S);
  } catch (e) { say(S, (e.body && e.body.why) || e.message || tp('visio.remark_failed')); }
  S.sendValue = false;
  updateButtons(S);
  reread(S);
  S.voRem.scrollIntoView({ block: 'end' });
  if (S.err.hidden && S.input.isConnected) S.input.blur();
}

/**
 * Folds or unfolds the panel: the image takes back the panel width. Folding also closes the
 * choices that the phone strip had opened in the sheet.
 * @param {PaneState} S
 * @param {boolean} folded
 * @param {boolean} [keep]
 */
function fold(S, folded, keep = true) {
  const root = S.opts.getRoot();
  if (root) {
    root.classList.toggle('pane-folded', folded);
    if (folded) root.classList.remove('show-choices');
  }
  S.opts.paneButton.hidden = !folded;
  S.foldValue.setAttribute('aria-expanded', String(!folded));
  S.opts.paneButton.setAttribute('aria-expanded', String(!folded));
  if (keep) recordPane(folded);
  S.opts.measure();
  if (!folded) inputHeight(S);
}

/**
 * Opens the sheet of the panel on its remark, or on its choices (phone strip).
 * @param {PaneState} S
 * @param {boolean} withChoices
 */
function openSheet(S, withChoices) {
  fold(S, false);
  const root = S.opts.getRoot();
  if (root) root.classList.toggle('show-choices', withChoices);
}

/**
 * Connects the composer, the fold buttons, the strip and the send button.
 * @param {PaneState} S
 */
function wirePane(S) {
  const { input, sendButton, foldValue, opts } = S;
  sendButton.addEventListener('click', (ev) => { ev.stopPropagation(); send(S); });
  input.addEventListener('input', () => {
    const bid = currentBlock(S);
    if (bid !== null) {
      const key = `${S.tid}|${bid}`;
      if (input.value) remDrafts.set(key, input.value);
      else remDrafts.delete(key);
    }
    S.remN.textContent = String(input.value.length);
    inputHeight(S);
    updateButtons(S);
  });
  input.addEventListener('keydown', (ev) => {
    if (ev.key === 'Enter' && (!ev.shiftKey || ev.ctrlKey || ev.metaKey)) { ev.preventDefault(); send(S); }
  });
  foldValue.addEventListener('click', (ev) => { ev.stopPropagation(); fold(S, true); });
  opts.paneButton.addEventListener('click', (ev) => { ev.stopPropagation(); fold(S, false); });
  S.stripNote.addEventListener('click', (ev) => { ev.stopPropagation(); openSheet(S, false); });
  S.stripAnswer.addEventListener('click', (ev) => { ev.stopPropagation(); openSheet(S, true); });
}

/**
 * Builds the deck workshop panel mounted beside the image stage in `viewer.js`, and the strip
 * mounted under the image on a phone.
 * @param {PaneOptions} opts
 * @returns {{ el: HTMLElement, strip: HTMLElement, saisie: HTMLTextAreaElement, plier: (folded: boolean, keep?: boolean) => void,
 *   hauteurSaisie: () => void, replie: () => boolean, maj: () => void, decider: (key: string) => void }}
 */
export function createDeckPane(opts) {
  const S = createPaneState(opts);
  wirePane(S);
  const controls = h('div', { class: 'video-vo-controls' },
    S.qBlock,
    S.choiceRow,
    S.err,
    S.remAbout,
    S.input,
    h('div', { class: 'video-rem' },
      h('span', { class: 'video-rem-help' }, h('kbd', { text: tp('visio.key_enter') })),
      S.remN, S.sendButton));

  return {
    el: h('aside', { class: 'video-pane', 'aria-label': tp('visio.panel_aria') },
      h('div', { class: 'video-vo-head' }, h('span', { class: 'video-vo-title', text: tp('visio.this_block') }), S.foldValue),
      controls, S.body),
    strip: S.stripEl,
    saisie: S.input,
    plier: (/** @type {boolean} */ folded, /** @type {boolean} */ keep) => fold(S, folded, keep),
    hauteurSaisie: () => { inputHeight(S); layoutStrip(S); },
    replie: () => {
      const root = opts.getRoot();
      return !!root && root.classList.contains('pane-folded');
    },
    maj() {
      const bid = currentBlock(S);
      S.input.value = bid !== null ? (remDrafts.get(`${S.tid}|${bid}`) || '') : '';
      S.remN.textContent = String(S.input.value.length);
      inputHeight(S);
      say(S, '');
      S.body.scrollTop = 0;
      reread(S);
    },
    decider: (/** @type {string} */ key) => decide(S, key),
  };
}
