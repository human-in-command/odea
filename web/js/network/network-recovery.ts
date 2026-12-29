import { $, clear, h } from '../core/core.ts';
import { current } from '../shell/state.ts';
import { getSceneCtx, graph as sharedGraph } from './network-graph.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { createRecovery, noticeOf } from './network-recovery-pure.ts';
import type { RecoveryState } from './network-recovery-pure.ts';

const graph = sharedGraph as unknown as { ok: boolean | null };

export function drawAgain() {
  graph.ok = null;
  if (current === 'reseau') getSceneCtx().renderNetwork();
}

const retries: Partial<Record<RecoveryState, () => void>> = {};

export function onRetry(state: RecoveryState, run: () => void) { retries[state] = run; }

function retry() {
  const run = retries[recovery.state()];
  recovery.send('retry');
  if (run) run();
}

function paint(state: RecoveryState) {
  const wrap = $('#graph-wrap') as HTMLElement;
  const notice = noticeOf(state);
  let box = $('.scene-notice', wrap);
  if (!notice) { if (box) box.remove(); return; }
  if (!box) box = wrap.appendChild(h('div', { class: 'scene-notice', role: 'status' }));
  box.className = state === 'refused' ? 'scene-notice no-webgl' : 'scene-notice';
  (box as HTMLElement).dataset.state = state;
  clear(box);
  if (notice.title) box.appendChild(h('b', { text: tp(notice.title) }));
  box.appendChild(h('span', { text: notice.lines.map((key) => tp(key)).join('') }));
  if (notice.retry) box.appendChild(h('button', { class: 'gtool', type: 'button', text: tp('net.view_retry'), onclick: retry }));
}

export const recovery = createRecovery({
  setTimeout: (fn, ms) => setTimeout(fn, ms),
  clearTimeout: (id) => clearTimeout(id as number),
  onChange: paint,
});

addEventListener('odea:lang', () => paint(recovery.state()));
