// @ts-check
/*
 * Odea v2 — the user's interface, events-pure.js: what the event lines of a thread say.
 * Each event carries its data (`event`, `event_data`): the readable sentence is built here,
 * on the interface side, from each one's display name, never again from the technical
 * address or the action number, which remain in the server's text (the unfoldable "detail").
 *
 * - `readableName`: an address ("ops-control-claude@workstation « Expert UX »", "…#Parti
 *   socialiste", "emma@odea") becomes a display name: the session's role, else the code
 *   after #, else the local part of the handle; a handle without a hyphen is a human's
 *   ("emma" -> "Emma"), agents always carry repository-tool (with hyphens).
 * - `eventRendering`: the line of a kind (`{famille, ton, texte, qui}`), the 22 kinds of the
 *   database, an unknown kind or an older line (without `event`) keeping the server's text
 *   (family `neutre`). `qui` is the name that opens the sentence (the pill puts it in bold);
 *   null when the sentence opens with none ("Une session a été lancée").
 * - `renduBloc` and the kinds `bloc_statut` / `bloc_remarque`: the discreet line of the
 *   human's feedback on a block of a review deck: who, which block (its excerpt), which
 *   decision (the label of the choice, as a tag) or "remarque"; `isBlockLine` recognizes
 *   the line, which the "voir" link opens at the deck. The kind `document_remarque` tells
 *   its remark on a whole document; `isDocumentRemarkLine` recognizes it, "voir" opens
 *   the document.
 * - `mergeEvents`: sequences that make a single thing make a single pill: the
 *   arrival of a spawned session (`lancement` + `lancement_fait` + `invitation`), the end of
 *   a session (`fin_demandee` + `fin_faite` + `retrait` by the system), the opening of the
 *   thread with its goal, the withdrawn question (the card of the request keeps its place,
 *   reduced; the group card + its `request_withdrawn` line carries the card in `demande`, the
 *   values of the withdrawal in `qui` and `raison`; the separate pill no longer exists when
 *   the card is there). A failure (`lancement_echec`, `fin_echec`) stays a line of its own.
 *
 * Pure logic (neither DOM nor network; imports only `*-pure.js` modules: the translation, the
 * spawn-refusal and handoff helpers, and the four events-*-pure.js below). The renderer of each kind lives with its family: events-lifecycle-pure.js,
 * events-documents-pure.js, events-notices-pure.js; the shared helpers in events-shared-pure.js.
 * unit tests in tests/front/evenements-645.test.mjs.
 */

import { DOCUMENT_RENDERERS, documentText } from './events-documents-pure.js';
import { LIFECYCLE_RENDERERS, closedColdDays, gatewayRendering, removedBySystem } from './events-lifecycle-pure.js';
import { NOTICE_RENDERERS, scheduledWakeupRendering } from './events-notices-pure.js';
import {
  actorName, awaitingDelivery, becauseNote, chainNote, creditProvider, creditResumption, creditWait,
  creditWindow, payload, readableName, sessionName, zdrSessions, zdrSubscription,
  detail,
} from './events-shared-pure.js';
import { tn, tp } from '../i18n/i18n-pure.js';
import { failureReason, formatSpawnRefusalHeadline, isStructuredSpawnRefusal } from '../participants/spawn-refusal-pure.js';

export { awaitingDelivery, readableName };

/** @typedef {import('./events-shared-pure.js').ThreadLine} ThreadLine */
/** @typedef {import('./events-shared-pure.js').EventRendering} EventRendering */
/** @typedef {import('./events-shared-pure.js').EventPayload} EventPayload */

/**
 * A group of consecutive lines: `m` the representative (the anchor, the time), `members` the
 * whole sequence, `rendering` its rendering (null: the normal message rendering).
 * @typedef {{m: ThreadLine, members: ThreadLine[], rendering: EventRendering | null}} ThreadGroup
 */

/**
 * The document state a document line is read against, as documents-pure.js and messages-events.js
 * build it: `regle` (a rule already decided it), `suiviFichiers` (its files are followed), and the
 * state of the document.
 * @typedef {{state?: string | null, regle?: boolean | null, suiviFichiers?: boolean | null,
 *   libelle?: string | null, nature?: string | null, classe?: string | null, question?: string | null}} DocState
 */

/** The renderer of each kind of event alone, by family of events. */
/**
 * @typedef {(d: EventPayload, first: ThreadLine) => EventRendering | null} KindRenderer
 */
/**
 * Each renderer reads the data its own kind carries (EventDataByName). The table is looked up by
 * kind name only, so a renderer is called with the line's payload, which the server sends as the
 * union of the kinds' shapes: the cast only states that union, and each renderer reads its own fields.
 * @type {Record<string, KindRenderer>}
 */
// The three maps share the renderer shape; the spread gives one record keyed by event kind.
const KIND_RENDERERS = /** @type {Record<string, KindRenderer>} */ ({ ...LIFECYCLE_RENDERERS, ...DOCUMENT_RENDERERS, ...NOTICE_RENDERERS });

/** @param {ThreadLine | null | undefined} m @returns {boolean} */
const invitationByLaunch = (m) =>
  !!m && m.event === 'invited' && payload(m).cause === 'launch';
/** @param {ThreadLine | null | undefined} m @returns {boolean} */
const withdrawalBySystem = (m) =>
  !!m && m.event === 'removed' && removedBySystem(payload(m));
/** @param {ThreadLine | null | undefined} m @returns {boolean} */
const isDeckFileAddition = (m) => {
  if (!m || m.kind !== 'system' || m.event !== 'document') return false;
  const d = payload(m);
  return Number(d.files) > 0 && d.document_id != null;
};

/**
 * The withdrawal line of a question, WITHOUT its card (the card is outside the pages read):
 * the pill "Question retirée par X — raison" stays. Without the title: it lives on the card,
 * absent from the pages read. `retiree` is the line.
 */
/** @param {ThreadLine} withdrawn @returns {EventRendering} */
function loneWithdrawnQuestionRendering(withdrawn) {
  const d = payload(withdrawn);
  const who = readableName(actorName(d));
  return {
    famille: 'question', ton: null, qui: null,
    texte: tp('ev.question_withdrawn_by', { qui: who }) + (d.reason ? ` — ${d.reason}` : ''),
    demande: null, titre: null,
  };
}


/**
 * The line of an event (or of an already merged group). Returns `{famille, ton, texte, qui,
 * ...}`: `qui` the bold name of the pill; `demande` the card of a withdrawn question of the
 * group; block actions carry `libelle` (the label of the decision), `document` and `bloc`.
 * null if `m` is not an event line (normal rendering applies). An unknown kind keeps the
 * server's text (`neutre`).
 */
/** @param {ThreadLine | null | undefined} m @returns {EventRendering | null} */
export function eventRendering(m) {
  if (!m || m.kind !== 'system') return null;
  return groupRendering([m]);
}


/**
 * The line of an event group: the sentence of the sequence, or that of the kind alone. Pure.
 */
/** @param {ThreadLine[]} members @returns {EventRendering | null} */
function groupRendering(members) {
  const first = members[0];
  const d = payload(first);
  if (d.cause === 'gateway' && first.event && ['invited', 'joined', 'removed'].includes(first.event)) {
    const rendered = gatewayRendering(first.event, d);
    if (rendered) return rendered;
  }

  // -- merged sequences
  // -------------------------------------------------------------------------
  // The arrival of a spawned session: "X a rejoint le fil — lancée par Y".
  const invitationData = members.find(invitationByLaunch);
  if (invitationData) {
    const launch = members.find((m) => m.event === 'launch');
    const launchedBy = launch ? tp('ev.launched_by', { qui: readableName(actorName(payload(launch))) }) : '';
    const who = sessionName(payload(invitationData).invitee);
    return { famille: 'arrivee', ton: 'live', qui: who,
      texte: tp('ev.joined_thread', { qui: who }) + launchedBy + becauseNote(payload(invitationData)) + chainNote(payload(invitationData)) };
  }
  // The end of a session: "X terminée par Y et sortie du fil".
  const endDone = members.find((m) => m.event === 'end_done');
  const endRequested = members.find((m) => m.event === 'end_requested');
  const withdrawal = members.find(withdrawalBySystem);
  if (members.length > 1 && (endDone || endRequested || withdrawal)) {
    const session = sessionName((endDone && payload(endDone).session)
      || (endRequested && payload(endRequested).session) || payload(withdrawal).removed);
    const par = endRequested ? tp('ev.by', { qui: readableName(actorName(payload(endRequested))) }) : '';
    return { famille: 'sortie', ton: null, qui: session,
      texte: tp('ev.ended', { qui: session }) + par + (withdrawal ? tp('ev.and_left') : '') };
  }
  // The opening of the thread and its goal: "Emma a ouvert le fil — but : « … »".
  const goal = members.find((m) => m.event === 'goal');
  if (goal && first.event === 'opened') {
    const who = readableName(actorName(d));
    return { famille: 'fil', ton: null, qui: who,
      texte: tp('ev.opened_thread_goal', { qui: who, but: payload(goal).goal }) };
  }
  // The withdrawn question: its line alone (the card is elsewhere), or the group card +
  // line: the card keeps its place, reduced.
  if (first.event === 'request_withdrawn') return loneWithdrawnQuestionRendering(first);
  if (first.kind === 'request' && members.length > 1) {
    const withdrawn = members[1];
    const rd = payload(withdrawn);
    const announcement = first.request && first.request.announcement;
    const title = first.summary
      || String(first.content || '').split('\n')[0].trim();
    const whoWithdraws = readableName(actorName(rd));
    return {
      famille: 'question', ton: null, qui: null,
      texte: tp(announcement ? 'ev.announcement_withdrawn_by' : 'ev.question_withdrawn_by', { qui: whoWithdraws })
        + (rd.reason ? ` — ${rd.reason}` : ''),
      demande: first, annonce: !!announcement,
      quiRetire: whoWithdraws, raison: rd.reason || null, titre: title,
    };
  }

  // Consecutive file-addition pills for the same deck and author collapse into a single
  // grouped pill summing their file counts.
  if (members.length > 1 && isDeckFileAddition(first)) {
    const totalFiles = members.reduce((sum, x) => sum + (Number(payload(x).files) || 0), 0);
    const lastPayload = payload(members[members.length - 1]);
    const mergedData = { ...d, ...lastPayload, files: totalFiles };
    const who = readableName(actorName(mergedData));
    return { famille: 'document', ton: 'accent', qui: who, texte: documentText(mergedData), mergedData };
  }

  // The scheduling line of a wake-up carries no payload, and the API then leaves out its
  // `event` too: recognized by its server sentence.
  if (!first.event) {
    const scheduled = scheduledWakeupRendering(first);
    if (scheduled) return scheduled;
  }
  // -- kinds alone
  const renderer = first.event && Object.hasOwn(KIND_RENDERERS, first.event) ? KIND_RENDERERS[first.event] : null;
  const rendered = renderer ? renderer(d, first) : null;
  if (rendered) return rendered;
  // An unknown kind, or an older line without an event: the server's text, as is (neutral
  // rendering).
  return { famille: 'neutre', ton: null, qui: null,
    texte: (first && first.content) || '' };
}





/**
 * The line of a human action on a block of a review deck: `block_status` (the decision) or
 * `block_remark`. Pure.
 */
/** @param {ThreadLine | null | undefined} m @returns {boolean} */
export function isBlockLine(m) {
  return !!m && m.kind === 'system'
    && (m.event === 'block_status' || m.event === 'block_remark');
}

/**
 * The line of the human's remark on a whole document: `document_remark`. Pure.
 */
/** @param {ThreadLine | null | undefined} m @returns {boolean} */
export function isDocumentRemarkLine(m) {
  return !!m && m.kind === 'system' && m.event === 'document_remark';
}

/**
 * The messages of a page as groups to render: sequences that make a single thing together
 * (`rendering` non-null), the others as they are (`rendering` null: the normal message rendering).
 * Each group: `{m, members, rendering}`: `m` is the representative (the anchor, the time),
 * `members` the whole sequence. Pure, tested with real data from the database.
 */
/** @param {ThreadLine[] | null | undefined} items @returns {ThreadGroup[]} */
export function mergeEvents(items) {
  /** @type {ThreadGroup[]} */
  const out = [];
  for (const m of items || []) {
    const latest = out[out.length - 1];
    if (latest && groupAccepts(latest, m)) {
      latest.members.push(m);
      latest.rendering = groupRendering(latest.members);
      continue;
    }
    out.push({ m, members: [m], rendering: eventRendering(m) });
  }
  return out;
}

/**
 * The withdrawal of a question, read from a whole page: the card of a withdrawn request
 * takes the values of ITS `request_withdrawn` line (who (role) and reason) wherever it is in
 * the page (messages are often written between the question and its withdrawal), and the
 * line that has its card in the page is no longer rendered: the separate "Question retirée"
 * pill disappears. The line alone (card outside pages) stays a pill. Pure. Returns
 * `{valeurs: Map(idDemande -> {qui, raison}), absorbees: Set(line id)}`.
 */
/** @param {ThreadGroup[] | null | undefined} groups */
export function pageWithdrawals(groups) {
  const values = new Map();
  const lines = new Map(); // request id -> id of the line that carries the withdrawal
  for (const g of groups || []) {
    const m = g && g.m;
    if (m && m.event === 'request_withdrawn' && !(g.rendering && g.rendering.demande)) {
      const d = payload(m);
      values.set(Number(d.request_id), { qui: readableName(actorName(d)), raison: d.reason || null });
      lines.set(Number(d.request_id), m.id);
    }
  }
  const absorbed = new Set();
  for (const g of groups || []) {
    const m = g && g.m;
    if (m && m.kind === 'request' && m.removed_at && lines.has(m.id)
      && !(g.rendering && g.rendering.demande)) {
      absorbed.add(lines.get(m.id));
    }
  }
  return { valeurs: values, absorbees: absorbed };
}

/**
 * The question as the server would return it now that it is withdrawn. The open thread holds
 * its question in memory from before the withdrawal; without setting there the withdrawal of
 * ITS line (time and reason: what the server writes in the question at the time of the
 * action), the card rendered at the heartbeat stayed full, only reduced on reload. Pure,
 * does not touch the received question.
 */
/**
 * @template {object} T
 * @param {T} question
 * @param {ThreadLine} line
 * @returns {T & {removed_at: string, removal_reason: string | null}}
 */
export function withdrawnQuestion(question, line) {
  const d = payload(line);
  return Object.assign({}, question, { removed_at: line.created_at, removal_reason: d.reason || null });
}

/**
 * A human's answer arrives, and the question in memory dates from before it. Set its answer
 * on it (as `withdrawnQuestion` sets the withdrawal): the card loses its answer controls.
 * Pure, touches neither the question nor the answer received.
 */
/**
 * @template {object} T
 * @param {T} question
 * @param {ThreadLine} answer
 * @returns {T & {answered_at: string}}
 */
export function answeredQuestion(question, answer) {
  return Object.assign({}, question, { answered_at: answer.created_at });
}

/**
 * Does the current group accept `m` as a continuation? Pure. The group of a question
 * (rendering still null) only accepts its withdrawal line.
 */
/** @param {ThreadGroup} group @param {ThreadLine} m @returns {boolean} */
function groupAccepts(group, m) {
  const firstOnes = group.members;
  const first = firstOnes[0];
  const events = firstOnes.map((x) => x.event);
  if (!eventRendering(m)) return false; // a normal message closes any group
  if (!group.rendering) {
    return first.kind === 'request' && firstOnes.length === 1
      && m.event === 'request_withdrawn' && payload(m).request_id === first.id;
  }
  // Arrival: spawn, then spawn done, then entry.
  if (events.includes('launch')) {
    return (firstOnes.length === 1 && (m.event === 'launch_done' || invitationByLaunch(m)))
      || (firstOnes.length === 2 && events.includes('launch_done') && invitationByLaunch(m));
  }
  if (invitationByLaunch(first)) return false;
  // End: end requested, then end done, then removal by the system.
  if (events.includes('end_requested') || events.includes('end_done')) {
    if (events.includes('end_done')) return firstOnes.length === 2 && withdrawalBySystem(m);
    return m.event === 'end_done' || withdrawalBySystem(m);
  }
  if (withdrawalBySystem(first)) return false;
  // Opening followed by its goal.
  if (first.event === 'opened') return firstOnes.length === 1 && m.event === 'goal';
  // Withdrawn question: the card, then its line.
  if (first.kind === 'request') {
    return firstOnes.length === 1 && m.event === 'request_withdrawn'
      && payload(m).request_id === first.id;
  }
  // Consecutive file-addition pills for the same deck and author.
  if (isDeckFileAddition(first) && isDeckFileAddition(m)) {
    const d1 = payload(first);
    const d2 = payload(m);
    return Number(d1.document_id) === Number(d2.document_id)
      && readableName(actorName(d1)) === readableName(actorName(d2));
  }
  return false;
}

/**
 * Classifies a system line into 3 levels of attention (the proposal the user chose):
 *  - `action` (Level 1, double-decker cyan pill): new review deck to decide, files added to
 *    a deck to decide, new document or new version deposited for the human (never a
 *    `--note`, never one's own feedback/archives/deletions).
 *  - `alerte` (Level 2, double-decker amber pill): session blocked on exhausted credit,
 *    spawn/end failure, automatic closing when cold, expired invitation.
 *  - `null` (Level 3): stays a discreet 1-line pill (handoffs, human feedback,
 *    entries/exits, renames, efforts, ⏳…).
 *  Returns `{ niveau, qui, action, sousTitre }` or `null`. Pure.
 */
/**
 * The alert of a launch that failed: the breaker of automatic handoffs says its own sentence.
 * @param {EventPayload} d
 */
function launchFailedAlert(d) {
  if (!d.reason && (d.abandoned_auto ?? 0) > 0) {
    return { niveau: 'alerte', qui: null,
      action: tp('ev.auto_handoffs_suspended', { n: d.abandoned_auto }), sousTitre: null };
  }
  return { niveau: 'alerte', qui: null,
    action: tp('ev.action_launch_failed', { suite: d.machine ? tp('ev.on_machine', { machine: d.machine }) : '' }),
    sousTitre: d.reason || null };
}

/**
 * The alert of an end that failed: before any session was known, only the action is.
 * @param {EventPayload} d
 */
function endFailedAlert(d) {
  if (!d.session && Number(d.action) > 0) {
    return { niveau: 'alerte', qui: null, action: tp('ev.action_orphan_end_failed'), sousTitre: d.reason || null };
  }
  return { niveau: 'alerte', qui: null,
    action: tp('ev.action_end_failed', { session: sessionName(d.session) }),
    sousTitre: d.reason || null };
}

/**
 * Whether `m` is a file-addition pill for a document currently in `draft` state.
 * Draft file additions are hidden in the thread view; historical pills without a draft state stay visible.
 */
/**
 * @param {ThreadLine | null | undefined} m
 * @param {DocState | null} [docState]
 * @returns {boolean}
 */
export function isDraftFilePill(m, docState = null) {
  if (!m || m.kind !== 'system' || m.event !== 'document') return false;
  const d = payload(m);
  if (!(Number(d.files) > 0) || d.action === 'ready') return false;
  return d.state === 'draft' || !!(docState && docState.state === 'draft');
}

/**
 * The quiet line of a delivered deck: its question instead of "delivered «title»", when it
 * asks one. Any other line stays as rendered.
 * @template {{ qui?: string | null, texte: string }} R
 * @param {R} rendered
 * @param {ThreadLine | null | undefined} m
 * @param {DocState | null} [docState]
 * @returns {R}
 */
export function askedRendering(rendered, m, docState = null) {
  const question = docState && docState.question;
  if (!question || !m || m.event !== 'document' || payload(m).action !== 'ready') return rendered;
  return { ...rendered, texte: rendered.qui ? `${rendered.qui} · ${question}` : question };
}

/**
 * The line of an event: level, who, what, and for a document ready for review its nature, round
 * and attachments.
 * @typedef {object} EventLevel
 * @property {string} niveau
 * @property {string | null} qui
 * @property {string} action
 * @property {string | null} sousTitre a text, or null
 * @property {string} [nature]
 * @property {number | null} [round]
 * @property {number[]} [attachmentIds]
 */

/**
 * @param {ThreadLine | null | undefined} m
 * @param {DocState | null} [docState]
 * @returns {EventLevel | null}
 */
export function classifyEvent(m, docState = null) {
  if (!m || m.kind !== 'system' || !m.event) return null;
  const d = payload(m);
  if (m.event === 'document') {
    if (d.feedback || d.archive_action || d.pin_action || d.deleted || d.audience === 'note') return null;
    if (isDraftFilePill(m, docState)) return null;
    // A document or deck already decided / filed / archived / empty, or a deck opening
    // followed by files added to the same deck, goes back down to a discreet Level 3 pill.
    if (docState && docState.regle) return null;
    const who = readableName(actorName(d));
    const title = d.title || null;
    if (d.action === 'ready') {
      const round = Number(d.round) > 1 ? Number(d.round) : null;
      const nature = d.nature === 'decide' ? 'decide' : 'read';
      const attachmentIds = Array.isArray(d.attachment_ids)
        ? d.attachment_ids.filter((id) => Number.isInteger(Number(id)) && Number(id) > 0).map(Number)
        : (Array.isArray(d.attachments)
          ? d.attachments.filter((id) => Number.isInteger(Number(id)) && Number(id) > 0).map(Number)
          : []);
      // a deck that asks a question says it, instead of "delivered «title»"
      const question = (docState && docState.question) || null;
      return {
        niveau: 'action',
        qui: who,
        action: question || tp('ev.action_ready_doc'),
        sousTitre: question ? null : title,
        nature,
        round,
        attachmentIds,
      };
    }
    if (d.deck && !d.files && docState && docState.suiviFichiers) return null;
    if (d.files) {
      const n = d.files;
      return { niveau: 'action', qui: who,
        action: tp('ev.action_added_files', { fichiers: tn('ev.n_files', n) }), sousTitre: title };
    }
    if (d.version != null) {
      return { niveau: 'action', qui: who,
        action: tp('ev.action_updated', { version: d.version }), sousTitre: title };
    }
    if (d.deck) {
      return { niveau: 'action', qui: who,
        action: tp('ev.action_opened_assembly'), sousTitre: title };
    }
    return { niveau: 'action', qui: who,
      action: tp('ev.action_added_doc'), sousTitre: title };
  }
  if (m.event === 'invited' && d.cause === 'credit_exhausted') {
    const c = detail(d.credit);
    const who = sessionName(c.session);
    if (c.suspended) {
      return { niveau: 'alerte', qui: who,
        action: tp('ev.action_waits_suspended', { fournisseur: creditProvider(c) }),
        sousTitre: tp('ev.suspended_resume_hint') };
    }
    const u = Math.round(Number(c.utilization) || 100);
    const resumption = creditResumption(c);
    const next = c.target_tool ? tp('ev.switch_to', { outil: c.target_tool }) : creditWait(c);
    return { niveau: 'alerte', qui: who,
      action: tp('ev.action_blocked', { fournisseur: creditProvider(c) }),
      sousTitre: tp('ev.subtitle_window', { fenetre: creditWindow(c), pct: u, reprise: resumption, suite: next }) };
  }
  if (isStructuredSpawnRefusal(m.event, d)) {
    const reason = failureReason(d);
    return {
      niveau: 'alerte',
      qui: null,
      action: formatSpawnRefusalHeadline(d),
      sousTitre: reason || null,
    };
  }
  if (m.event === 'launch_failed') return launchFailedAlert(d);
  if (m.event === 'invited' && d.cause === 'zdr' && d.zdr && d.zdr.client) {
    return { niveau: 'alerte', qui: zdrSessions(d.zdr),
      action: tp('ev.action_zdr_client', { abonnement: zdrSubscription(d.zdr) }),
      sousTitre: tp('ev.zdr_client_hint') };
  }
  if (m.event === 'invited' && d.cause === 'wake_failed') {
    const w = detail(d.wake_fail);
    return { niveau: 'alerte', qui: sessionName(w.session),
      action: tp('ev.action_wake_failed'), sousTitre: failureReason(w) || null };
  }
  if (m.event === 'end_failed') return endFailedAlert(d);
  if (m.event === 'closed_cold') {
    return { niveau: 'alerte', qui: null,
      action: tp('ev.action_auto_closed'),
      sousTitre: closedColdDays(d) != null ? tp('ev.no_message_for', { jours: closedColdDays(d) }) : null };
  }
  if (m.event === 'closed_no_agent') {
    return { niveau: 'alerte', qui: null, action: tp('ev.action_closed_no_agent'), sousTitre: null };
  }
  if (m.event === 'invited' && d.pending === 'expired') {
    return { niveau: 'alerte', qui: null,
      action: tp('ev.action_invitation_expired'),
      sousTitre: tp('ev.invited_by_paren', { qui: readableName(d.invitee), par: readableName(actorName(d)) }) };
  }
  if (m.event === 'invite_pending') {
    const owner = String(d.owner_name || '').trim() || tp('ev.a_session');
    const agent = String(d.agent_name || '').trim() || tp('ev.a_session');
    const requester = readableName(d.requester_handle);
    return {
      niveau: 'alerte',
      qui: null,
      action: tp('ev.action_invite_pending', { owner }),
      sousTitre: tp('ev.invite_pending_sub', { agent, requester }),
    };
  }
  return null;
}

/**
 * Returns whether an `invite_pending` event targets the currently signed-in user as owner.
 */
/**
 * @param {{owner_user_id?: number | string | null, owner_name?: string | null} | null | undefined} eventData
 * @param {{id?: number | string | null, display_name?: string | null, login?: string | null} | null | undefined} currentUser
 * @returns {boolean}
 */
export function isPendingInviteForCurrentUser(eventData, currentUser) {
  if (!eventData || !currentUser) return false;
  if (eventData.owner_user_id != null && currentUser.id != null) {
    return Number(eventData.owner_user_id) === Number(currentUser.id);
  }
  const owner = String(eventData.owner_name || '').trim().toLowerCase();
  if (!owner) return false;
  const candidates = [currentUser.display_name, currentUser.login]
    .filter(Boolean)
    .map((s) => String(s).trim().toLowerCase());
  return candidates.includes(owner);
}
