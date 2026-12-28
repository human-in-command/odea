
import { $, h } from '../core/core.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { NO_REPOSITORY } from './network-g5-pure.js';
import { graph as sharedGraph } from './network-graph.ts';
import { colorSwatches, saveRepoColor } from './repo-color-picker.js';

const graph = /** @type {any} */ (sharedGraph);

/** @type {{el: HTMLElement, repo: string, stop: AbortController}|null} */ let open = null;

const DRAG = 6;

function close() {
  open?.stop.abort();
  open?.el.remove();
  open = null;
}

export function plateUnder(/** @type {number} */ cx, /** @type {number} */ cy) {
  const frame = graph.host?.getBoundingClientRect(), x = frame ? cx - frame.left : 0, y = frame ? cy - frame.top : 0;
  const found = frame && (graph.iles || []).find((/** @type {any} */ o) => o.il && o.onScreen && o.grp.visible
    && x >= o.onScreen.g && x <= o.onScreen.d && y >= o.onScreen.h2 && y <= o.onScreen.b);
  return found?.il && found.il.repo !== NO_REPOSITORY ? found.il.repo : null;
}

async function choose(/** @type {string} */ repo, /** @type {number} */ slot, /** @type {HTMLButtonElement} */ b) {
  try {
    await saveRepoColor(repo, slot);
    if (open?.repo === repo) close();
  } catch (err) {
    const e = /** @type {{status?: number, body?: {why?: string}, message?: string}} */ (err);
    if (e.status === 401) return;
    b.classList.add('err');
    b.title = (e.body && e.body.why) || e.message || tp('net.color_err');
  }
}

/**
 * @param {string} repo @param {number} cx @param {number} cy
 */
export function chooseRepoColor(repo, cx, cy) {
  const again = open?.repo === repo;
  close();
  if (again) return;
  const session = [...graph.nodes.values()].find((n) => n.sess?.repo === repo)?.sess;
  const buttons = colorSwatches({
    worn: session?.color_slot,
    label: (n) => tp('net.swatch_tip', { n }),
    onChoose: (slot, b) => choose(repo, slot, b),
  });
  const el = h('div', { class: 'repo-colors', role: 'group', 'aria-label': tp('net.repo_color_aria', { repo }) }, ...buttons);
  const wrap = /** @type {HTMLElement} */ ($('#graph-wrap')), frame = wrap.getBoundingClientRect(), stop = new AbortController();
  wrap.appendChild(el);
  open = { el, repo, stop };
  const within = (/** @type {number} */ v, /** @type {number} */ size, /** @type {number} */ room) => Math.max(8, Math.min(room - size - 8, v));
  el.style.left = `${within(cx - frame.left - el.offsetWidth / 2, el.offsetWidth, frame.width)}px`;
  el.style.top = `${within(cy - frame.top + 14, el.offsetHeight, frame.height)}px`;
  (buttons.find((b) => b.getAttribute('aria-pressed') === 'true') || buttons[0]).focus({ preventScroll: true });
  const { signal } = stop;
  /** @type {{x: number, y: number}|null} */ let from = null;
  document.addEventListener('pointerdown', (ev) => { if (!el.contains(/** @type {Node} */ (ev.target)) && plateUnder(ev.clientX, ev.clientY) !== repo) close(); }, { capture: true, signal });
  // Close palette on camera zoom/pan so swatches do not drift off their plate.
  document.addEventListener('wheel', close, { capture: true, passive: true, signal });
  document.addEventListener('pointermove', (ev) => {
    if (!ev.buttons || el.contains(/** @type {Node} */ (ev.target))) { from = null; return; }
    from ||= { x: ev.clientX, y: ev.clientY };
    if (Math.hypot(ev.clientX - from.x, ev.clientY - from.y) > DRAG) close();
  }, { capture: true, signal });
  document.addEventListener('keydown', (ev) => {
    if (ev.key !== 'Escape') return;
    ev.stopPropagation();
    close();
  }, { capture: true, signal });
}
