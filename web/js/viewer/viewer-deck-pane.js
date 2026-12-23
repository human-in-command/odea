/*
 * Odea v2 — viewer-deck-pane.js:
 * Review-deck side panel inside the full-screen image viewer: caption, section context,
 * block history, remarks list, choice buttons, multi-line remark composer with draft
 * persistence, and panel collapse/expand toggle.
 *
 * Native ES module, no build tool; leaf module imported by `viewer.js`.
 */

import { tp } from '../i18n/i18n-pure.js';
import { appendAll, clear, h, doSessionName, when } from '../core/core.js';
import { blockContext, viewerChoiceShortcut } from './viewer-pure.js';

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
 *   choicesOfBlock: string | null, sendValue: boolean, sendButton: HTMLButtonElement,
 *   voLeg: HTMLElement, voSection: HTMLElement, voHist: HTMLElement, voRemT: HTMLElement,
 *   voRem: HTMLElement, body: HTMLElement, foldValue: HTMLElement
 * }} PaneState
 */

/**
 * Creates the elements of the panel (not yet wired).
 * @param {PaneOptions} opts
 * @returns {PaneState}
 */
function createPaneState(opts) {
  const { tid, A, icons } = opts;
  const err = h('p', { class: 'video-err', role: 'alert', hidden: true });
  const remAccount = h('span', { class: 'video-rem-c' });
  const remN = h('span', { class: 'video-rem-n', 'aria-hidden': 'true', text: '0' });
  const input = /** @type {HTMLTextAreaElement} */ (h('textarea', { class: 'video-rem-i', rows: '3', autocomplete: 'off',
    placeholder: tp('visio.remark_enter_ph'), 'aria-label': tp('visio.remark_aria'),
    title: tp('visio.remark_tip') }));
  const choiceRow = h('div', { class: 'video-choice', role: 'group', 'aria-label': tp('visio.decide_block_aria'), hidden: true });
  const sendButton = h('button', { class: 'btn primary video-rem-e', type: 'button',
    disabled: true, title: tp('visio.send_remark_tip') },
  icons.envoi(), h('span', { text: tp('pt.send') }));
  // Content of the panel: caption, section, block history, remarks of the shown block
  const voLeg = h('p', { class: 'video-vo-leg' });
  const voSection = h('div', { class: 'video-vo-sec' });
  const voHist = h('div', { class: 'video-vo-hist', hidden: true });
  const voRemT = h('div', { class: 'video-vo-k' }, h('span', { text: tp('visio.remarks') }), remAccount);
  const voRem = h('ol', { class: 'video-vo-rem' });
  const body = h('div', { class: 'video-vo-body' }, voLeg, voSection, voHist, voRemT, voRem);
  const foldValue = h('button', { class: 'video-b visio-vo-replier', type: 'button',
    title: tp('visio.collapse_panel_tip') });
  foldValue.appendChild(icons.suiv());
  foldValue.appendChild(h('span', { class: 'video-b-t', text: tp('visio.collapse') }));
  opts.paneButton.appendChild(icons.prec());
  opts.paneButton.appendChild(h('span', { class: 'video-b-t', text: tp('visio.panel') }));
  return {
    opts, tid, A, err, remAccount, remN, input, choiceRow, buttons: [], choicesOfBlock: null,
    sendValue: false, sendButton, voLeg, voSection, voHist, voRemT, voRem, body, foldValue,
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
 * @param {PaneState} S
 * @param {string} bid
 */
function drawChoices(S, bid) {
  S.buttons = S.A.choix(bid).map((c, idx, all) => {
    const sc = viewerChoiceShortcut(c, idx, all);
    const b = /** @type {HTMLButtonElement} */ (h('button', { class: `video-ch st-${c.classe || 'neutre'}`, type: 'button', dataset: { cle: c.cle },
      'aria-pressed': 'false', title: `${c.libelle} (${sc})` },
    h('span', { text: c.libelle }),
    h('kbd', { class: 'video-ch-k', 'aria-hidden': 'true', text: sc })));
    b.addEventListener('click', (ev) => { ev.stopPropagation(); decide(S, c.cle); });
    return b;
  });
  clear(S.choiceRow).append(...S.buttons);
  S.choiceRow.hidden = !S.buttons.length;
  S.choiceRow.classList.toggle('many', S.buttons.length > 3);
}

/**
 * @param {PaneState} S
 */
function updateButtons(S) {
  const off = S.sendValue || !S.A.peutEcrire;
  for (const b of S.buttons) b.disabled = off;
  S.input.disabled = off;
  S.sendButton.disabled = off || !S.input.value.trim();
}

/**
 * Fills the caption, the section, the history and the remarks of the shown block.
 * @param {PaneState} S
 */
function content(S) {
  const p = S.opts.getItem();
  const bid = currentBlock(S);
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
 * The state of the shown block (set status, remarks), reread after each action.
 * @param {PaneState} S
 */
function reread(S) {
  const bid = currentBlock(S);
  if (bid === null) return;
  const e = S.A.lire(bid);
  if (bid !== S.choicesOfBlock) { S.choicesOfBlock = bid; drawChoices(S, bid); }
  for (const b of S.buttons) {
    const on = e.statut === b.dataset.cle;
    b.classList.toggle('on', on);
    b.setAttribute('aria-pressed', String(on));
  }
  S.remAccount.textContent = S.A.libelleRemarques(e.remarques);
  content(S);
  updateButtons(S);
  S.opts.updateStrip();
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
 * Folds or unfolds the panel: the image takes back the panel width.
 * @param {PaneState} S
 * @param {boolean} folded
 * @param {boolean} [keep]
 */
function fold(S, folded, keep = true) {
  const root = S.opts.getRoot();
  if (root) root.classList.toggle('pane-folded', folded);
  S.opts.paneButton.hidden = !folded;
  S.foldValue.setAttribute('aria-expanded', String(!folded));
  S.opts.paneButton.setAttribute('aria-expanded', String(!folded));
  if (keep) recordPane(folded);
  S.opts.measure();
  if (!folded) inputHeight(S);
}

/**
 * Connects the composer, the fold buttons and the send button.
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
}

/**
 * Builds the deck workshop panel mounted beside the image stage in `viewer.js`.
 * @param {PaneOptions} opts
 * @returns {{ el: HTMLElement, saisie: HTMLTextAreaElement, plier: (folded: boolean, keep?: boolean) => void,
 *   hauteurSaisie: () => void, replie: () => boolean, maj: () => void, decider: (key: string) => void }}
 */
export function createDeckPane(opts) {
  const S = createPaneState(opts);
  wirePane(S);
  const controls = h('div', { class: 'video-vo-controls' },
    S.choiceRow,
    S.err,
    S.input,
    h('div', { class: 'video-rem' },
      h('span', { class: 'video-rem-help' }, h('kbd', { text: tp('visio.key_enter') })),
      S.remN, S.sendButton));

  return {
    el: h('aside', { class: 'video-pane', 'aria-label': tp('visio.panel_aria') },
      h('div', { class: 'video-vo-head' }, h('span', { class: 'video-vo-title', text: tp('visio.this_block') }), S.foldValue),
      controls, S.body),
    saisie: S.input,
    plier: (/** @type {boolean} */ folded, /** @type {boolean} */ keep) => fold(S, folded, keep),
    hauteurSaisie: () => inputHeight(S),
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
