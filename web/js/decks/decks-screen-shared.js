/*
 * Odea v2 — decks-screen-shared.js: shared constants, SVG icon helper, page-scoped
 * draft storage, block naming, and local FileReader helper extracted from decks-screen.js.
 */

import { authorName } from '../messages/messages.js';
import { tp } from '../i18n/i18n-pure.js';
import { drafts, isSection, isLiveSection, headerTitle, readingTitle, cardTitle } from './decks-pure.js';

/**
 * @typedef {import('./decks-blocks-pure.js').DeckBlock} DeckBlock
 * @typedef {import('./decks-blocks-pure.js').DeckSection} DeckSection
 * @typedef {import('./decks-blocks-pure.js').DeckView} DeckView
 * @typedef {import('./decks-choices-pure.js').DeckChoice} DeckChoice
 * @typedef {import('./decks-anchors-pure.js').Anchor} Anchor
 * @typedef {import('./decks-anchors-pure.js').RenderedText} RenderedText
 * @typedef {import('../../../tests/front/types/api.generated.js').Apiv3DeckDetailResponse} DeckDoc
 * @typedef {ReturnType<typeof import('../documents/documents-pure.js').wordsOf>} DeckWords
 * @typedef {ReturnType<typeof drafts>} Drafts
 */

/**
 * A passage selected in a block card: the block and its anchor; `range` while it is selected.
 * @typedef {{ block: number, anchor: Anchor, range?: Range }} PassageSelection
 */

/**
 * A remark of the document discussion, as the screen reads it.
 * @typedef {{ id: number, block?: number | null, body?: string, author?: any, anchor?: { quote?: unknown } | null,
 *   created_at?: string | null, resolved_at?: string | null }} ScreenRemark `author`: an identity `authorName` reads
 */

/**
 * The state of the screen (`createWorkState`), as far as these modules read and write it.
 * @typedef {object} DeckState
 * @property {DeckDoc | null} doc
 * @property {DeckBlock[]} blocs
 * @property {string} filtre
 * @property {boolean} archives
 * @property {number | null} courant
 * @property {number | null} garde
 * @property {Set<number>} plusTard
 * @property {Map<number, string>} notes
 * @property {Set<number>} envoi
 * @property {string} sig
 * @property {string} mode
 * @property {number | null} entete
 * @property {boolean} demonte
 * @property {boolean} feuille
 * @property {boolean} menu
 * @property {string} sigRem
 * @property {string} sigCompo
 * @property {number} nListe
 * @property {boolean} fin
 * @property {FocusWanted | null} focus
 * @property {number | null} cible
 * @property {ScreenRemark[]} remarques
 * @property {unknown} remErreur
 * @property {boolean | null} depuisRetour
 * @property {Set<number>} remOuvertes
 * @property {string | null} vue
 * @property {PassageSelection | null} selection
 * @property {string} feuilleVue
 * @property {PassageSelection | null} passageCarte
 * @property {{ state?: string } | null} humain
 * @property {{ title: string } | null} suivant
 * @property {string | null} modeForce
 * @property {string} imgSize
 * @property {boolean} masquerDiff
 * @property {number} passeChoix
 * @property {Set<number>} saisieCarte
 * @property {number | null} modalBloc
 * @property {number | null} selectedRound
 * @property {number} latestRound
 * @property {any[]} allRounds the rounds as `deckRoundTabs` reads them
 */

/**
 * The element to focus after a rendering: its `data-f` key, the one to fall back on, and the
 * caret of an input.
 * @typedef {{ f?: string, repli?: string | null, selStart?: number | null, selEnd?: number | null,
 *   defiler?: boolean }} FocusWanted
 */

/**
 * A method `decks-screen.js` hands on through `(...a) => method(...a)` before it exists: a
 * fixed parameter list would refuse that spread. `any` for that reason only.
 * @typedef {(...args: any[]) => any} Forwarded
 */

/** The mutable locals the factories of the screen share.
 * @typedef {{ threadState: string | null, reviewGenInput: HTMLInputElement | null, reviewMore: boolean, actionsSig: string }} DeckLocal
 */

/**
 * Everything the factories of the screen receive from one another; each module picks what it
 * declares (decks-screen.js wires them).
 * @typedef {object} DeckDeps
 * @property {DeckState} state
 * @property {DeckLocal} local
 * @property {string} tid
 * @property {number} docId
 * @property {{ state?: string, subject?: string } | null | undefined} thread
 * @property {((thread: object) => void) | null | undefined} onThread
 * @property {Drafts} brs
 * @property {import('./decks-attachments-pure.js').KeptRenders} renders
 * @property {HTMLElement} actionsM
 * @property {HTMLElement} bDiff
 * @property {HTMLElement} bMenu
 * @property {HTMLElement} bModal
 * @property {HTMLElement} cardFlow
 * @property {HTMLElement} center
 * @property {HTMLElement} colsBar
 * @property {HTMLElement} composition
 * @property {HTMLElement} filterM
 * @property {HTMLElement} headRem
 * @property {HTMLElement} hostName
 * @property {HTMLElement} left
 * @property {HTMLElement} lineState
 * @property {HTMLElement} listRem
 * @property {HTMLElement} mProg
 * @property {HTMLElement} mSec
 * @property {HTMLElement} mSom
 * @property {HTMLElement} mToggle
 * @property {HTMLElement} menu
 * @property {HTMLElement} onTitle
 * @property {HTMLElement} reviewBarEl
 * @property {HTMLElement} right
 * @property {HTMLElement} roundTabsEl
 * @property {HTMLElement} seg
 * @property {HTMLElement} segG
 * @property {HTMLElement} selBar
 * @property {HTMLElement} selQ
 * @property {HTMLElement} sheet
 * @property {HTMLElement} sizeBar
 * @property {HTMLElement} stack
 * @property {HTMLElement} title
 * @property {HTMLElement} toggle
 * @property {ReturnType<typeof import('../core/menu.js').bindMenu>} menuCtrl
 * @property {() => DeckBlock[]} aShow
 * @property {(e: unknown) => void} actionError
 * @property {(action: string) => void} archiveAction
 * @property {(v: DeckView) => HTMLElement | null} banner
 * @property {(v: DeckView) => HTMLElement | null} draftBanner
 * @property {(id: number) => DeckBlock | null} block
 * @property {(b: DeckBlock) => HTMLElement | null} blockActions
 * @property {(b: DeckBlock) => Node} blockBody
 * @property {(b: DeckBlock) => Node} blockChip
 * @property {(id: number) => Node} blockLink
 * @property {() => number} boardCols
 * @property {(b: DeckBlock) => boolean} canCorrect
 * @property {() => boolean} canFile
 * @property {() => boolean} canWrite
 * @property {(b: DeckBlock, asTile?: boolean) => HTMLElement} card
 * @property {() => DeckChoice[]} choice
 * @property {(id: number, scroll: boolean) => void} choose
 * @property {() => void} chooseFiles
 * @property {(focus?: boolean) => void} closeWindow
 * @property {() => void} confirmArchiver
 * @property {(id: number) => void} correctDialog
 * @property {(id: number, key: string, later: boolean, mouse?: boolean) => unknown} decide
 * @property {(b: DeckBlock) => Node} decision
 * @property {(ev: null) => void} detachAction
 * @property {(force?: boolean) => void} draw
 * @property {() => void} drawActions
 * @property {() => void} drawBack
 * @property {(v: DeckView) => void} drawCenter
 * @property {() => void} drawLeft
 * @property {(v: DeckView) => void} drawMobile
 * @property {() => void} drawRemarks
 * @property {() => void} drawReviewBar
 * @property {(action: string) => unknown} exitPast
 * @property {() => void} focusInput
 * @property {() => void} goNext
 * @property {() => boolean} grid
 * @property {(b: DeckBlock, s?: DeckSection | null) => HTMLElement} header
 * @property {() => boolean} isNatureReading
 * @property {() => boolean} isPastRound
 * @property {() => boolean} laidOut
 * @property {(action: string) => unknown} listAction
 * @property {() => string} modeDoc
 * @property {(id: number) => void} moveDialog
 * @property {(b: DeckBlock) => Node | null} note
 * @property {(id: number) => void} openBlockModal
 * @property {(id: number) => void} openPassageDiscussion
 * @property {(open: boolean) => void} openSheet
 * @property {() => boolean} openThread
 * @property {(title: string, fill: (box: HTMLElement) => Node[], size?: string) => void} openWindow
 * @property {(zone: HTMLElement) => void} paintCardPassages
 * @property {(id: number) => number} panelOf the block that opens the panel of block `id`
 * @property {(anchor: { quote?: unknown } | null | undefined, n: number, cls?: string) => Node | null} passageQuote
 * @property {(id: number) => PassageSelection | null} pendingPassage
 * @property {(status: string) => HTMLElement} pill
 * @property {(b: DeckBlock) => Node | null} previousVerdictAndDiff
 * @property {(id: number) => void} propositionDialog
 * @property {(b: DeckBlock) => Node | null} propositionsMark
 * @property {() => unknown} read
 * @property {(b: DeckBlock | null) => string | null} readOnlyCauseFor
 * @property {(b: DeckBlock | null) => string | null} readOnlyReasonFor
 * @property {() => string} readingNote
 * @property {(audience: string) => unknown} reclassify
 * @property {() => void} renderBlockModal
 * @property {(id: number, text: string | undefined, cssClass: string) => Node} renderedText
 * @property {(btn?: HTMLButtonElement | null) => unknown} reopenThread
 * @property {(b: DeckBlock) => Node} sectionBody
 * @property {(b: DeckBlock) => HTMLElement | null} sectionAttachment
 * @property {(id: number) => void} chooseHeader
 * @property {(id: number) => void} historyDialog
 * @property {(sel: PassageSelection | null) => void} commentPassage
 * @property {() => void} sectionDialog
 * @property {(id: number, anchor: Anchor | null, text: string, opts?: { auto_resume?: boolean }) => Promise<unknown>} sendRemark
 * @property {() => void} setBanner
 * @property {(id: number) => void} setCurrent
 * @property {(sel: PassageSelection | null) => void} showBar
 * @property {(err: Element, e: unknown) => void} showRefusal
 * @property {() => void} signalDoc
 * @property {() => void} syncBack
 * @property {(body: Element) => RenderedText & { nodes: Text[] }} textModel
 * @property {() => unknown} togglePin
 * @property {() => void} updateHelp
 * @property {(b: DeckBlock) => Node} versionsButton
 * @property {(b: DeckBlock) => object | null} videoWorkshop
 * @property {() => DeckView} visible
 * @property {() => DeckWords} words
 */

export const REREAD_MS = 8000;
export const BUREAU_WIDTH = 900;
const NS = 'http://www.w3.org/2000/svg';

// The paths of the small icons (viewBox 0 0 16 16, stroke 1.6).
/** @type {Record<string, string[]>} */
const TRACES = {
  ok: ['M3 8.5l3.2 3L13 4.5'], x: ['M4 4l8 8', 'M12 4l-8 8'],
  refaire: ['M12.5 6.5A5 5 0 1 0 13 9', 'M13 3v3.5H9.5'],
  bulle: ['M3 3.5h10v7H7l-3 2.5v-2.5H3z'], tard: ['M8 14a5 5 0 1 0 0-10a5 5 0 1 0 0 10z', 'M8 6.5V9l1.6 1', 'M6.5 1.8h3'],
  retour: ['M10 3L5 8l5 5'], suivant: ['M6 3l5 5-5 5'], points: ['M3.5 8h.01', 'M8 8h.01', 'M12.5 8h.01'],
  ajout: ['M8 10.5V2.5', 'M4.8 5.7L8 2.5l3.2 3.2', 'M2.5 10.5v3h11v-3'],
  deplacer: ['M8 2.5v11', 'M5.2 5.2L8 2.5l2.8 2.7', 'M5.2 10.8L8 13.5l2.8-2.7'],
  pli: ['M5 6.5l3 3 3-3'], section: ['M3 4h10', 'M3 8h7', 'M3 12h7'],
  crayon: ['M10.5 2.8l2.7 2.7L6 12.7H3.3V10z', 'M9 4.3l2.7 2.7'], proposition: ['M5 2.5v6', 'M2 5.5h6', 'M8.5 12.5h5.5'],
  liste: ['M6 4h7.5', 'M6 8h7.5', 'M6 12h7.5', 'M2.6 4h.01', 'M2.6 8h.01', 'M2.6 12h.01'],
  grille: ['M2.5 2.5h4.3v4.3H2.5z', 'M9.2 2.5h4.3v4.3H9.2z', 'M2.5 9.2h4.3v4.3H2.5z', 'M9.2 9.2h4.3v4.3H9.2z'],
  commenter: ['M3 3.5h10v7H7l-3 2.5v-2.5H3z', 'M8 5.2v3.6', 'M6.2 7h3.6'],
  doc: ['M4.5 2h5l2.5 2.5V14h-7.5z', 'M9.5 2v2.5H12', 'M6.5 8h3.5', 'M6.5 10.5h3.5'],
  terminal: ['M2.5 3.5h11v9h-11z', 'M5 6.5l1.8 1.5L5 9.5', 'M8.5 10h2.5'],
  epingle: ['M10.2 1.6 14.4 5.8 12.9 6.4 10.6 8.7 10.9 11.6 9.9 12.6 7 9.7 3.1 13.6 2.4 12.9 6.3 9 3.4 6.1 4.4 5.1 7.3 5.4 9.6 3.1Z'],
};

/** @param {string} s @param {number} n */
export const abbreviate = (s, n) => (s.length > n ? `${s.slice(0, n - 1).trimEnd()}…` : s);

// Keyed by the status names blocks carry (documentChoices gives the choices those names).
/** @type {Record<string, string>} */
export const STATUS_ICON = { kept: 'ok', to_redo: 'refaire', discarded: 'x' };

// Phones (the grammar of "For You as cards"): a row of round buttons, a single accent: Kept,
// on the right under the thumb.
export const MOBILE_BUTTONS = ['discarded', 'to_redo'];

/** The type of a human author in the identities of the new contract. */
export const IDENTITY_HUMAN = 'human';

/** The choices are the default ones, in order: the row of rounds on phones. */
/** @param {DeckChoice[]} choice */
export const byDefault = (choice) => choice.length === 3 && ['kept', 'to_redo', 'discarded'].every((s, i) => choice[i].key === s);

/** @param {string} name */
export function ic(name, full = false) {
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

/** The browser storage, or null if refused (merely accessing it can raise). */
export function localStorage() { try { return globalThis.localStorage || null; } catch (e) { return null; } }

// Remark drafts live for the life of the page, not of the screen mount: closing then
// reopening the document finds them again, even when the browser refuses storage.
/** @type {Drafts | null} */
let pageDraftsValue = null;
export function pageDrafts() { return pageDraftsValue || (pageDraftsValue = drafts(localStorage())); }

/**
 * The short name of a block in the contents: its caption, else the start of its text;
 * `read`: of a document to read, its title if it has one.
 */
/** @param {DeckBlock} b */
export function shortName(b, read = false) {
  const s = isSection(b) ? headerTitle(b) : b.type === 'attachment' ? (b.caption || (b.attachment && b.attachment.name) || 'fichier')
    : (read && readingTitle(b)) || cardTitle(b) || String(b.content || '').replace(/[#*_`>[\]]/g, '').replace(/\s+/g, ' ').trim();
  return s.length > 70 ? s.slice(0, 69) + '…' : s;
}

/** @param {DeckBlock} b */
export const windowName = (b) => (isLiveSection(b) ? tp('trv.the_section', { nom: headerTitle(b) }) : `#${b.id} · ${shortName(b)}`);

/** @param {unknown} a */
export const nameIt = (a) => {
  try { return a ? String(authorName(a) || '').trim() : ''; } catch (e) { return ''; }
};

/**
 * The content of a local file as a `data:` URL (the page CSP admits `img-src data:`, not
 * `blob:`), for the tray thumbnail.
 */
/** @param {Blob} f @returns {Promise<string | ArrayBuffer | null>} */
export function readDataUrl(f) {
  return new Promise((ok, ko) => {
    const r = new FileReader();
    r.onload = () => ok(r.result);
    r.onerror = () => ko(r.error);
    r.readAsDataURL(f);
  });
}
