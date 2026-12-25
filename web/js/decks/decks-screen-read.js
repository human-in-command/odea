/*
 * Odea v2 — the user's interface, decks-screen-read.js:
 * the document of the deck screen as it is read: what is visible, the blocks and panels, the reading mode, the names, the help line, and the read of the document from the server with its banners.
 *
 * Native ES module, no build tool; entry point and loading rules: decks-screen.js.
 */

import { api, clear, errorBox, h, when } from '../core/core.js';
import { rememberRefs } from '../messages/messages.js';
import { originThreadInfo, attachedThreadsList, lineState as listState, archiveBannerLabel, filedBannerLabel, wordsOf } from '../documents/documents-pure.js';
import { remarkListPath, documentChoices, blockChoices, accounts, isContent, withPanels, remarkList, onlyNew, filteredView, phoneView } from './decks-pure.js';
import { onScreen, shownBlocks, versionAsked, versionToHold } from './decks-version-pure.js';
import { tn, tp } from '../i18n/i18n-pure.js';
import { isReadOnlyKind, threadBannerState } from './decks-pure.js';
import { choiceHolder, screenBlock } from './decks-screen-work.js';

/** @typedef {import('./decks-screen-work.js').DeckState} DeckState */
/** @typedef {import('./decks-screen-work.js').ScreenBlock} ScreenBlock */
/** @typedef {import('./decks-screen-work.js').DeckLocal} DeckLocal */
/** @typedef {import('./decks-screen-work.js').DeckDoc} DeckDoc */
/** @typedef {import('./decks-screen-work.js').Failure} Failure */
/** @typedef {import('../../../tests/front/types/api.generated.js').ContentDeckRemarkListResponse} RemarkPage */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3UIDeckDetailResponse} DeckDetail */
/** @typedef {import('./decks-remarks-pure.js').DeckRemark} DeckRemark */
/** @typedef {import('./decks-choices-pure.js').DeckChoice} DeckChoice */

/**
 * @typedef {{
 *   state: DeckState, backLine: HTMLElement, draw: (force?: boolean) => void, right: HTMLElement,
 *   sheet: HTMLElement, mSom: HTMLElement, help: HTMLElement,
 *   SHORTCUTS: Record<'trancher' | 'lire', (choices: DeckChoice[]) => string[][]>,
 *   tid: number, docId: number, onDocument: ((doc: object) => void) | null, visitLine: HTMLElement,
 *   hostName: HTMLElement, lineState: HTMLElement, drawRoundTabs: () => void,
 *   drawActions: () => void, drawAnswer: () => void,
 *   readOnlyReasonFor: (block?: ScreenBlock | null) => string, docBanner: HTMLElement,
 *   local: DeckLocal, reopenThread: (button: HTMLButtonElement) => void,
 *   archiveAction: (action: 'restore') => void, listAction: (action: 'unfile') => void,
 *   detachAction: (targetThread: number | null) => void,
 *   announceVisit: () => Promise<void>,
 * }} ReadContext
 */

/**
 * What is visible of the deck: the view under the filter, and what is new since the feedback.
 * @param {ReadContext} ctx
 * @param {() => DeckChoice[]} choice
 */
function createView({ state, backLine, draw }, choice) {
  const visible = () => {
    const v = filteredView(aShow(), state.filter, choice());
    return state.mode === 'mobile' ? phoneView(v) : v;
  };
  const ids = () => visible().cards.map((b) => b.id);
  // what is new since the human's last feedback (`doc.retour`, deck to decide); `aShow`:
  // the blocks the view and its filters apply to
  const fresh = () => {
    const r = state.doc && state.doc.feedback;
    return r && r.new && r.new.length ? onlyNew(state.blocks, r.new) : [];
  };
  const aShow = () => (state.sinceFeedback && accounts(fresh(), choice()).tout ? fresh() : state.blocks);
  // read only while something is new since the feedback, which the document then carries
  const feedbackAt = () => /** @type {string} */ (state.doc?.feedback?.at);
  let backSig = '';
  function drawBack() {
    const n = accounts(fresh(), choice()).tout;
    const total = accounts(state.blocks, choice()).tout;
    const sig = n ? `${n}|${total}|${state.sinceFeedback}|${feedbackAt()}` : '';
    if (sig === backSig) return;
    backSig = sig;
    backLine.hidden = !n;
    if (!n) { clear(backLine); return; }
    const alone = !!state.sinceFeedback;
    const b = h('button', { class: 'btn small', type: 'button', dataset: { f: 'depuis' },
      text: alone ? tp('trv.depuis_tout', { n: total }) : tp('trv.depuis_seuls') });
    b.addEventListener('click', () => { showSinceBack(!state.sinceFeedback); draw(true); });
    clear(backLine).append(h('span', { text: tn(alone ? 'trv.depuis_on' : 'trv.depuis_off', n, { quand: when(feedbackAt()) }) }), b);
  }
  function showSinceBack(/** @type {boolean} */ yes) {
    state.sinceFeedback = yes;
    state.filter = 'tout';
    state.atEnd = false;
    state.sig = '';
  }

  return { visible, ids, aShow, fresh, drawBack };
}

/**
 * The blocks and panels, the reading mode, the names and the help line.
 * @param {ReadContext} ctx
 */
function createNames({ state, right, sheet, mSom, help, SHORTCUTS }) {
  const block = (/** @type {number | null} */ id) => state.blocks.find((b) => b.id === id) || null;
  /** The block that opens the panel of block `id`: its card, its choices, its verdict. */
  const panelOf = (/** @type {number} */ id) => { const b = block(id); return b && isContent(b) ? /** @type {number} */ (b.panel) : id; };
  const isNatureReading = () => isReadOnlyKind(state.doc);
  // Single unified view: no Page / Board / Grid switch on desktop.
  const modeDoc = () => 'planche';
  /** The agent placed the panels itself: nothing is arranged, no size to pick. */
  const laidOut = () => !!(state.doc && state.doc.laid_out);
  const boardCols = () => laidOut() ? 1 : (state.imgSize === 's' ? 3 : state.imgSize === 'l' ? 1 : 2);
  // "assemblage" or "document", and their articles
  const words = () => wordsOf(state.doc);

  /** The names set at mount, before the document is read. */
  function setNames() {
    const m = words();
    right.setAttribute('aria-label', tp('te.disc_of', { du: m.du }));
    sheet.setAttribute('aria-label', tp('te.disc_of', { du: m.du }));
    mSom.setAttribute('aria-label', tp('te.in_ce', { ce: m.ce }));
  }
  // the choices set by the agent, the default ones otherwise
  const choice = () => documentChoices(state.doc);
  let modeHelp = '';
  function updateHelp() {
    // those of the panel being read: without choices, nothing to decide from the keyboard
    const b = block(state.current);
    const ch = b ? blockChoices(choiceHolder(b)) : choice();
    const mode = !ch.length ? 'lire' : 'trancher';
    const sig = `${mode}|${ch.map((c) => c.key).join(',')}`;
    if (sig === modeHelp) return;
    modeHelp = sig;
    clear(help).append(...SHORTCUTS[mode](ch).map((/** @type {string[]} */ [k, t]) => h('span', { class: k === tp('te.key_space') ? 'tard' : null },
      ...k.split(' ').map((x) => h('kbd', { text: x })), t)));
  }
  /**
   * Show `id` by the person's choice (click, J / K, gesture); a chosen heading gives way.
   */
  const setCurrent = (/** @type {number} */ id) => { state.current = id; state.lastChosen = id; state.sectionHeader = null; };

  return { block, panelOf, isNatureReading, modeDoc, laidOut, boardCols, words, setNames, choice, updateHelp, setCurrent };
}

/**
 * The read of the document and of its remarks from the server.
 * @param {ReadContext} ctx
 * @param {{ fresh: () => ScreenBlock[], choice: () => DeckChoice[], setNames: () => void, updateHelp: () => void, signalDoc: () => void, setBanner: () => void }} screen
 */
function createReader({ state, tid, docId, visitLine, lineState, drawRoundTabs, drawActions, drawAnswer, draw, announceVisit }, { fresh, choice, setNames, updateHelp, signalDoc, setBanner }) {
  async function readRemarks() {
    const items = /** @type {DeckRemark[]} */ ([]);
    let after = /** @type {string | null} */ (null);
    for (let i = 0; i < 20; i++) {
      const q = new URLSearchParams({ limit: '200' });
      if (after) q.set('after', after);
      /** @type {RemarkPage} */
      const page = await api('GET', `${remarkListPath(tid, docId)}?${q}`);
      if (page) rememberRefs(page.refs, (page.items || []).map((r) => r && r.body).filter(Boolean));
      for (const r of (page && page.items) || []) {
        const v = remarkList(r);
        // the cast is needed: the pure rule types a remark loosely; the server always sends its id
        if (v) items.push(/** @type {DeckRemark} */ (/** @type {unknown} */ (v)));
      }
      if (!page || !page.has_more || !page.next_cursor) break;
      after = page.next_cursor;
    }
    return items;
  }



  async function read() {
    const gone = Date.now();
    try {
      const qs = new URLSearchParams();
      if (state.archives) qs.set('archived', 'true');
      const asked = versionAsked(state);
      if (asked !== null) qs.set('round', String(asked));
      const qStr = qs.toString();
      /** @type {DeckDetail} */
      const d = await api('GET', `/api/v3/ui/threads/${tid}/decks/${docId}${qStr ? `?${qStr}` : ''}`);
      if (state.unmounted) return false;
      const deckTexts = /** @type {string[]} */ ([]);
      for (const b of (d && d.blocks) || []) {
        if (b && b.content) deckTexts.push(b.content);
        for (const rm of (b && b.remarks) || []) if (rm && rm.body) deckTexts.push(rm.body);
      }
      for (const rm of (d && d.global_remarks) || []) if (rm && rm.body) deckTexts.push(rm.body);
      rememberRefs(d && d.refs, deckTexts);
      const held = versionToHold(state.doc, d, state);
      if (held !== null) {
        state.heldRound = held;
        return read();
      }
      state.latestRound = Math.max(state.latestRound, d.round || 1);
      // GET …/decks/{d} does not carry `seen_at`: the visit of this opening gives it.
      state.doc = onScreen(state.seenAt ? { ...d, seen_at: state.seenAt } : d, asked);
      state.blocks = shownBlocks(withPanels((d.blocks || []).map(screenBlock)), d.version_view, state.selectedRound);
      // decided only at opening; what arrives afterwards does not change the view
      if (state.sinceFeedback === null) {
        state.sinceFeedback = !((d.round || 1) > 1) && accounts(fresh(), choice()).tout > 0;
        if (state.sinceFeedback) visitLine.hidden = true;
      }
      // the state in the human's list; an action done here after this read started wins.
      if (state.humanAt < gone && d.human_state) { state.human = listState({ human_state: d.human_state }); state.humanAt = 0; }
      setNames();
      signalDoc();
      updateHelp();
      lineState.hidden = true;
      setBanner();
      drawRoundTabs();
      drawActions();
      drawAnswer();
    } catch (e) {
      if (state.unmounted) return false;
      if (!state.doc) { clear(lineState).appendChild(errorBox(/** @type {Failure} */ (e))); lineState.hidden = false; }
      return false;
    }
    try {
      state.remarks = await readRemarks();
      state.remarksError = null;
    } catch (e) {
      if (state.unmounted) return false;
      state.remarksError = e;
    }
    draw();
    const round = state.doc?.round || 1;
    if (state.selectedRound === null && round > state.visitedRound) {
      state.visitedRound = round;
      await announceVisit();
    }
    return true;
  }

  return read;
}

/**
 * The banners at the top of the document.
 * @param {ReadContext} ctx
 */
function createBanners({ state, docBanner, local, reopenThread, archiveAction, listAction, detachAction }) {
  function threadBanner() {
    const tb = threadBannerState(local.threadState ? { state: local.threadState } : null);
    const banners = /** @type {HTMLElement[]} */ ([]);
    if (tb) {
      const reopenBtn = tb.canReopen
        ? h('button', { class: 'btn small primary trv-reopen-btn', type: 'button', text: tb.reopenLabel })
        : null;
      if (reopenBtn) reopenBtn.addEventListener('click', () => reopenThread(/** @type {HTMLButtonElement} */ (reopenBtn)));
      banners.push(h('div', { class: `doc-archive doc-thread-ro doc-thread-${tb.state}`, role: 'status' },
        h('span', { text: tb.text }),
        reopenBtn ? h('span', { class: 'doc-archive-sep', 'aria-hidden': 'true', text: '—' }) : null,
        reopenBtn));
    }
    return banners;
  }

  function filedBanner(/** @type {DeckDoc | null} */ d) {
    const filed = state.human && state.human.state === 'filed';
    const banners = /** @type {HTMLElement[]} */ ([]);
    if (d && (d.archived_at || filed)) {
      const b = d.archived_at ? h('button', { class: 'btn small', type: 'button', text: tp('de.restore') })
        : h('button', { class: 'btn small', type: 'button', text: tp('dt.put_back'),
          title: tp('te.put_back_tip') });
      b.addEventListener('click', () => (d.archived_at ? archiveAction('restore') : listAction('unfile')));
      banners.push(h('div', { class: `doc-archive${d.archived_at ? '' : ' doc-filed'}`, role: 'status' },
        h('span', { text: d.archived_at ? archiveBannerLabel(d.archived_by, when(d.archived_at))
          : filedBannerLabel(state.human, state.human && state.human.filed_at ? when(state.human.filed_at) : '') }),
        h('span', { class: 'doc-archive-sep', 'aria-hidden': 'true', text: '—' }),
        b));
    }
    return banners;
  }

  /** The thread the document comes from, or those it is shared in. */
  function threadsBanner(/** @type {DeckDoc | null} */ d) {
    const banners = /** @type {HTMLElement[]} */ ([]);
    const origin = originThreadInfo(d);
    if (origin) {
      const originLink = h('a', { href: origin.href, text: origin.label });
      const detachBtn = h('button', { class: 'btn small', type: 'button', text: tp('docs.detach_btn'), title: tp('docs.detach_tip') });
      detachBtn.addEventListener('click', () => detachAction(null));
      banners.push(h('div', { class: 'doc-archive doc-origin-bar', role: 'status' },
        originLink,
        origin.readonly ? h('span', { class: 'doc-sign ro', text: tp('docs.attached_readonly') }) : null,
        h('span', { class: 'doc-archive-sep', 'aria-hidden': 'true', text: '—' }),
        detachBtn));
    } else if (d) {
      const shared = state.mode === 'mobile' ? [] : attachedThreadsList(d);
      if (shared.length) {
        const items = /** @type {HTMLElement[]} */ ([]);
        for (const link of shared) {
          const subj = link.thread_subject ? ` ${link.thread_subject}` : '';
          const ro = link.access_mode === 'read' ? ` (${tp('docs.attached_readonly')})` : '';
          const revokeBtn = h('button', {
            class: 'btn small',
            type: 'button',
            text: tp('docs.detach_btn'),
            title: tp('docs.detach_target_tip', { id: link.thread_id }),
          });
          revokeBtn.addEventListener('click', () => detachAction(Number(link.thread_id)));
          items.push(h('span', { class: 'doc-shared-item' },
            h('a', { href: `/threads/${link.thread_id}`, text: `#${link.thread_id}${subj}${ro}` }),
            ' ',
            revokeBtn));
        }
        banners.push(h('div', { class: 'doc-archive doc-shared-bar', role: 'status' },
          h('span', { text: tp('docs.shared_in_label') }),
          ' ',
          ...items));
      }
    }
    return banners;
  }

  /**
   * The top banner: closed/archived parent thread (with 1-click reopen when closed),
   * archived document ("Restore"), or filed on the human's side ("Put back in my list").
   */
  function setBanner() {
    clear(docBanner);
    const d = state.doc;
    const banners = [...threadBanner(), ...filedBanner(d), ...threadsBanner(d)];
    docBanner.hidden = !banners.length;
    if (banners.length) docBanner.append(...banners);
  }

  return setBanner;
}

/**
 * the document of the deck screen as it is read: what is visible, the blocks and panels, the reading mode, the names, the help line, and the read of the document from the server with its banners.
 * @param {ReadContext} ctx
 */
export function createDeckRead({
  state, backLine, draw, right, sheet, mSom, help, SHORTCUTS, tid, docId, onDocument, visitLine, hostName,
  lineState, drawRoundTabs, drawActions, drawAnswer, readOnlyReasonFor, docBanner, local, reopenThread,
  archiveAction, listAction, detachAction, announceVisit,
}) {
  const ctx = {
    state, backLine, draw, right, sheet, mSom, help, SHORTCUTS, tid, docId, onDocument, visitLine, hostName,
    lineState, drawRoundTabs, drawActions, drawAnswer, readOnlyReasonFor, docBanner, local, reopenThread,
    archiveAction, listAction, detachAction, announceVisit,
  };
  const names = createNames(ctx);
  const { choice } = names;
  const { visible, ids, aShow, fresh, drawBack } = createView(ctx, choice);
  /** The breadcrumb follows the document and its state in the list. */
  function signalDoc() {
    if (onDocument && state.doc) onDocument({ ...state.doc, human_state: state.human });
  }
  const setBanner = createBanners(ctx);
  const read = createReader(ctx, { ...names, fresh, signalDoc, setBanner });

  function readingNote(/** @type {ScreenBlock | null} */ b = null) {
    return readOnlyReasonFor(b);
  }

  const { block, panelOf, isNatureReading, modeDoc, laidOut, boardCols, words, updateHelp, setCurrent } = names;
  return { visible, ids, aShow, drawBack, block, panelOf, isNatureReading, modeDoc, laidOut, boardCols, words, choice, updateHelp, setCurrent, signalDoc, read, readingNote, setBanner };
}
