/*
 * Odea v2 — handoff-events-pure.js: pure rendering for the three lifecycle
 * system lines emitted on a handoff (note deposited, successor launched, and
 * takeover completed). Shared by classic handoffs and warm hibernation.
 *
 * Pure logic (neither DOM nor network).
 */

// @ts-check

/**
 * The `event_data` of a handoff lifecycle system line.
 * @typedef {object} HandoffEventData
 * @property {string} [stage]
 * @property {string} [predecessor]
 * @property {string} [successor]
 * @property {boolean} [hibernated]
 * @property {string} [requested_by]
 * @property {string} [requester]
 * @property {string} [reason]
 * @property {Record.<string, [string, string]>} [changes]
 * @property {boolean} [account_switch]
 * @property {string} [tool]
 * @property {string} [model]
 * @property {boolean} [model_set]
 * @property {string} [reasoning]
 * @property {boolean} [reasoning_set]
 * @property {string} [arbitration]
 * @property {string} [trigger]
 * @property {number} [context]
 * @property {number} [threshold]
 */

/**
 * The rendered system line.
 * @typedef {object} HandoffEventView
 * @property {string} famille
 * @property {string|null} ton
 * @property {string|null} qui
 * @property {string} texte
 */

import { mentionText as autoHandoffMention } from '../sessions/auto-handoff-pure.js';
import { tp } from '../i18n/i18n-pure.js';

/** @param {HandoffEventData} d @param {(name: string) => string} readableName @returns {string} */
function handoffReasonSuffix(d, readableName) {
  const asked = d.requested_by === 'agent' && !d.requester ? tp('ev.asked_by_itself')
    : d.requested_by ? tp('ev.asked_by', { qui: readableName(d.requester || '') }) : '';
  const why = d.reason ? (asked ? tp('ev.colon') : tp('ev.sep')) + d.reason : '';
  return asked + why;
}

/** @param {HandoffEventData} d @returns {string[]} */
function handoffChangeParts(d) {
  return Object.entries(d.changes || {})
    .map(([what, [from, to]]) => tp('ev.changed_' + what, { avant: from, apres: to }));
}

/**
 * @param {HandoffEventData} d
 * @param {boolean} includeChanges
 * @returns {string}
 */
function handoffExtraSuffix(d, includeChanges) {
  const parts = [
    d.account_switch ? tp('ev.account_switch') : autoHandoffMention(d),
    ...(includeChanges ? handoffChangeParts(d) : []),
    d.tool ? tp('ev.tool_of', { outil: d.tool }) : null,
    d.model || d.model_set ? tp('ev.model_of', { modele: d.model || tp('ev.tool_default_short') }) : null,
    d.reasoning || d.reasoning_set ? tp('ev.effort_of', { effort: d.reasoning || tp('ev.tool_default_short') }) : null,
    d.arbitration ? tp('ev.arbitration', { trace: d.arbitration }) : null,
  ].filter(Boolean);
  return parts.map((x) => tp('ev.sep') + x).join('');
}

/**
 * Renders the handoff detail of an `invited` system line (`cause === 'handoff'`).
 * Returns `{ famille, ton, qui, texte }`. Pure.
 */
/**
 * @param {HandoffEventData} d
 * @param {(name: string) => string} readableName
 * @returns {HandoffEventView}
 */
export function renderHandoffEvent(d, readableName) {
  const prev = String(d.predecessor || '');

  if (d.stage === 'note_deposited') {
    const who = readableName(prev);
    const hibernating = d.hibernated ? tp('ev.sep') + tp('ev.handoff_hibernating') : '';
    const suffix = handoffReasonSuffix(d, readableName) + handoffExtraSuffix(d, false);
    return {
      famille: 'fil',
      ton: null,
      qui: who,
      texte: tp('ev.handoff_note_deposited', { qui: who }) + hibernating + suffix,
    };
  }

  if (d.stage === 'launch_requested') {
    const who = readableName(prev);
    const changes = handoffChangeParts(d).map((x) => tp('ev.sep') + x).join('');
    return {
      famille: 'arrivee',
      ton: null,
      qui: null,
      texte: tp('ev.handoff_launch_requested', { qui: who }) + changes,
    };
  }

  // Completed takeover (legacy rows and Stage 3): session keeps its name once.
  const next = String(d.successor || '');
  const same = readableName(next) === readableName(prev);
  const who = same ? readableName(next) : readableName(prev.includes('«') ? prev : next.split('#')[0]);
  const suffix = handoffReasonSuffix(d, readableName) + handoffExtraSuffix(d, true);
  return {
    famille: 'arrivee',
    ton: 'live',
    qui: who,
    texte: tp('ev.fresh_session', { qui: who }) + suffix,
  };
}
