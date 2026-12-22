// @ts-check
/*
 * Odea v2 — sessions-context-pure.js: the context cell of an open session row of the Sessions
 * screen (its class, its figure, its tooltip and its maximum), computed from the measure alone.
 * DOM-free: the rendering stays in sessions-tables.js.
 */

import { tp } from '../i18n/i18n-pure.js';
import { measureState, ringLevel, contextText, maxText, contextTitle } from './sessions-pure.js';

/**
 * The context cell of an open row.
 * @typedef {object} ContextCell
 * @property {string | null} em the state of the measure (`measureState`)
 * @property {string | null} max the context window, as text (null without a measure)
 * @property {string} classCtx the class of the cell (level, `echec`, `inconnu`…)
 * @property {string} ctxTxt the figure of the cell
 * @property {string} title the tooltip of the cell (empty when it has none)
 */

/**
 * The context cell of an open row. A failure shows with its reason even when the session is
 * unreachable; an unreachable session without a failure shows a dash.
 * @param {import('../../../tests/front/types/api.generated.js').Apiv3SessionMetricsView | null} m
 * @param {boolean} unreachable
 * @param {number | null} p the context share of the session, as a percentage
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
