// @ts-check
/*
 * Odea v2 — the user's interface, documents-layer-return.js: the return to a deck layer that
 * stayed mounted while the reader was on another view. The layer is hidden while its deck is
 * read again; a loading line shows when that is slow; it is mounted again when its round
 * moved, when the read failed, or when it did not answer in time.
 *
 * Native ES module, no build tool; entry point and loading rules: documents-screen.js.
 */

import { h } from '../core/core.js';
import { tp } from '../i18n/i18n-pure.js';
import { returnAfterRead } from '../decks/decks-round-pure.js';

const SLOW_MS = 500;
const LIMIT_MS = 8000;

/**
 * @param {any} layer the mounted layer (its body, racine, work, parked)
 * @param {number | null} seen the round the reader last saw
 * @param {() => boolean} isCurrent whether the layer is still the one shown
 * @param {() => void} remount mounts the layer again
 */
export function reshowLayer(layer, seen, isCurrent, remount) {
  const { work, body } = layer;
  body.style.visibility = 'hidden';
  const loading = h('p', { class: 'faint', role: 'status', text: tp('common.loading'), hidden: true });
  layer.racine.appendChild(loading);
  let settled = false;
  const slow = setTimeout(() => { loading.hidden = false; }, SLOW_MS);
  const limit = setTimeout(() => finish(false), LIMIT_MS);
  /** @param {boolean} ok */
  const finish = (ok) => {
    if (settled) return;
    settled = true;
    clearTimeout(slow);
    clearTimeout(limit);
    loading.remove();
    if (!isCurrent()) return;
    const next = returnAfterRead(!!layer.parked, seen, work.round(), ok);
    if (next === 'remount') remount();
    else if (next === 'reveal') { layer.seen = null; body.style.visibility = ''; }
  };
  work.refresh().then((/** @type {boolean} */ ok) => finish(ok !== false), () => finish(false));
}
