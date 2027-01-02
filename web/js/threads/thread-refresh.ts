
import { $, doSessionName, ifText } from '../core/core.ts';
import { goalCardSig } from './goal-pure.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { msgsById } from '../messages/messages.ts';
import { holdSigns, repaintMessageSigns, structureChip } from '../structures/structure-sign.ts';
import { whoLabel } from './one-to-one-thread-pure.ts';
import { peopleCard, updateGuestsOfThread, updateMarksListening, updateParticipantGauge } from '../participants/participants.ts';
import { busy } from '../shell/state.ts';
import { wakeupsSig } from '../wakeups/wakeups-pure.ts';
import { iTakePart, threadEssence, threadWithoutAgent } from './thread-prefs.ts';
import { updateThreadSteps, type ThreadStepsZone } from './thread-steps.ts';
import { decisionsBlock, goalCard, guestsBadge, threadFacts, updateWakeups,
  wakeupBannerOf, wakeupPillOf } from './thread-rail.ts';
import { codesSessions, decisionsSig, factsSig, threadParticipantsLayoutSig,
  threadParticipantsSig, threadStruct } from './thread-sheet-pure.ts';

export type ThreadDetail = import('./thread-prefs.ts').ThreadDetail;
export type TrackedThread = import('./thread-prefs.ts').TrackedThread;
export type RefreshScreen = {
  loadThread: (id: number, keep?: boolean) => unknown;
  syncOpenThreadTags: () => void;
  syncUnread: (parts: readonly string[]|null|undefined) => void;
};

function followField(col: HTMLElement, label: string, value: string) {
  const field = ($(`.close-panel input[aria-label="${label}"]`, col) as HTMLInputElement|null);
  const panel = (field && field.closest('.close-panel') as HTMLElement|null);
  if (field && panel && panel.hidden && field.value === field.defaultValue) {
    field.value = value;
    field.defaultValue = value;
  }
}

function refreshHead(f: TrackedThread, t: ThreadDetail, screen: RefreshScreen) {
  ifText($('.thread-title', f.col), t.subject);
  ifText($('.rail-ident-title', f.rail), t.subject);
  ifText($(`.thread-item[data-id="${f.id}"] .tsubj`), t.subject);
  followField(f.col, tp('fil.new_title_aria'), t.subject);
  followField(f.col, tp('fil.new_goal_aria'), t.goal || '');
  f.thread = t;
  if (f.access) f.access.update(t);
  screen.syncOpenThreadTags();
  ifText($('.thread-essence', f.col), threadEssence(t));
  ifText($('.rail-ident-act', f.rail), threadEssence(t));
  const who = f.rail.__jumpWho;
  if (who) ifText($('.th-qui-n', who), whoLabel((t.participants || []).length));
  const beforeInv = $('.th-guests', f.col);
  const afterInv = guestsBadge(t, f.gateway);
  if (beforeInv && afterInv) beforeInv.replaceWith(afterInv);
  else if (beforeInv) beforeInv.remove();
  else if (afterInv && who && who.parentNode) who.after(afterInv);
  f.col.classList.toggle('without-agent', threadWithoutAgent(t));
  updateThreadSteps($('.th-steps', f.col) as ThreadStepsZone | null, t);
}

function refreshGoal(f: TrackedThread, t: ThreadDetail) {
  const sigBut = goalCardSig(t);
  const butOld = $('.thread-goal', f.rail);
  if (butOld && butOld.dataset.sig !== sigBut) {
    const neuBut = goalCard(t, $('.chip.poser', butOld));
    if (neuBut) { neuBut.dataset.sig = sigBut; butOld.replaceWith(neuBut); }
    else butOld.remove();
  } else if (!butOld) {
    const neuBut = goalCard(t, null);
    if (neuBut) { neuBut.dataset.sig = sigBut; f.rail.insertBefore(neuBut, f.rail.firstChild); }
  }
}

function refreshWakeups(f: TrackedThread, t: ThreadDetail) {
  const wakeupsOld = $('.thread-wakeups', f.rail);
  if (wakeupsOld) updateWakeups(wakeupsOld, t);
  const bannerSig = wakeupsSig(t.wakeups);
  const oldBanner = $('.wakeup-banner', f.col);
  if (!oldBanner || oldBanner.dataset.sig !== bannerSig) {
    const neu = wakeupBannerOf(t, f.rail);
    if (neu) {
      neu.dataset.sig = bannerSig;
      if (oldBanner) oldBanner.replaceWith(neu);
      else $('.thread-head', f.col).after(neu);
    } else if (oldBanner) oldBanner.remove();
  }
  const pillOld = $('.th-wakeup', f.col);
  if (!pillOld || pillOld.dataset.sig !== bannerSig) {
    const neu = wakeupPillOf(t, f.rail);
    if (neu) {
      neu.dataset.sig = bannerSig;
      if (pillOld) pillOld.replaceWith(neu);
      else $('.th-line .thread-title', f.col).after(neu);
    } else if (pillOld) pillOld.remove();
  }
}

function refreshPeople(f: TrackedThread, t: ThreadDetail, afterOneAction: boolean) {
  const codes = codesSessions(msgsById.values());
  const whoSig = threadParticipantsSig(t, codes);
  const layoutSig = threadParticipantsLayoutSig(t, codes);
  const cardOld = $('.thread-people', f.rail);
  if (cardOld && cardOld.dataset.sig !== whoSig && (afterOneAction || !busy(cardOld))) {
    if (cardOld.dataset.layoutSig === layoutSig) {
      for (const p of t.participants || []) {
        if (p && p.session_id != null) updateParticipantGauge(cardOld, p);
      }
      cardOld.dataset.sig = whoSig;
    } else {
      const neu = peopleCard(t, codes);
      neu.dataset.sig = whoSig;
      neu.dataset.layoutSig = layoutSig;
      cardOld.replaceWith(neu);
      updateMarksListening();
    }
  }
  const whoCard = $('.thread-people', f.rail);
  if (whoCard) {
    updateGuestsOfThread(whoCard, t);
    if (whoCard.updateLaunch) whoCard.updateLaunch();
  }
  const composerEl = ($('.composer', f.col) as import('./thread-composer.ts').ComposerZone|null);
  if (composerEl && composerEl.__updateParticipants) composerEl.__updateParticipants(t.participants);
}

function refreshRecords(f: TrackedThread, t: ThreadDetail) {
  const sigDec = decisionsSig(t);
  const sig = factsSig(t, sigDec);
  const factsOld = $('.thread-facts', f.rail);
  if (factsOld && factsOld.dataset.sig !== sig) {
    const neu = threadFacts(t);
    neu.dataset.sig = sig;
    neu.open = factsOld.open;
    factsOld.replaceWith(neu);
  }
  const regOld = $('.thread-decisions', f.rail);
  if (regOld && regOld.dataset.sig !== sigDec) {
    const neu = decisionsBlock(t);
    if (neu) {
      neu.dataset.sig = sigDec;
      neu.open = regOld.open;
      regOld.replaceWith(neu);
    } else regOld.remove();
  } else if (!regOld) {
    const neu = decisionsBlock(t);
    if (neu) {
      neu.dataset.sig = sigDec;
      const factsEl = $('.thread-facts', f.rail);
      if (factsEl) factsEl.before(neu);
    }
  }
}

function refreshSigns(f: TrackedThread, t: ThreadDetail) {
  if (!holdSigns(t)) return;
  const old = $('.th-structure', f.col);
  const neu = structureChip(t);
  if (old && neu) old.replaceWith(neu);
  else if (old) old.remove();
  else if (neu) $('.thread-head .th-under', f.col).after(neu);
  repaintMessageSigns(f.box, (id) => msgsById.get(id)?.author,
    (author) => doSessionName(author as Parameters<typeof doSessionName>[0]));
}

export function refreshThread(f: TrackedThread, t: ThreadDetail, afterOneAction: boolean, screen: RefreshScreen) {
  refreshSigns(f, t);
  refreshHead(f, t, screen);
  refreshGoal(f, t);
  refreshWakeups(f, t);
  refreshPeople(f, t, afterOneAction);
  refreshRecords(f, t);
  screen.syncUnread(t.unread);
  if (f.struct !== threadStruct(t, iTakePart(t))) {
    if (!afterOneAction && busy($('#view-threads'))) return;
    screen.loadThread(f.id, true);
  }
}
