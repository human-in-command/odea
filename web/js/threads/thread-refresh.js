/*
 * Odea v2 — thread-refresh.js:
 * The refresh of an open thread sheet from a new read: each part is rewritten or replaced
 * only when its fingerprint changed, so what the user is doing survives the heartbeat.
 *
 * Native ES module, no build tool; imported by thread-live.js.
 */

import { $, ifText } from '../core/core.js';
import { goalCardSig } from './goal-pure.js';
import { tp } from '../i18n/i18n-pure.js';
import { msgsById } from '../messages/messages.js';
import { whoLabel } from './one-to-one-thread-pure.js';
import { peopleCard, updateGuestsOfThread, updateMarksListening } from '../participants/participants.js';
import { busy } from '../shell/state.js';
import { wakeupsSig } from '../wakeups/wakeups-pure.js';
import { iTakePart, threadEssence, threadWithoutAgent } from './thread-prefs.js';
import { decisionsBlock, goalCard, guestsBadge, threadFacts, updateWakeups,
  wakeupBannerOf, wakeupPillOf } from './thread-rail.js';
import { codesSessions, decisionsSig, factsSig, threadParticipantsSig, threadStruct } from './thread-sheet-pure.js';

/** @typedef {import('./thread-prefs.js').ThreadDetail} ThreadDetail */
/** @typedef {import('./thread-prefs.js').TrackedThread} TrackedThread */
/**
 * @typedef {object} RefreshScreen
 * @property {(id: number, keep?: boolean) => unknown} loadThread
 * @property {() => void} syncOpenThreadTags
 * @property {(parts: readonly string[]|null|undefined) => void} syncUnread
 */

/**
 * A field of a closed header panel that the user did not edit follows the server.
 * @param {HTMLElement} col
 * @param {string} label the field's accessible name
 * @param {string} value
 */
function followField(col, label, value) {
  const field = /** @type {HTMLInputElement|null} */ ($(`.close-panel input[aria-label="${label}"]`, col));
  const panel = /** @type {HTMLElement|null} */ (field && field.closest('.close-panel'));
  if (field && panel && panel.hidden && field.value === field.defaultValue) {
    field.value = value;
    field.defaultValue = value;
  }
}

/**
 * The title, the header fields and the lines under the title.
 * @param {TrackedThread} f
 * @param {ThreadDetail} t
 * @param {RefreshScreen} screen
 */
function refreshHead(f, t, screen) {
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
}

/**
 * @param {TrackedThread} f
 * @param {ThreadDetail} t
 */
function refreshGoal(f, t) {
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

/**
 * The wake-ups card, banner and header pill.
 * @param {TrackedThread} f
 * @param {ThreadDetail} t
 */
function refreshWakeups(f, t) {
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

/**
 * The participants card, its guests and the composer's targets.
 * @param {TrackedThread} f
 * @param {ThreadDetail} t
 * @param {boolean} afterOneAction
 */
function refreshPeople(f, t, afterOneAction) {
  const codes = codesSessions(msgsById.values());
  const whoSig = threadParticipantsSig(t, codes);
  const cardOld = $('.thread-people', f.rail);
  if (cardOld && cardOld.dataset.sig !== whoSig && (afterOneAction || !busy(cardOld))) {
    const neu = peopleCard(t, codes);
    neu.dataset.sig = whoSig;
    cardOld.replaceWith(neu);
    updateMarksListening();
  }
  const whoCard = $('.thread-people', f.rail);
  if (whoCard) {
    updateGuestsOfThread(whoCard, t);
    if (whoCard.updateLaunch) whoCard.updateLaunch();
  }
  const composerEl = /** @type {import('./thread-composer.js').ComposerZone|null} */ ($('.composer', f.col));
  if (composerEl && composerEl.__updateParticipants) composerEl.__updateParticipants(t.participants);
}

/**
 * The details and life log, and the decisions block.
 * @param {TrackedThread} f
 * @param {ThreadDetail} t
 */
function refreshRecords(f, t) {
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

/**
 * Brings the open sheet up to date with `t`; a structural change reloads it.
 * @param {TrackedThread} f
 * @param {ThreadDetail} t
 * @param {boolean} afterOneAction
 * @param {RefreshScreen} screen
 */
export function refreshThread(f, t, afterOneAction, screen) {
  refreshHead(f, t, screen);
  refreshGoal(f, t);
  refreshWakeups(f, t);
  refreshPeople(f, t, afterOneAction);
  refreshRecords(f, t);
  // The live refresh keeps the unread line of the full load up to date.
  screen.syncUnread(t.unread);
  if (f.struct !== threadStruct(t, iTakePart(t))) {
    if (!afterOneAction && busy($('#view-threads'))) return;
    screen.loadThread(f.id, true);
  }
}
