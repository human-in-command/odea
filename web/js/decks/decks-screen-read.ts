
import { api, clear, errorBox, h, when } from '../core/core.ts';
import { rememberRefs } from '../messages/messages.ts';
import { originThreadInfo, attachedThreadsList, lineState as listState, archiveBannerLabel, filedBannerLabel, wordsOf } from '../documents/documents-pure.ts';
import { remarkListPath, documentChoices, blockChoices, accounts, isContent, withPanels, remarkList, onlyNew, filteredView, phoneView } from './decks-pure.ts';
import { adoptReadReader, answeredAt } from './decks-answer-pure.ts';
import { onScreen, shownBlocks, versionAsked, versionToHold } from './decks-version-pure.ts';
import { tn, tp } from '../i18n/i18n-pure.ts';
import { isReadOnlyKind, threadBannerState } from './decks-pure.ts';
import { choiceHolder, screenBlock } from './decks-screen-work.ts';

export type DeckState = import('./decks-screen-work.ts').DeckState;
export type ScreenBlock = import('./decks-screen-work.ts').ScreenBlock;
export type DeckLocal = import('./decks-screen-work.ts').DeckLocal;
export type DeckDoc = import('./decks-screen-work.ts').DeckDoc;
export type Failure = import('./decks-screen-work.ts').Failure;
export type RemarkPage = import('../../../tests/front/types/api.generated.js').ContentDeckRemarkListResponse;
export type DeckDetail = import('../../../tests/front/types/api.generated.js').Apiv3UIDeckDetailResponse;
export type DeckRemark = import('./decks-remarks-pure.ts').DeckRemark;
export type DeckChoice = import('./decks-choices-pure.ts').DeckChoice;

export type ReadContext = {
   state: DeckState, backLine: HTMLElement, draw: (force?: boolean) => void, right: HTMLElement,
   sheet: HTMLElement, mSom: HTMLElement, help: HTMLElement,
   SHORTCUTS: Record<'trancher' | 'lire', (choices: DeckChoice[]) => string[][]>,
   tid: number, docId: number, onDocument: ((doc: object) => void) | null, visitLine: HTMLElement,
   hostName: HTMLElement, lineState: HTMLElement, drawRoundTabs: () => void,
   drawActions: () => void, drawAnswer: () => void,
   readOnlyReasonFor: (block?: ScreenBlock | null) => string, docBanner: HTMLElement,
   local: DeckLocal, reopenThread: (button: HTMLButtonElement) => void,
   archiveAction: (action: 'restore') => void, listAction: (action: 'unfile') => void,
   detachAction: (targetThread: number | null) => void,
   announceVisit: () => Promise<void>,
 };

function createView({ state, backLine, draw }: ReadContext, choice: () => DeckChoice[]) {
  const visible = () => {
    const v = filteredView(aShow(), state.filter, choice());
    return state.mode === 'mobile' || state.oneAtATime ? phoneView(v) : v;
  };
  const ids = () => visible().cards.map((b) => b.id);
  const fresh = () => {
    const r = state.doc && state.doc.feedback;
    return r && r.new && r.new.length ? onlyNew(state.blocks, r.new) : [];
  };
  const aShow = () => (state.sinceFeedback && accounts(fresh(), choice()).tout ? fresh() : state.blocks);
  const feedbackAt = () => (state.doc?.feedback?.at as string);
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
  function showSinceBack(yes: boolean) {
    state.sinceFeedback = yes;
    state.filter = 'tout';
    state.atEnd = false;
    state.sig = '';
  }

  return { visible, ids, aShow, fresh, drawBack };
}

function createNames({ state, right, sheet, mSom, help, SHORTCUTS }: ReadContext) {
  const block = (id: number | null) => state.blocks.find((b) => b.id === id) || null;
  const panelOf = (id: number) => { const b = block(id); return b && isContent(b) ? (b.panel as number) : id; };
  const isNatureReading = () => isReadOnlyKind(state.doc);
  const modeDoc = () => 'planche';
  const laidOut = () => !!(state.doc && state.doc.laid_out);
  const boardCols = () => laidOut() ? 1 : (state.imgSize === 's' ? 3 : state.imgSize === 'l' ? 1 : 2);
  const words = () => wordsOf(state.doc);

  function setNames() {
    const m = words();
    right.setAttribute('aria-label', tp('te.disc_of', { du: m.du }));
    sheet.setAttribute('aria-label', tp('te.disc_of', { du: m.du }));
    mSom.setAttribute('aria-label', tp('te.in_ce', { ce: m.ce }));
  }
  const choice = () => documentChoices(state.doc);
  let modeHelp = '';
  function updateHelp() {
    const b = block(state.current);
    const ch = b ? blockChoices(choiceHolder(b)) : choice();
    const mode = !ch.length ? 'lire' : 'trancher';
    const sig = `${mode}|${ch.map((c) => c.key).join(',')}`;
    if (sig === modeHelp) return;
    modeHelp = sig;
    clear(help).append(...SHORTCUTS[mode](ch).map(([k, t]: string[]) => h('span', { class: k === tp('te.key_space') ? 'tard' : null },
      ...k.split(' ').map((x) => h('kbd', { text: x })), t)));
  }
  const setCurrent = (id: number) => { state.current = id; state.lastChosen = id; state.sectionHeader = null; };

  return { block, panelOf, isNatureReading, modeDoc, laidOut, boardCols, words, setNames, choice, updateHelp, setCurrent };
}

function createReader({ state, tid, docId, visitLine, lineState, drawRoundTabs, drawActions, drawAnswer, draw, announceVisit }: ReadContext, { fresh, choice, setNames, updateHelp, signalDoc, setBanner }: { fresh: () => ScreenBlock[], choice: () => DeckChoice[], setNames: () => void, updateHelp: () => void, signalDoc: () => void, setBanner: () => void }) {
  async function readRemarks() {
    const items = ([] as DeckRemark[]);
    let after = (null as string | null);
    for (let i = 0; i < 20; i++) {
      const q = new URLSearchParams({ limit: '200' });
      if (after) q.set('after', after);
      const page: RemarkPage = await api('GET', `${remarkListPath(tid, docId)}?${q}`);
      if (page) rememberRefs(page.refs, (page.items || []).map((r) => r && r.body).filter(Boolean));
      for (const r of (page && page.items) || []) {
        const v = remarkList(r);
        if (v) items.push(((v as unknown) as DeckRemark));
      }
      if (!page || !page.has_more || !page.next_cursor) break;
      after = page.next_cursor;
    }
    return items;
  }



  async function read() {
    const gone = Date.now();
    const mark = state.gestureMark;
    try {
      const qs = new URLSearchParams();
      if (state.archives) qs.set('archived', 'true');
      const asked = versionAsked(state);
      if (asked !== null) qs.set('round', String(asked));
      const qStr = qs.toString();
      const d: DeckDetail = await api('GET', `/api/v3/ui/threads/${tid}/decks/${docId}${qStr ? `?${qStr}` : ''}`);
      if (state.unmounted) return false;
      const deckTexts = ([] as string[]);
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
      adoptReadReader(state, mark, d.reader);
      state.latestRound = Math.max(state.latestRound, d.round || 1);
      // Preserve seenAt locally since GET deck detail omits seen_at.
      state.doc = onScreen(state.seenAt ? { ...d, seen_at: state.seenAt } : d, asked);
      state.blocks = shownBlocks(withPanels((d.blocks || []).map(screenBlock)), d.version_view, state.selectedRound);
      // Lock sinceFeedback once on first open so poll updates do not switch views.
      if (state.sinceFeedback === null) {
        state.sinceFeedback = !((d.round || 1) > 1) && accounts(fresh(), choice()).tout > 0;
        if (state.sinceFeedback) visitLine.hidden = true;
      }
      // Ignore stale server human_state if a local list action started after this read.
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
      if (!state.doc) { clear(lineState).appendChild(errorBox((e as Failure))); lineState.hidden = false; }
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

function createBanners({ state, docBanner, local, reopenThread, archiveAction, listAction, detachAction }: ReadContext) {
  function threadBanner() {
    const tb = threadBannerState(local.threadState ? { state: local.threadState } : null);
    const banners = ([] as HTMLElement[]);
    if (tb) {
      const reopenBtn = tb.canReopen
        ? h('button', { class: 'btn small primary trv-reopen-btn', type: 'button', text: tb.reopenLabel })
        : null;
      if (reopenBtn) reopenBtn.addEventListener('click', () => reopenThread((reopenBtn as HTMLButtonElement)));
      banners.push(h('div', { class: `doc-archive doc-thread-ro doc-thread-${tb.state}`, role: 'status' },
        h('span', { text: tb.text }),
        reopenBtn ? h('span', { class: 'doc-archive-sep', 'aria-hidden': 'true', text: '—' }) : null,
        reopenBtn));
    }
    return banners;
  }

  function filedBanner(d: DeckDoc | null) {
    const filed = state.human && state.human.state === 'filed';
    const banners = ([] as HTMLElement[]);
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
    } else if (d && state.reader?.state === 'answered' && state.selectedRound === null) {
      const at = answeredAt(d);
      banners.push(h('div', { class: 'doc-archive doc-filed', role: 'status' },
        h('span', { text: at ? tp('te.banner_answered_on', { when: when(at) }) : tp('te.banner_answered') })));
    }
    return banners;
  }

  function threadsBanner(d: DeckDoc | null) {
    const banners = ([] as HTMLElement[]);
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
        const items = ([] as HTMLElement[]);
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

  function setBanner() {
    clear(docBanner);
    const d = state.doc;
    const banners = [...threadBanner(), ...filedBanner(d), ...threadsBanner(d)];
    docBanner.hidden = !banners.length;
    if (banners.length) docBanner.append(...banners);
  }

  return setBanner;
}

export function createDeckRead({
  state, backLine, draw, right, sheet, mSom, help, SHORTCUTS, tid, docId, onDocument, visitLine, hostName,
  lineState, drawRoundTabs, drawActions, drawAnswer, readOnlyReasonFor, docBanner, local, reopenThread,
  archiveAction, listAction, detachAction, announceVisit,
}: ReadContext) {
  const ctx = {
    state, backLine, draw, right, sheet, mSom, help, SHORTCUTS, tid, docId, onDocument, visitLine, hostName,
    lineState, drawRoundTabs, drawActions, drawAnswer, readOnlyReasonFor, docBanner, local, reopenThread,
    archiveAction, listAction, detachAction, announceVisit,
  };
  const names = createNames(ctx);
  const { choice } = names;
  const { visible, ids, aShow, fresh, drawBack } = createView(ctx, choice);
  function signalDoc() {
    if (onDocument && state.doc) onDocument({ ...state.doc, human_state: state.human });
  }
  const setBanner = createBanners(ctx);
  const read = createReader(ctx, { ...names, fresh, signalDoc, setBanner });

  function readingNote(b: ScreenBlock | null = null) {
    return readOnlyReasonFor(b);
  }

  const { block, panelOf, isNatureReading, modeDoc, laidOut, boardCols, words, updateHelp, setCurrent } = names;
  return { visible, ids, aShow, drawBack, block, panelOf, isNatureReading, modeDoc, laidOut, boardCols, words, choice, updateHelp, setCurrent, signalDoc, read, readingNote, setBanner };
}
