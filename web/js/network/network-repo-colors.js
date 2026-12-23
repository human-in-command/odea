/*
 * Odea v2 — the user's interface, network-repo-colors.js:
 * the color of a project, chosen on its plate in the Network view: a click opens a small row of
 * the palette. Owner of that row (one at a time).
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { $, api, h } from '../core/core.js';
import { tp } from '../i18n/i18n-pure.js';
import { NO_REPOSITORY } from './network-g5-pure.js';
import { graph as sharedGraph } from './network-graph.js';
import { SLOT_COLORS, repoSlot } from './network-palette.js';

const graph = /** @type {any} */ (sharedGraph);

/** @type {{el: HTMLElement, repo: string, stop: AbortController}|null} */ let open = null;

/** How far a pressed pointer goes before it moves the view, in pixels. */
const DRAG = 6;

/** Closes the row. */
function close() {
  open?.stop.abort();
  open?.el.remove();
  open = null;
}

/** The project whose plate lies under a point of the page, or null. */
export function plateUnder(/** @type {number} */ cx, /** @type {number} */ cy) {
  const frame = graph.host?.getBoundingClientRect(), x = frame ? cx - frame.left : 0, y = frame ? cy - frame.top : 0;
  const found = frame && (graph.iles || []).find((/** @type {any} */ o) => o.il && o.onScreen && o.grp.visible
    && x >= o.onScreen.g && x <= o.onScreen.d && y >= o.onScreen.h2 && y <= o.onScreen.b);
  return found?.il && found.il.repo !== NO_REPOSITORY ? found.il.repo : null;
}

/** Sets the color; the view rereads it and repaints everything. */
async function choose(/** @type {string} */ repo, /** @type {number} */ slot, /** @type {HTMLButtonElement} */ b) {
  try {
    /** @type {import('../../../tests/front/types/api.generated.js').Reply<'PUT /api/v3/ui/network/color'>} */
    const _saved = await api('PUT', '/api/v3/ui/network/color', { repo, slot });
    if (open?.repo === repo) close();
  } catch (err) {
    // `api` throws its own error type, which carries the status and the server body
    const e = /** @type {{status?: number, body?: {why?: string}, message?: string}} */ (err);
    if (e.status === 401) return;   // the code screen is already there
    b.classList.add('err');
    b.title = (e.body && e.body.why) || e.message || tp('net.color_err');
  }
}

/**
 * Opens the row of colors of a project near a point of the page; again on the same project, closes it.
 * @param {string} repo @param {number} cx @param {number} cy
 */
export function chooseRepoColor(repo, cx, cy) {
  const again = open?.repo === repo;
  close();
  if (again) return;
  const session = [...graph.nodes.values()].find((n) => n.sess?.repo === repo)?.sess;
  const n = SLOT_COLORS.length, worn = session?.color_slot == null ? -1 : ((session.color_slot % n) + n) % n;
  const buttons = SLOT_COLORS.map((_, i) => {
    const b = /** @type {HTMLButtonElement} */ (h('button', { class: 'repo-color', type: 'button', title: tp('net.swatch_tip', { n: i + 1 }),
      'aria-label': tp('net.swatch_tip', { n: i + 1 }), 'aria-pressed': i === worn ? 'true' : 'false', style: `background:${repoSlot(i)}` }));
    b.addEventListener('click', () => choose(repo, i, b));
    return b;
  });
  const el = h('div', { class: 'repo-colors', role: 'group', 'aria-label': tp('net.repo_color_aria', { repo }) }, ...buttons);
  const wrap = /** @type {HTMLElement} */ ($('#graph-wrap')), frame = wrap.getBoundingClientRect(), stop = new AbortController();
  wrap.appendChild(el);
  open = { el, repo, stop };
  const within = (/** @type {number} */ v, /** @type {number} */ size, /** @type {number} */ room) => Math.max(8, Math.min(room - size - 8, v));
  el.style.left = `${within(cx - frame.left - el.offsetWidth / 2, el.offsetWidth, frame.width)}px`;
  el.style.top = `${within(cy - frame.top + 14, el.offsetHeight, frame.height)}px`;
  (buttons[worn] || buttons[0]).focus({ preventScroll: true });
  const { signal } = stop;
  /** @type {{x: number, y: number}|null} */ let from = null;   // where the pressed pointer began to move
  document.addEventListener('pointerdown', (ev) => { if (!el.contains(/** @type {Node} */ (ev.target)) && plateUnder(ev.clientX, ev.clientY) !== repo) close(); }, { capture: true, signal });
  // a view that moves leaves the row behind: it goes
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
