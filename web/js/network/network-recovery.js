import { $, clear, h } from '../core/core.js';
import { current } from '../shell/state.js';
import { getSceneCtx, graph as sharedGraph } from './network-graph.js';
import { tp } from '../i18n/i18n-pure.js';
import { createRecovery, noticeOf } from './network-recovery-pure.js';

/** @typedef {import('./network-recovery-pure.js').RecoveryState} RecoveryState */

const graph = /** @type {{ ok: boolean | null }} */ (/** @type {unknown} */ (sharedGraph));

export function drawAgain() {
  graph.ok = null;
  if (current === 'reseau') getSceneCtx().renderNetwork();
}

/** @type {Partial<Record<RecoveryState, () => void>>} */
const retries = {};

/**
 * @param {RecoveryState} state
 * @param {() => void} run
 */
export function onRetry(state, run) { retries[state] = run; }

function retry() {
  const run = retries[recovery.state()];
  recovery.send('retry');
  if (run) run();
}

/** @param {RecoveryState} state */
function paint(state) {
  const wrap = $('#graph-wrap');
  const notice = noticeOf(state);
  let box = $('.scene-notice', wrap);
  if (!notice) { if (box) box.remove(); return; }
  if (!box) box = wrap.appendChild(h('div', { class: 'scene-notice', role: 'status' }));
  box.className = state === 'refused' ? 'scene-notice no-webgl' : 'scene-notice';
  box.dataset.state = state;
  clear(box);
  if (notice.title) box.appendChild(h('b', { text: tp(notice.title) }));
  box.appendChild(h('span', { text: notice.lines.map((key) => tp(key)).join('') }));
  if (notice.retry) box.appendChild(h('button', { class: 'gtool', type: 'button', text: tp('net.view_retry'), onclick: retry }));
}

export const recovery = createRecovery({
  setTimeout: (fn, ms) => setTimeout(fn, ms),
  clearTimeout: (id) => clearTimeout(/** @type {number} */ (id)),
  onChange: paint,
});

addEventListener('odea:lang', () => paint(recovery.state()));
