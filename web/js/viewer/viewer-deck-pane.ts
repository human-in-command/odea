import { tp } from '../i18n/i18n-pure.ts';
import { appendAll, clear, h, doSessionName, when } from '../core/core.ts';
import { createRefsStore } from '../core/refs-pure.ts';
import { createMarkdownEngine } from '../messages/messages-markdown.ts';
import { readableExcerpt } from '../for-you/for-you-pure.ts';
import { recommendedKey } from '../decks/decks-answer-pure.ts';
import { blockContext, viewerChoiceShortcut } from './viewer-pure.ts';
import type { DeckBlock, DeckRemark, ViewerImage } from './viewer-pure.ts';
import { panelOfBlock, panelQuestion, panelSlideAdvice, remarkSubject } from './viewer-advice-pure.ts';
import type { AdviceBlock } from './viewer-advice-pure.ts';

const md = createMarkdownEngine({
  resolvedRefs: createRefsStore(),
  mathEl: () => null,
  waitingInMaths: () => h('span'),
  observeWideBlock: null,
});

export type DeckChoice = { cle: string; libelle: string; classe?: string };
export type DeckState = { status: string | null; remarks: unknown };
export type DeckAssembly = {
  choix: (bid: string) => DeckChoice[];
  lire: (bid: string) => DeckState;
  libelleRemarques: (remarks: unknown) => string;
  contexte?: () => { blocks?: DeckBlock[]; remarks?: DeckRemark[] } | null;
  note: (bid: string) => string | null;
  decider: (bid: string, key: string) => Promise<unknown>;
  remarquer: (bid: string, text: string) => Promise<unknown>;
  draft?: { read: (bid: string) => string; keep: (bid: string, text: string) => void };
  leave?: () => void;
  canWrite: boolean;
  classeDe?: (status: string) => string;
  miniature?: (id: number | string) => unknown;
  onKey?: (key: string, bid: string) => { status?: string } | null;
};

type PaneOptions = {
  tid: number | string;
  A: DeckAssembly;
  getItem: () => Partial<ViewerImage>;
  paneButton: HTMLElement;
  getRoot: () => HTMLElement | null;
  measure: () => void;
  updateStrip: () => void;
  icons: Record<string, () => Element>;
};

const KEY_PANE = 'odea.visio.volet';

export function foldedPane(): boolean {
  try { return localStorage.getItem(KEY_PANE) === 'replie'; } catch (e) { return false; }
}

function recordPane(folded: boolean): void {
  try {
    if (folded) localStorage.setItem(KEY_PANE, 'replie');
    else localStorage.removeItem(KEY_PANE);
  } catch (e) { /* in memory */ }
}

type PaneState = {
  opts: PaneOptions;
  tid: number | string;
  A: DeckAssembly;
  err: HTMLElement;
  remAccount: HTMLElement;
  remN: HTMLElement;
  input: HTMLTextAreaElement;
  choiceRow: HTMLElement;
  buttons: HTMLButtonElement[];
  stripButtons: HTMLButtonElement[];
  choicesOfBlock: string | null;
  sendValue: boolean;
  sendButton: HTMLButtonElement;
  voQ: HTMLElement;
  voAdv: HTMLElement;
  qBlock: HTMLElement;
  remAbout: HTMLElement;
  voLeg: HTMLElement;
  voSection: HTMLElement;
  voHist: HTMLElement;
  voRemT: HTMLElement;
  voRem: HTMLElement;
  body: HTMLElement;
  foldValue: HTMLElement;
  stripEl: HTMLElement;
  stripQ: HTMLElement;
  stripRow: HTMLElement;
  stripNote: HTMLButtonElement;
  stripAnswer: HTMLButtonElement;
  stripAnswerText: HTMLElement;
  stripErr: HTMLElement;
  focusBack: HTMLElement | null;
};

function createPaneState(opts: PaneOptions): PaneState {
  const { tid, A } = opts;
  const err = h('p', { class: 'video-err', role: 'alert', hidden: true });
  const remAccount = h('span', { class: 'video-rem-c' });
  const remN = h('span', { class: 'video-rem-n', 'aria-hidden': 'true', text: '0' });
  const input = h('textarea', { class: 'video-rem-i', rows: '3', autocomplete: 'off',
    placeholder: tp('visio.note_enter_ph'), 'aria-label': tp('visio.remark_aria'),
    title: tp('visio.note_tip') }) as HTMLTextAreaElement;
  const choiceRow = h('div', { class: 'video-choice', role: 'group', 'aria-label': tp('visio.decide_block_aria'), hidden: true });
  const sendButton = h('button', { class: 'btn primary video-rem-e', type: 'button',
    disabled: true, title: tp('visio.note_btn_tip') }, h('span', { text: tp('visio.note_btn') })) as HTMLButtonElement;
  const voQ = h('p', { class: 'video-q', hidden: true });
  const voAdv = h('div', { class: 'video-q-adv msg-body', hidden: true });
  const qBlock = h('div', { class: 'video-q-block', hidden: true }, voQ, voAdv);
  const remAbout = h('p', { class: 'video-rem-about' });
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
  const stripQ = h('p', { class: 'video-deck-q', hidden: true });
  const stripNote = h('button', { class: 'video-deck-note', type: 'button', title: tp('visio.comment_tip') },
    h('span', { text: tp('visio.comment_btn') })) as HTMLButtonElement;
  const stripAnswerText = h('span', { text: tp('visio.answer_btn') });
  const stripAnswer = h('button', { class: 'video-deck-answer', type: 'button', hidden: true }, stripAnswerText) as HTMLButtonElement;
  const stripErr = h('p', { class: 'video-err video-deck-err', role: 'alert', hidden: true });
  const stripRow = h('div', { class: 'video-deck-ch', role: 'group', 'aria-label': tp('visio.decide_block_aria'), hidden: true });
  const stripEl = h('div', { class: 'video-deck-strip' },
    h('div', { class: 'video-deck-top' }, stripQ, stripAnswer, stripNote), stripRow, stripErr);
  return {
    opts, tid, A, err, remAccount, remN, input, choiceRow, buttons: [], stripButtons: [], choicesOfBlock: null,
    sendValue: false, sendButton, voQ, voAdv, qBlock, remAbout, voLeg, voSection, voHist, voRemT, voRem, body, foldValue,
    stripEl, stripQ, stripRow, stripNote, stripAnswer, stripAnswerText, stripErr, focusBack: null,
  };
}

function say(S: PaneState, m: string): void {
  S.err.textContent = m || '';
  S.err.hidden = !m;
  S.stripErr.textContent = m || '';
  S.stripErr.hidden = !m;
}

function inputHeight(S: PaneState): void {
  const input = S.input;
  if (!input.isConnected || !input.getClientRects().length) return;
  input.style.height = 'auto';
  const edge = input.offsetHeight - input.clientHeight;
  input.style.height = `${input.scrollHeight + edge}px`;
}

function currentBlock(S: PaneState): string | null {
  const bid = S.opts.getItem().bloc;
  return bid ?? null;
}

function deckOf(S: PaneState, bid: string): { question: string; advice: string; reco: string | null } {
  const { blocks } = (S.A.contexte && S.A.contexte()) || { blocks: null };
  const panel = panelOfBlock(Array.isArray(blocks) ? (blocks as AdviceBlock[]) : null, bid);
  return {
    question: panelQuestion(panel),
    advice: panelSlideAdvice(panel, bid),
    reco: panel ? recommendedKey(panel as Parameters<typeof recommendedKey>[0]) : null,
  };
}

function choiceButton(S: PaneState, c: DeckChoice, idx: number, all: DeckChoice[], compact: boolean): HTMLButtonElement {
  const sc = viewerChoiceShortcut(c, idx, all);
  const label = c.libelle;
  const b = h('button', { class: `video-ch st-${c.classe || 'neutre'}`, type: 'button', dataset: { key: c.cle, label, sc },
    'aria-pressed': 'false', title: `${label} (${sc})` },
  compact ? null : h('kbd', { class: 'video-ch-k', 'aria-hidden': 'true', text: sc }),
  h('span', { class: 'video-ch-l', text: label }),
  h('span', { class: 'video-ch-reco', text: tp('pt.recommended_badge'), hidden: true })) as HTMLButtonElement;
  b.addEventListener('click', (ev) => { ev.stopPropagation(); decide(S, c.cle); });
  return b;
}

function drawChoices(S: PaneState, bid: string): void {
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

function markRecommended(S: PaneState, reco: string | null): void {
  for (const b of [...S.buttons, ...S.stripButtons]) {
    const label = b.dataset.label || '';
    const sc = b.dataset.sc || '';
    const on = !!reco && b.dataset.key === reco;
    b.classList.toggle('reco', on);
    const badge = b.querySelector('.video-ch-reco');
    if (badge) (badge as HTMLElement).hidden = !on;
    b.title = on ? tp('te.choice_recommended', { label }) : `${label} (${sc})`;
  }
  const name = S.voQ.hidden ? '' : S.voQ.textContent || '';
  S.choiceRow.setAttribute('aria-label', name || tp('visio.decide_block_aria'));
  S.stripRow.setAttribute('aria-label', name || tp('visio.decide_block_aria'));
}

function updateButtons(S: PaneState): void {
  const off = S.sendValue || !S.A.canWrite;
  for (const b of [...S.buttons, ...S.stripButtons]) b.disabled = off;
  S.stripAnswer.disabled = off;
  S.input.disabled = off;
  S.sendButton.disabled = off || !S.input.value.trim();
}

function content(S: PaneState, deck: { question: string; advice: string }): void {
  const p = S.opts.getItem();
  const bid = currentBlock(S);
  const qText = readableExcerpt(deck.question);
  S.voQ.textContent = qText;
  S.voQ.hidden = !qText;
  clear(S.voAdv);
  if (deck.advice) S.voAdv.append(...md.renderText(deck.advice));
  S.voAdv.hidden = !deck.advice;
  S.qBlock.hidden = !qText && !deck.advice;
  S.stripQ.textContent = qText;
  S.stripQ.hidden = !qText;
  const subject = remarkSubject(p);
  S.remAbout.textContent = !subject ? tp('visio.remark_about_block')
    : subject.kind === 'caption' ? tp('visio.remark_about', { what: subject.text })
      : tp('visio.remark_about_rank', { n: subject.n });
  const ownLeg = readableExcerpt(p.block && typeof p.block.caption === 'string' ? p.block.caption : '');
  const leg = ownLeg || (!deck.question ? readableExcerpt(p.titre || '') : '');
  S.voLeg.textContent = leg || readableExcerpt(p.name || '');
  S.voLeg.classList.toggle('sans', !leg);
  const rawCtx = ((S.A.contexte && S.A.contexte()) || {}) as { blocks?: DeckBlock[]; remarks?: DeckRemark[] };
  const c = bid !== null && Array.isArray(rawCtx.blocks)
    ? blockContext(rawCtx.blocks, rawCtx.remarks, bid)
    : { section: null, remarks: null };
  clear(S.voSection);
  S.voSection.hidden = !c.section;
  if (c.section) {
    const secTitle = readableExcerpt(c.section.titre);
    appendAll(S.voSection, [h('div', { class: 'video-vo-k', text: tp('visio.section') }),
      secTitle ? h('p', { class: 'video-vo-st', text: secTitle }) : null,
      c.section.texte ? h('div', { class: 'video-vo-sx msg-body' }, md.renderText(c.section.texte)) : null]);
  }
  clear(S.voHist);
  const blk = bid !== null && Array.isArray(rawCtx.blocks)
    ? rawCtx.blocks.find((x) => x && x.id === bid) : null;
  if (blk) {
    const ver = blk.version || 1;
    const who = blk.author ? doSessionName(blk.author) : (p.auteur ? doSessionName(p.auteur as Parameters<typeof doSessionName>[0]) : '');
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
  if (Array.isArray(c.remarks)) {
    if (Array.isArray(rawCtx.remarks)) S.remAccount.textContent = S.A.libelleRemarques(c.remarks.length);
    S.voRemT.hidden = false;
    S.voRem.hidden = !c.remarks.length;
    for (const r of c.remarks) {
      S.voRem.appendChild(h('li', { class: 'video-vo-r' },
        h('div', { class: 'video-vo-rh' }, h('b', { text: r.author ? doSessionName(r.author) : '' }),
          h('span', { text: r.created_at ? when(r.created_at) : '' })),
        h('div', { class: 'video-vo-rt msg-body' }, md.renderText(String(r.body || '')))));
    }
  } else {
    S.voRem.hidden = true;
  }
}

function layoutStrip(S: PaneState): void {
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

function reread(S: PaneState): void {
  const bid = currentBlock(S);
  if (bid === null) return;
  const e = S.A.lire(bid);
  if (bid !== S.choicesOfBlock) { S.choicesOfBlock = bid; drawChoices(S, bid); }
  const deck = deckOf(S, bid);
  for (const b of [...S.buttons, ...S.stripButtons]) {
    const on = e.status === b.dataset.key;
    b.classList.toggle('on', on);
    b.setAttribute('aria-pressed', String(on));
  }
  const chosen = S.buttons.find((b) => b.classList.contains('on'));
  S.stripAnswerText.textContent = chosen ? `${chosen.dataset.label} ✓` : tp('visio.answer_btn');
  markRecommended(S, deck.reco);
  S.remAccount.textContent = S.A.libelleRemarques(e.remarks);
  content(S, deck);
  updateButtons(S);
  S.opts.updateStrip();
  layoutStrip(S);
  S.opts.measure();
}

async function decide(S: PaneState, key: string): Promise<void> {
  const bid = currentBlock(S);
  if (bid === null || S.sendValue || !S.A.canWrite) return;
  S.sendValue = true;
  say(S, '');
  updateButtons(S);
  try { await S.A.decider(bid, key); } finally { S.sendValue = false; }
  say(S, S.A.note(bid) || '');
  reread(S);
}

async function send(S: PaneState): Promise<void> {
  const bid = currentBlock(S);
  const t = S.input.value.trim();
  if (bid === null || !t || S.sendValue || !S.A.canWrite) return;
  S.sendValue = true;
  say(S, '');
  updateButtons(S);
  try {
    await S.A.remarquer(bid, t);
    if (S.A.draft) S.A.draft.keep(bid, '');
    S.input.value = '';
    S.remN.textContent = '0';
    inputHeight(S);
  } catch (e) { say(S, ((e as { body?: { why?: string } }).body && (e as { body?: { why?: string } }).body!.why) || (e as { message?: string }).message || tp('visio.remark_failed')); }
  S.sendValue = false;
  updateButtons(S);
  reread(S);
  S.voRem.scrollIntoView({ block: 'end' });
  if (S.err.hidden && S.input.isConnected) S.input.blur();
}

function fold(S: PaneState, folded: boolean, keep = true): void {
  const root = S.opts.getRoot();
  if (root) {
    root.classList.toggle('pane-folded', folded);
    if (folded) root.classList.remove('show-choices');
  }
  if (folded && S.focusBack) {
    const back = S.focusBack;
    S.focusBack = null;
    back.focus();
  }
  S.opts.paneButton.hidden = !folded;
  S.foldValue.setAttribute('aria-expanded', String(!folded));
  S.opts.paneButton.setAttribute('aria-expanded', String(!folded));
  if (keep) recordPane(folded);
  if (folded) layoutStrip(S);
  S.opts.measure();
  if (!folded) inputHeight(S);
}

function openSheet(S: PaneState, withChoices: boolean): void {
  S.focusBack = withChoices ? S.stripAnswer : S.stripNote;
  fold(S, false);
  const root = S.opts.getRoot();
  if (root) root.classList.toggle('show-choices', withChoices);
  if (!withChoices) S.input.focus();
}

function wirePane(S: PaneState): void {
  const { input, sendButton, foldValue, opts } = S;
  sendButton.addEventListener('click', (ev) => { ev.stopPropagation(); send(S); });
  input.addEventListener('input', () => {
    const bid = currentBlock(S);
    if (bid !== null && S.A.draft) S.A.draft.keep(bid, input.value);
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

export function createDeckPane(opts: PaneOptions): {
  el: HTMLElement;
  strip: HTMLElement;
  saisie: HTMLTextAreaElement;
  plier: (folded: boolean, keep?: boolean) => void;
  hauteurSaisie: () => void;
  replie: () => boolean;
  maj: () => void;
  decider: (key: string) => void;
} {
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
    plier: (folded: boolean, keep?: boolean) => fold(S, folded, keep),
    hauteurSaisie: () => { inputHeight(S); layoutStrip(S); },
    replie: () => {
      const root = opts.getRoot();
      return !!root && root.classList.contains('pane-folded');
    },
    maj() {
      const bid = currentBlock(S);
      S.input.value = bid !== null && S.A.draft ? S.A.draft.read(bid) : '';
      S.remN.textContent = String(S.input.value.length);
      inputHeight(S);
      say(S, '');
      S.body.scrollTop = 0;
      reread(S);
    },
    decider: (key: string) => decide(S, key),
  };
}
