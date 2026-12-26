// @ts-check

import { tp } from '../i18n/i18n-pure.js';

/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3LaunchConsent} Consent */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3LaunchConsentRequest} ConsentRequest */

const SENTENCES = { unprompted_actions: 'consent.unprompted_actions' };

/**
 * What the consent block shows. Without a sentence that says what is accepted,
 * no button. A request on its way has no button either: only the machine says
 * the consent is given.
 * @param {{ kind: string, request?: ConsentRequest | null, machine: string, tool: string, mine: boolean }} c
 * @returns {{ sentence: string, status: string, failed: boolean, canGive: boolean }}
 */
export function launchConsentView({ kind, request, machine, tool, mine }) {
  // Object.hasOwn does not narrow kind to SENTENCES keys; index type asserted.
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
 * @param {{ etat?: string | null, consent?: Consent | null }} line
 * @returns {boolean}
 */
export function awaitsConsent(line) {
  return !!line.consent && line.consent.state === 'required' && !new Set(['excluded', 'absent', 'removed']).has(line.etat || '');
}

/**
 * @param {{ request?: ConsentRequest | null }[]} cards
 * @returns {number}
 */
export function awaitingClickCount(cards) {
  return cards.filter((c) => !c.request || c.request.state !== 'pending').length;
}
