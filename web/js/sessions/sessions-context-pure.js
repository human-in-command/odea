// @ts-check

import { tp } from '../i18n/i18n-pure.js';
import { measureState, ringLevel, contextText, maxText, contextTitle } from './sessions-pure.js';

/**
 * @typedef {object} ContextCell
 * @property {string | null} em
 * @property {string | null} max
 * @property {string} classCtx
 * @property {string} ctxTxt
 * @property {string} title
 */

// Show failure reason even when unreachable; show dash only for non-failed unreachable.
/**
 * @param {import('../../../tests/front/types/api.generated.js').Apiv3SessionMetricsView | null} m
 * @param {boolean} unreachable
 * @param {number | null} p
 * @returns {ContextCell}
 */
export function contextCell(m, unreachable, p) {
  const em = measureState(m);
  const max = m ? maxText(m.context_max) : null;
  const classCtx = em === 'echec' ? 'echec'
    : unreachable || em == null || em === 'non_mesuree' ? 'inconnu'
      : em === 'mesuree' ? ringLevel(p) : em;
  const ctxTxt = em === 'echec' ? tp('ss.ctx_fail') : unreachable ? '—' : contextText(m);
  const title = m && (em === 'echec' || !unreachable) ? (contextTitle(m) || (max ? tp('ss.ctx_pct_of', { p, max }) : tp('ss.ctx_pct', { p }))) : '';
  return { em, max, classCtx, ctxTxt, title };
}
