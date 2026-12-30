
import { $, h } from '../core/core.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { NO_REPOSITORY } from './network-g5-pure.ts';
import { graph as sharedGraph } from './network-graph.ts';
import { colorSwatches, saveRepoColor } from './repo-color-picker.ts';

interface RepoColorGraph {
  host?: HTMLElement | null;
  iles?: Array<{ il?: { repo?: string } | null; onScreen?: { g: number; d: number; h2: number; b: number } | null; grp: { visible: boolean } }>;
  nodes: Map<string, { sess?: { repo?: string | null; color_slot?: number | null } | null }>;
}

const graph = sharedGraph as unknown as RepoColorGraph;

let open: { el: HTMLElement; repo: string; stop: AbortController } | null = null;

const DRAG = 6;

function close() {
  open?.stop.abort();
  open?.el.remove();
  open = null;
}

export function plateUnder(cx: number, cy: number) {
  const frame = graph.host?.getBoundingClientRect(), x = frame ? cx - frame.left : 0, y = frame ? cy - frame.top : 0;
  const found = frame && (graph.iles || []).find((o) => o.il && o.onScreen && o.grp.visible
    && x >= o.onScreen.g && x <= o.onScreen.d && y >= o.onScreen.h2 && y <= o.onScreen.b);
  return found?.il && found.il.repo !== NO_REPOSITORY ? found.il.repo : null;
}

async function choose(repo: string, slot: number, b: HTMLButtonElement) {
  try {
    await saveRepoColor(repo, slot);
    if (open?.repo === repo) close();
  } catch (err) {
    const e = err as { status?: number; body?: { why?: string }; message?: string };
    if (e.status === 401) return;
    b.classList.add('err');
    b.title = (e.body && e.body.why) || e.message || tp('net.color_err');
  }
}

export function chooseRepoColor(repo: string, cx: number, cy: number) {
  const again = open?.repo === repo;
  close();
  if (again) return;
  const session = [...graph.nodes.values()].find((n) => n.sess?.repo === repo)?.sess;
  const buttons = colorSwatches({
    worn: session?.color_slot,
    label: (name) => tp('net.swatch_tip', { name }),
    onChoose: (slot, b) => choose(repo, slot, b),
  });
  const el = h('div', { class: 'repo-colors', role: 'group', 'aria-label': tp('net.repo_color_aria', { repo }) }, ...buttons);
  const wrap = $('#graph-wrap') as HTMLElement, frame = wrap.getBoundingClientRect(), stop = new AbortController();
  wrap.appendChild(el);
  open = { el, repo, stop };
  const within = (v: number, size: number, room: number) => Math.max(8, Math.min(room - size - 8, v));
  el.style.left = `${within(cx - frame.left - el.offsetWidth / 2, el.offsetWidth, frame.width)}px`;
  el.style.top = `${within(cy - frame.top + 14, el.offsetHeight, frame.height)}px`;
  (buttons.find((b) => b.getAttribute('aria-pressed') === 'true') || buttons[0]).focus({ preventScroll: true });
  const { signal } = stop;
  let from: { x: number; y: number } | null = null;
  document.addEventListener('pointerdown', (ev) => { if (!el.contains(ev.target as Node) && plateUnder(ev.clientX, ev.clientY) !== repo) close(); }, { capture: true, signal });
  // Close palette on camera zoom/pan so swatches do not drift off their plate.
  document.addEventListener('wheel', close, { capture: true, passive: true, signal });
  document.addEventListener('pointermove', (ev) => {
    if (!ev.buttons || el.contains(ev.target as Node)) { from = null; return; }
    from ||= { x: ev.clientX, y: ev.clientY };
    if (Math.hypot(ev.clientX - from.x, ev.clientY - from.y) > DRAG) close();
  }, { capture: true, signal });
  document.addEventListener('keydown', (ev) => {
    if (ev.key !== 'Escape') return;
    ev.stopPropagation();
    close();
  }, { capture: true, signal });
}
