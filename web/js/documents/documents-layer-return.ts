
import { h } from '../core/core.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { returnAfterRead } from '../decks/decks-round-pure.ts';

const SLOW_MS = 500;
const LIMIT_MS = 8000;

export function reshowLayer(layer: any, seen: number | null, isCurrent: () => boolean, remount: () => void) {
  const { work, body } = layer;
  body.style.visibility = 'hidden';
  const loading = h('p', { class: 'faint', role: 'status', text: tp('common.loading'), hidden: true });
  layer.racine.insertBefore(loading, body);
  let settled = false;
  const slow = setTimeout(() => { loading.hidden = false; }, SLOW_MS);
  const limit = setTimeout(() => finish(false), LIMIT_MS);
  const finish = (ok: boolean) => {
    if (settled) return;
    settled = true;
    clearTimeout(slow);
    clearTimeout(limit);
    loading.remove();
    if (!isCurrent()) return;
    layer.revealing = false;
    const next = returnAfterRead(!!layer.parked, seen, work.round(), ok);
    if (next === 'remount') remount();
    else if (next === 'reveal') { layer.seen = null; body.style.visibility = ''; }
  };
  work.refresh().then((ok: boolean) => finish(ok !== false), () => finish(false));
}
