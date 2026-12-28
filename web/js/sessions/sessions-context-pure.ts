import type { Apiv3SessionMetricsView } from '../../../tests/front/types/api.generated.js';
import { tp } from '../i18n/i18n-pure.ts';
import { measureState, ringLevel, contextText, maxText, contextTitle } from './sessions-pure.ts';

export type ContextCell = {
  em: string | null,
  max: string | null,
  classCtx: string,
  ctxTxt: string,
  title: string
};

// Show failure reason even when unreachable; show dash only for non-failed unreachable.
export function contextCell(m: Apiv3SessionMetricsView | null, unreachable: boolean, p: number | null): ContextCell {
  const em = measureState(m);
  const max = m ? maxText(m.context_max) : null;
  const classCtx = em === 'echec' ? 'echec'
    : unreachable || em == null || em === 'non_mesuree' ? 'inconnu'
      : em === 'mesuree' ? ringLevel(p) : em;
  const ctxTxt = em === 'echec' ? tp('ss.ctx_fail') : unreachable ? '—' : contextText(m);
  const title = m && (em === 'echec' || !unreachable) ? (contextTitle(m) || (max ? tp('ss.ctx_pct_of', { p, max }) : tp('ss.ctx_pct', { p }))) : '';
  return { em, max, classCtx, ctxTxt, title };
}
