// @ts-check
/*
 * Odea v2 — launch-consent-pure.js: what the screens say of the consent a tool
 * waits for on a machine before it can be launched there. Pure: no DOM.
 */

import { tp } from '../i18n/i18n-pure.js';

/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3LaunchConsent} Consent */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3LaunchConsentRequest} ConsentRequest */

/** The sentence of each kind of consent (closed list, apiv3.LaunchConsentKind). */
const SENTENCES = { unprompted_actions: 'consent.unprompted_actions' };

/**
 * What the consent block shows. Without a sentence that says what is accepted,
 * no button. A request on its way has no button either: only the machine says
 * the consent is given.
 * @param {{ kind: string, request?: ConsentRequest | null, machine: string, tool: string, mine: boolean }} c
 *   `tool`: the name shown; `mine`: the reader owns the machine.
 * @returns {{ sentence: string, status: string, failed: boolean, canGive: boolean }}
 */
export function launchConsentView({ kind, request, machine, tool, mine }) {
  // Object.hasOwn does not narrow kind to the SENTENCES keys; the index type is asserted here.
  const key = Object.hasOwn(SENTENCES, kind) ? SENTENCES[/** @type {keyof typeof SENTENCES} */ (kind)] : null;
  if (!mine) return { sentence: tp('consent.owner_only', { outil: tool }), status: '', failed: false, canGive: false };
  if (!key) return { sentence: tp('consent.unknown', { outil: tool }), status: '', failed: false, canGive: false };
  const sentence = tp(key, { outil: tool });
  if (request && request.state === 'pending') {
    return { sentence, status: tp('consent.pending', { machine }), failed: false, canGive: false };
  }
  if (request && request.state === 'failed') {
    const status = request.reason ? tp('consent.failed_reason', { machine, raison: request.reason })
      : tp('consent.failed', { machine });
    return { sentence, status, failed: true, canGive: true };
  }
  return { sentence, status: '', failed: false, canGive: true };
}

/**
 * Whether a tool line of the Machines screen waits for the consent. A tool that
 * is excluded or gone is not launched anyway.
 * @param {{ etat?: string | null, consent?: Consent | null }} line
 * @returns {boolean}
 */
export function awaitsConsent(line) {
  return !!line.consent && line.consent.state === 'required' && line.etat !== 'excluded' && line.etat !== 'absent';
}

/**
 * How many consents wait for a click of the owner: a request already on its way
 * (pending) waits for the connector, not for them. A failed one waits for a click again.
 * @param {{ request?: ConsentRequest | null }[]} cards
 * @returns {number}
 */
export function awaitingClickCount(cards) {
  return cards.filter((c) => !c.request || c.request.state !== 'pending').length;
}
