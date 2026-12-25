// @ts-check

// @ts-check

import { tp } from '../i18n/i18n-pure.js';

const MANDATE_HOLDER = new Set([502, 503, 504]);
const PROBES_MS = [1000, 1500, 2000, 3000, 5000];

// A 503/504 with an Odea error body is an app response, not unavailability.
/**
 * @param {number} status
 * @param {{error?: unknown}|null|undefined} body
 * @returns {boolean}
 */
export function unavailable(status, body) {
  if (status === 0) return true;
  if (!MANDATE_HOLDER.has(status)) return false;
  return !(body && typeof body.error === 'string');
}

/**
 * @param {number} n
 * @returns {number}
 */
export function probeDelay(n) {
  return PROBES_MS[Math.min(Math.max(0, n), PROBES_MS.length - 1)];
}

/**
 * @param {number} status
 * @returns {string}
 */
export function bannerText(status) {
  return status === 0 ? tp('reconn.no_reply') : tp('reconn.restarting');
}

/**
 * @param {number} status
 * @returns {{error: string, why: string, what_to_do: string}}
 */
export function actionFailure(status) {
  if (status === 502 || status === 503) {
    return { error: 'agora_indisponible', why: tp('reconn.restart_why'),
      what_to_do: tp('reconn.restart_todo') };
  }
  return { error: 'agora_indisponible',
    why: tp('reconn.noreply_why'),
    what_to_do: tp('reconn.noreply_todo') };
}
