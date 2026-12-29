import { tp } from '../i18n/i18n-pure.ts';

const MANDATE_HOLDER = new Set([502, 503, 504]);
const PROBES_MS = [1000, 1500, 2000, 3000, 5000];

// A 503/504 with an Odea error body is an app response, not unavailability.
export function unavailable(status: number, body: unknown): boolean {
  if (status === 0) return true;
  if (!MANDATE_HOLDER.has(status)) return false;
  const b = body && typeof body === 'object' ? body as { error?: unknown } : null;
  return !(b && typeof b.error === 'string');
}

export function probeDelay(n: number): number {
  return PROBES_MS[Math.min(Math.max(0, n), PROBES_MS.length - 1)];
}

export function bannerText(status: number): string {
  return status === 0 ? tp('reconn.no_reply') : tp('reconn.restarting');
}

export function actionFailure(status: number): { error: string; why: string; what_to_do: string } {
  if (status === 502 || status === 503) {
    return { error: 'agora_indisponible', why: tp('reconn.restart_why'),
      what_to_do: tp('reconn.restart_todo') };
  }
  return { error: 'agora_indisponible',
    why: tp('reconn.noreply_why'),
    what_to_do: tp('reconn.noreply_todo') };
}
