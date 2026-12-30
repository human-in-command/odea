
import { authorName } from '../messages/messages.ts';
import { localStorage, pageDrafts } from './decks-page-drafts.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { isSection, isLiveSection, isUntitledDiagram, headerTitle, readingTitle, cardTitle } from './decks-pure.ts';
import { diagramName } from './decks-table-pure.ts';
import { h } from '../core/core.ts';
import { blockChoices } from './decks-choices-pure.ts';
import { recommendedKey } from './decks-answer-pure.ts';

export type DeckBlock = import('./decks-blocks-pure.ts').DeckBlock;
export type DeckSection = import('./decks-blocks-pure.ts').DeckSection;
export type DeckView = import('./decks-blocks-pure.ts').DeckView;
export type DeckChoice = import('./decks-choices-pure.ts').DeckChoice;
export type Anchor = import('./decks-anchors-pure.ts').Anchor;
export type RenderedText = import('./decks-anchors-pure.ts').RenderedText;
export type DeckDoc = import('../../../tests/front/types/api.generated.js').Apiv3DeckDetailResponse;
export type DeckWords = ReturnType<typeof import('../documents/documents-pure.ts').wordsOf>;
export type Drafts = ReturnType<typeof pageDrafts> & { type: (id: number, v: unknown) => void };

export type PassageSelection = { block: number, anchor: Anchor, range?: Range };

export type ScreenRemark = { id: number, block?: number | null, body?: string, author?: any, anchor?: { quote?: unknown } | null,
   created_at?: string | null, resolved_at?: string | null };

export type DeckState = import('./decks-screen-work.ts').DeckState;

export type FocusWanted = { f?: string, repli?: string | null, selStart?: number | null, selEnd?: number | null,
   defiler?: boolean };

// Callback stubs pass (...args) => fn(...args) before wiring; requires any.
export type Forwarded = (...args: any[]) => any;

export type DeckLocal = import('./decks-screen-work.ts').DeckLocal;

export type DeckDeps = {
  state: DeckState;
  local: DeckLocal;
  tid: number;
  docId: number;
  thread: { state?: string, subject?: string } | null | undefined;
  onThread: ((thread: object) => void) | null | undefined;
  brs: Drafts;
  renders: import('./decks-attachments-pure.ts').KeptRenders;
  actionsM: HTMLElement;
  bDiff: HTMLElement;
  bOne: HTMLElement;
  drawOne: (v: DeckView) => void;
  bMenu: HTMLElement;
  bModal: HTMLElement;
  cardFlow: HTMLElement;
  center: HTMLElement;
  colsBar: HTMLElement;
  composition: HTMLElement;
  filterM: HTMLElement;
  headRem: HTMLElement;
  hostName: HTMLElement;
  left: HTMLElement;
  lineState: HTMLElement;
  listRem: HTMLElement;
  mProg: HTMLElement;
  mSec: HTMLElement;
  mSom: HTMLElement;
  menu: HTMLElement;
  onTitle: HTMLElement;
  answerEl: HTMLElement;
  right: HTMLElement;
  roundTabsEl: HTMLElement;
  seg: HTMLElement;
  segG: HTMLElement;
  selBar: HTMLElement;
  selQ: HTMLElement;
  sheet: HTMLElement;
  sizeBar: HTMLElement;
  stack: HTMLElement;
  title: HTMLElement;
  menuCtrl: ReturnType<typeof import('../core/menu.ts').bindMenu>;
  aShow: () => DeckBlock[];
  actionError: (e: unknown) => void;
  archiveAction: (action: 'archive' | 'restore') => void;
  banner: (v: DeckView) => HTMLElement | null;
  draftBanner: (v: DeckView) => HTMLElement | null;
  block: (id: number) => DeckBlock | null;
  blockActions: (b: DeckBlock) => HTMLElement | null;
  blockBody: (b: DeckBlock) => Node;
  blockChip: (b: DeckBlock) => Node;
  blockLink: (id: number) => Node;
  boardCols: () => number;
  canCorrect: (b: DeckBlock) => boolean;
  canFile: () => boolean;
  canWrite: () => boolean;
  card: (b: DeckBlock, asTile?: boolean) => HTMLElement;
  choice: () => DeckChoice[];
  choose: (id: number, scroll: boolean) => void;
  chooseFiles: () => void;
  closeWindow: (focus?: boolean) => void;
  confirmArchiver: () => void;
  correctDialog: (id: number) => void;
  decide: (id: number, key: string, later: boolean, mouse?: boolean) => unknown;
  toggleFavorite: (id: number) => unknown;
  decision: (b: DeckBlock) => Node;
  detachAction: (targetThread: number | null) => void;
  draw: (force?: boolean) => void;
  drawActions: () => void;
  drawBack: () => void;
  drawCenter: (v: DeckView) => void;
  drawLeft: () => void;
  drawMobile: (v: DeckView) => void;
  drawRemarks: () => void;
  drawAnswer: () => void;
  exitPast: () => unknown;
  focusInput: () => void;
  goNext: () => void;
  header: (b: DeckBlock, s?: DeckSection | null) => HTMLElement;
  isNatureReading: () => boolean;
  isPastRound: () => boolean;
  laidOut: () => boolean;
  listAction: (action: 'file' | 'unfile' | 'new') => unknown;
  modeDoc: () => string;
  moveDialog: (id: number) => void;
  note: (b: DeckBlock) => Node | null;
  openBlockModal: (id: number) => void;
  openPassageDiscussion: (id: number) => void;
  openSheet: (open: boolean) => void;
  openThread: () => boolean;
  openWindow: (title: string, fill: (box: HTMLElement) => Node[], size?: string) => void;
  paintCardPassages: (zone: HTMLElement) => void;
  panelOf: (id: number) => number;
  passageQuote: (anchor: { quote?: unknown } | null | undefined, n: number, cls?: string) => Node | null;
  pendingPassage: (id: number) => PassageSelection | null;
  pill: (status: string) => HTMLElement;
  previousVerdictAndDiff: (b: DeckBlock) => Node | null;
  propositionDialog: (id: number) => void;
  propositionsMark: (b: DeckBlock) => Node | null;
  read: () => unknown;
  readOnlyCauseFor: (b: DeckBlock | null) => string | null;
  readOnlyReasonFor: (b: DeckBlock | null) => string | null;
  readingNote: () => string;
  reclassify: (audience: DeckDoc['audience']) => unknown;
  renderBlockModal: () => void;
  renderedText: (id: number, text: string | undefined, cssClass: string) => Node;
  reopenThread: (btn?: HTMLButtonElement | null) => unknown;
  sectionBody: (b: DeckBlock) => Node;
  sectionAttachment: (b: DeckBlock) => HTMLElement | null;
  chooseHeader: (id: number) => void;
  historyDialog: (id: number) => void;
  commentPassage: (sel: PassageSelection | null) => void;
  sectionDialog: () => void;
  sendRemark: (id: number | null, anchor: Anchor | null, text: string) => Promise<unknown>;
  drawTable: (rows: import('./decks-blocks-pure.ts').DeckBlock[], all: import('./decks-blocks-pure.ts').DeckBlock[], group: import('./decks-table-pure.ts').TableGroup) => Node;
  setBanner: () => void;
  setCurrent: (id: number) => void;
  showBar: (sel: PassageSelection | null) => void;
  showRefusal: (err: Element, e: unknown) => void;
  signalDoc: () => void;
  syncBack: () => void;
  textModel: (body: Element) => RenderedText & { nodes: Text[] };
  togglePin: () => unknown;
  updateHelp: () => void;
  mediaViewer: (b: DeckBlock) => Record<string, unknown>;
  content: (b: DeckBlock, size: 'm' | 'l', write?: DeckDeps['renderedText']) => HTMLElement;
  fullScreen: (b: DeckBlock) => void;
  visible: () => DeckView;
  words: () => DeckWords;
};

export const REREAD_MS = 8000;
export const BUREAU_WIDTH = 900;
const NS = 'http://www.w3.org/2000/svg';

const TRACES: Record<string, string[]> = {
  ok: ['M3 8.5l3.2 3L13 4.5'], x: ['M4 4l8 8', 'M12 4l-8 8'],
  refaire: ['M12.5 6.5A5 5 0 1 0 13 9', 'M13 3v3.5H9.5'],
  bulle: ['M3 3.5h10v7H7l-3 2.5v-2.5H3z'], tard: ['M8 14a5 5 0 1 0 0-10a5 5 0 1 0 0 10z', 'M8 6.5V9l1.6 1', 'M6.5 1.8h3'],
  retour: ['M10 3L5 8l5 5'], suivant: ['M6 3l5 5-5 5'], points: ['M3.5 8h.01', 'M8 8h.01', 'M12.5 8h.01'],
  ajout: ['M8 10.5V2.5', 'M4.8 5.7L8 2.5l3.2 3.2', 'M2.5 10.5v3h11v-3'],
  deplacer: ['M8 2.5v11', 'M5.2 5.2L8 2.5l2.8 2.7', 'M5.2 10.8L8 13.5l2.8-2.7'],
  agrandir: ['M9.5 2.5h4v4', 'M13.5 2.5l-4.5 4.5', 'M6.5 13.5h-4v-4', 'M2.5 13.5L7 9'],
  pli: ['M5 6.5l3 3 3-3'], section: ['M3 4h10', 'M3 8h7', 'M3 12h7'],
  crayon: ['M10.5 2.8l2.7 2.7L6 12.7H3.3V10z', 'M9 4.3l2.7 2.7'], proposition: ['M5 2.5v6', 'M2 5.5h6', 'M8.5 12.5h5.5'],
  etoile: ['M8 2.2l1.75 3.55 3.9.57-2.83 2.75.67 3.9L8 11.13l-3.49 1.84.67-3.9L2.35 6.32l3.9-.57z'],
  liste: ['M6 4h7.5', 'M6 8h7.5', 'M6 12h7.5', 'M2.6 4h.01', 'M2.6 8h.01', 'M2.6 12h.01'],
  commenter: ['M3 3.5h10v7H7l-3 2.5v-2.5H3z', 'M8 5.2v3.6', 'M6.2 7h3.6'],
  doc: ['M4.5 2h5l2.5 2.5V14h-7.5z', 'M9.5 2v2.5H12', 'M6.5 8h3.5', 'M6.5 10.5h3.5'],
  terminal: ['M2.5 3.5h11v9h-11z', 'M5 6.5l1.8 1.5L5 9.5', 'M8.5 10h2.5'],
  epingle: ['M10.2 1.6 14.4 5.8 12.9 6.4 10.6 8.7 10.9 11.6 9.9 12.6 7 9.7 3.1 13.6 2.4 12.9 6.3 9 3.4 6.1 4.4 5.1 7.3 5.4 9.6 3.1Z'],
};

export const abbreviate = (s: string, n: number) => (s.length > n ? `${s.slice(0, n - 1).trimEnd()}…` : s);

export const STATUS_ICON: Record<string, string> = { kept: 'ok', to_redo: 'refaire', discarded: 'x' };

export const MOBILE_BUTTONS = ['discarded', 'to_redo'];

export const IDENTITY_HUMAN = 'human';

export const byDefault = (choice: DeckChoice[]) => choice.length === 3 && ['kept', 'to_redo', 'discarded'].every((s, i) => choice[i].key === s);

export function ic(name: string, full = false) {
  const svg = document.createElementNS(NS, 'svg');
  for (const [k, v] of [['viewBox', '0 0 16 16'], ['aria-hidden', 'true'], ['class', 'trv-ic']]) svg.setAttribute(k, v);
  for (const d of TRACES[name]) {
    const p = document.createElementNS(NS, 'path');
    for (const [k, v] of [['d', d], ['fill', full ? 'currentColor' : 'none'], ['stroke', 'currentColor'],
      ['stroke-width', name === 'points' ? '2.6' : name === 'epingle' ? '1.3' : '1.6'],
      ['stroke-linejoin', 'round'], ['stroke-linecap', 'round']]) p.setAttribute(k, v);
    svg.appendChild(p);
  }
  return svg;
}

export { localStorage, pageDrafts };

export function shortName(b: DeckBlock, read = false, rank = 0) {
  const s = isSection(b) ? headerTitle(b) : isUntitledDiagram(b) ? diagramName(rank) : b.type === 'attachment' ? (b.caption || (b.attachment && b.attachment.name) || 'fichier')
    : (read && readingTitle(b)) || cardTitle(b) || String(b.content || '').replace(/[#*_`>[\]]/g, '').replace(/\s+/g, ' ').trim();
  return s.length > 70 ? s.slice(0, 69) + '…' : s;
}

export const windowName = (b: DeckBlock) => (isLiveSection(b) ? tp('trv.the_section', { nom: headerTitle(b) }) : `#${b.id} · ${shortName(b)}`);

export const nameIt = (a: unknown) => {
  try { return a ? String(authorName(a) || '').trim() : ''; } catch (e) { return ''; }
};

// Page CSP allows img-src data:, not blob:.
export function readDataUrl(f: Blob): Promise<string | ArrayBuffer | null> {
  return new Promise((ok, ko) => {
    const r = new FileReader();
    r.onload = () => ok(r.result);
    r.onerror = () => ko(r.error);
    r.readAsDataURL(f);
  });
}

export function readableChoices(b: DeckBlock) {
  const advised = recommendedKey(b);
  return h('ul', { class: 'trv-choices-ro', 'aria-label': tp('te.decide_aria') },
    blockChoices((b as Parameters<typeof blockChoices>[0])).map((c) => h('li', { class: b.status === c.key ? 'on' : '' },
      h('span', { text: c.label }),
      c.key === advised ? h('span', { class: 'trv-advice', text: tp('pt.recommended_badge') }) : null)));
}
