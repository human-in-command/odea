import { tp } from '../i18n/i18n-pure.js';
import type { Apiv3LaunchConsent, Apiv3LaunchConsentRequest } from '../../../tests/front/types/api.generated.js';

export type Consent = Apiv3LaunchConsent;
export type ConsentRequest = Apiv3LaunchConsentRequest;

const SENTENCES = { unprompted_actions: 'consent.unprompted_actions' };

/**
 * What the consent block shows. Without a sentence that says what is accepted,
 * no button. A request on its way has no button either: only the machine says
 * the consent is given.
 */
export function launchConsentView({ kind, request, machine, tool, mine }: { kind: string; request?: ConsentRequest | null; machine: string; tool: string; mine: boolean }): { sentence: string; status: string; failed: boolean; canGive: boolean } {
  // Object.hasOwn does not narrow kind to SENTENCES keys; index type asserted.
  const key = Object.hasOwn(SENTENCES, kind) ? SENTENCES[(kind as keyof typeof SENTENCES)] : null;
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

export function awaitsConsent(line: { etat?: string | null; consent?: Consent | null }): boolean {
  return !!line.consent && line.consent.state === 'required' && !new Set(['excluded', 'absent', 'removed']).has(line.etat || '');
}

export function awaitingClickCount(cards: { request?: ConsentRequest | null }[]): number {
  return cards.filter((c) => !c.request || c.request.state !== 'pending').length;
}
