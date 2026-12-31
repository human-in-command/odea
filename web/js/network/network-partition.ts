import { $, api, appendAll, clear, h } from '../core/core.ts';
import { now } from '../core/core-pure.ts';
import { formatDecimal, formatHourMinute, formatInteger, formatShortDay, formatShortDayTime } from '../core/formats-pure.ts';
import { contextMode } from '../core/context-filter-pure.ts';
import { currentContextFilter } from '../core/context-filter.ts';
import { tn, tp } from '../i18n/i18n-pure.ts';
import { current } from '../shell/state.ts';
import { getSceneCtx } from './network-graph.ts';
import { activeRedrawCause, recordNetworkRedraw, redrawNowMs } from './network-redraw-telemetry.ts';
import type { NetworkRedrawCause } from './network-redraw-telemetry-pure.ts';
import { agentColor, forgetPalette } from './network-palette.ts';
import { frameOf, lineAt, timeAt, xOf } from './network-partition-pure.ts';
import { BRIDGES_DRAWN, paintArches, paintLineages, paintRivers, svg } from './network-partition-paint.ts';
import { createTemporalReader } from './network-temporal-data.ts';
import type { HeadOf } from './network-temporal-pure.ts';
import { WINDOW_HOURS, axisOf, exchangesAt, lineageIndex, lineagesOf, scoreOf, stepAt } from './network-temporal-pure.ts';
import type { Exchange, Lineage, Message, Project, Score } from './network-temporal-pure.ts';
import type { Frame, Lane, Row } from './network-partition-pure.ts';
import type { UiOverviewWindow } from '../../../tests/front/types/api.generated.js';

interface Drawn {
  score: Score;
  frame: Frame;
  lanes: Lane[];
  rows: Row[];
  lineages: Lineage[];
  messages: Message[];
  headOf: HeadOf;
  subjects: Map<number, string>;
  height: number;
}
type Parts = ReturnType<typeof buildParts>;

const WINDOW_STORE = 'odea-partition-window';
const TIP_THREADS = 4;

let hours = 24;
try {
  const kept = Number(localStorage.getItem(WINDOW_STORE));
  if (WINDOW_HOURS.includes(kept)) hours = kept;
} catch {}
let project: string | null = null;
let pinnedMs: number | null = null;
let shownWindow: UiOverviewWindow | null | undefined = null;
let parts: Parts | null = null;
let drawn: Drawn | null = null;
let drawAsked = false;
let pendingDrawCause: NetworkRedrawCause | null = null;

const reader = createTemporalReader({ get: (path) => api('GET', path), clock: now, onChange: askDraw });

const onScreen = () => !!parts && current === 'reseau' && !document.hidden;
const nameOf = (key: string) => key || tp('partition.no_project');
const tintOf = (p: Project) => agentColor({ color_slot: p.slot, color_hex: p.hex });

function factsOf(p: Project) {
  return [tn('partition.messages', p.messages, { n: formatInteger(p.messages) }), tn('partition.sessions', p.sessions),
    p.handoffs.length ? tn('partition.handoffs', p.handoffs.length) : ''].filter(Boolean).join(' · ');
}

function buildParts() {
  const windows = h('div', { class: 'pt-windows', role: 'group' }, WINDOW_HOURS.map((n) =>
    h('button', { type: 'button', class: 'pt-window', dataset: { hours: n }, onclick: () => chooseWindow(n) })));
  const choice = h('select', { class: 'pt-project', onchange: () => chooseProject(choice.value === '*' ? null : choice.value.slice(1)) }) as HTMLSelectElement;
  const picture = svg('svg', { class: 'pt-picture', 'aria-hidden': 'true' });
  const cursor = svg('g', { class: 'pt-cursor' }), layer = svg('g', {});
  picture.append(layer, cursor);
  const hoursLine = svg('svg', { class: 'pt-hours', 'aria-hidden': 'true', height: 18 });
  const names = h('div', { class: 'pt-names' });
  const stage = h('div', { class: 'pt-stage' }, picture, names);
  const scroll = h('div', { class: 'pt-scroll' }, stage);
  const tip = h('div', { class: 'pt-tip', hidden: true });
  const idle = h('div', { class: 'pt-idle' });
  const note = h('p', { class: 'pt-note', role: 'status' });
  const legend = h('p', { class: 'pt-legend' });
  const root = h('section', { class: 'partition' }, h('div', { class: 'pt-bar' }, windows, choice, note), scroll, hoursLine,
    h('div', { class: 'pt-foot' }, idle, legend), tip);
  return { root, windows, choice, picture, hoursLine, layer, cursor, names, stage, scroll, tip, idle, note, legend };
}

function bindParts(p: Parts) {
  for (const kind of ['pointermove', 'pointerdown', 'pointerup']) p.root.addEventListener(kind, (ev: Event) => ev.stopPropagation());
  p.stage.addEventListener('pointermove', (ev: PointerEvent) => { if (ev.pointerType === 'mouse') pointAt(ev); });
  p.stage.addEventListener('pointerleave', () => showInstant(pinnedMs, null));
  p.stage.addEventListener('click', (ev: MouseEvent) => {
    const target = ev.target as Element;
    if (target.closest('button')) return;
    const river = target.closest('.pt-river');
    if (river) { chooseProject(river.getAttribute('data-key')); return; }
    const at = placeOf(ev);
    if (!drawn || at.t === null) { pinnedMs = null; showInstant(null, null); return; }
    pinnedMs = pinnedMs !== null && stepAt(drawn.score.axis, pinnedMs) === stepAt(drawn.score.axis, at.t) ? null : at.t;
    showInstant(pinnedMs, pinnedMs === null ? null : ev);
  });
  p.root.addEventListener('keydown', (ev: KeyboardEvent) => {
    if (ev.key !== 'Escape' || (project === null && pinnedMs === null)) return;
    ev.stopPropagation();
    if (pinnedMs !== null) { pinnedMs = null; showInstant(null, null); } else chooseProject(null);
  });
  new ResizeObserver(askDraw).observe(p.scroll);
}

// window_: the period the screen holds.
export function showPartition(window_: UiOverviewWindow | null | undefined) {
  const wrap = $('#graph-wrap');
  if (!parts || !wrap.contains(parts.root)) {
    parts = buildParts();
    bindParts(parts);
    wrap.appendChild(parts.root);
    wrap.classList.add('rendered-partition');
  }
  shownWindow = window_;
  pendingDrawCause = pendingDrawCause ?? activeRedrawCause('live_overview');
  refresh();
}

export function closePartition() {
  if (!parts) return;
  $('#graph-wrap').classList.remove('rendered-partition');
  parts.root.remove();
  parts = null;
  drawn = null;
}

function refresh() {
  const asked = hours;
  reader.read(asked, contextMode(currentContextFilter()), () => onScreen() && hours === asked);
  askDraw();
}

function chooseWindow(n: number) {
  if (n === hours) return;
  hours = n;
  pinnedMs = null;
  pendingDrawCause = 'filter_or_period';
  try { localStorage.setItem(WINDOW_STORE, String(n)); } catch {}
  refresh();
}

export function partitionProject() { return project; }
export function restorePartitionProject(key: string | null) { project = key; }

function chooseProject(key: string | null) {
  if (key === project) return;
  project = key;
  pinnedMs = null;
  pendingDrawCause = 'filter_or_period';
  if (parts) parts.scroll.scrollTop = 0;
  askDraw();
}

function askDraw() {
  if (drawAsked) return;
  drawAsked = true;
  requestAnimationFrame(() => {
    drawAsked = false;
    if (parts && onScreen()) draw(parts);
  });
}

function draw(p: Parts) {
  const width = p.scroll.clientWidth, room = p.scroll.clientHeight;
  if (!width || !room) return;
  const t0 = redrawNowMs();
  const { facts, subjects, state } = reader.facts(hours, shownWindow);
  const axis = axisOf(hours, now()), score = scoreOf(facts, axis), frame = frameOf(width);
  if (project !== null && score.projects.length && !score.projects.some((x) => x.key === project)) project = null;
  const focus = score.projects.find((x) => x.key === project);
  const texts = { now: tp('partition.now'),
    tick: (at: number, day: boolean) => (day ? formatShortDay(new Date(at)) : formatHourMinute(new Date(at))),
    alone: (n: number) => tp('partition.alone', { messages: tn('partition.messages', n, { n: formatInteger(n) }) }) };
  const { rows: lineages, still } = focus ? lineagesOf(facts, axis, focus.key) : { rows: [], still: 0 };
  const rivers = focus ? null : paintRivers(score, frame, room, tintOf, texts);
  const tree = focus ? paintLineages(score, lineages, frame, room, tintOf(focus), texts) : null;
  const height = (rivers || tree)?.height || room;
  drawn = { score, frame, lanes: rivers?.lanes || [], rows: tree?.rows || [], lineages, messages: facts.messages,
    headOf: lineageIndex(facts.sessions).headOf, subjects, height };
  for (const [k, v] of [['width', width], ['height', height], ['viewBox', `0 0 ${width} ${height}`]]) p.picture.setAttribute(String(k), String(v));
  p.stage.style.setProperty('height', `${height}px`);
  p.root.classList.toggle('narrow', frame.narrow);
  p.layer.replaceChildren(...(rivers || tree)?.nodes || []);
  p.hoursLine.setAttribute('width', String(width));
  p.hoursLine.replaceChildren(...(rivers || tree)?.hours || []);
  drawNames(p, drawn);
  drawControls(p, score, state);
  drawFoot(p, score, focus, still);
  showInstant(pinnedMs, null);
  const drawCause = pendingDrawCause ?? undefined;
  pendingDrawCause = null;
  recordNetworkRedraw({
    step: 'scene_reinit',
    cause: drawCause,
    view: 'partition',
    moved: 0,
    nodes: drawn.lanes.length + drawn.rows.length,
    durationMs: redrawNowMs() - t0,
  });
}

function drawNames(p: Parts, d: Drawn) {
  const known = new Map([...p.names.children].map((el) => [(el as HTMLElement).dataset.name, el as HTMLElement]));
  const lines = d.rows.length
    ? d.rows.map((r, i) => ({ id: `s${r.id}`, y: r.nameY, indent: r.indent, text: d.lineages[i].label, facts: '',
      title: tp('partition.open_session', { session: d.lineages[i].label }), open: () => getSceneCtx().openOvSessionSheet(d.lineages[i].sessionId) }))
    : d.lanes.map((l) => {
      const x = d.score.projects.find((y) => y.key === l.key) as Project;
      return { id: `p${l.key}`, y: l.nameY, indent: 0, text: nameOf(l.key), facts: factsOf(x),
        title: tp('partition.open_project', { project: nameOf(l.key), facts: factsOf(x) }), open: () => chooseProject(l.key) };
    });
  const els = lines.map((line) => {
    const el = known.get(line.id) || h('button', { type: 'button', class: 'pt-name', dataset: { name: line.id } }, h('b'), h('span')) as HTMLElement;
    known.delete(line.id);
    el.onclick = line.open;
    el.title = line.title;
    el.setAttribute('aria-label', line.title);
    el.children[0].textContent = line.text;
    el.children[1].textContent = line.facts;
    el.style.setProperty('top', `${line.y}px`);
    el.style.setProperty('left', `${line.indent}px`);
    el.style.setProperty('width', `${(d.frame.narrow ? d.frame.right : d.frame.left - 12) - line.indent}px`);
    if (!el.parentNode) p.names.appendChild(el);
    return el;
  });
  for (const el of known.values()) el.remove();
  els.forEach((el, i) => { if (p.names.children[i] !== el) p.names.insertBefore(el, p.names.children[i] || null); });
  p.names.dataset.humans = tp('partition.humans');
}

function drawControls(p: Parts, score: Score, state: 'loading' | 'ready' | 'failed') {
  p.root.setAttribute('aria-label', tp('partition.aria'));
  p.windows.setAttribute('aria-label', tp('partition.window_aria'));
  for (const b of p.windows.children) {
    const n = Number((b as HTMLElement).dataset.hours);
    b.textContent = n === 6 ? tp('partition.window_6') : n === 24 ? tp('partition.window_24') : tp('partition.window_168');
    b.classList.toggle('on', n === hours);
    b.setAttribute('aria-pressed', String(n === hours));
  }
  p.choice.setAttribute('aria-label', tp('partition.project_aria'));
  const options = [['*', tp('partition.all_projects')], ...score.projects.map((x) => [`=${x.key}`, nameOf(x.key)])];
  const sig = JSON.stringify(options);
  if (p.choice.dataset.sig !== sig) {
    p.choice.dataset.sig = sig;
    appendAll(clear(p.choice), options.map(([value, text]) => h('option', { value, text })));
  }
  p.choice.value = project === null ? '*' : `=${project}`;
  const empty = !score.projects.some((x) => x.active) && !score.totals.messages;
  const note = state === 'loading' ? tp('partition.loading') : state === 'failed' ? tp('partition.failed')
    : empty ? tp('partition.empty') : '';
  if (p.note.textContent !== note) p.note.textContent = note;
  p.note.classList.toggle('bad', state === 'failed');
}

function drawFoot(p: Parts, score: Score, focus: Project | undefined, still: number) {
  const idle = focus ? [] : score.projects.filter((x) => !x.active);
  const sig = JSON.stringify([idle.map((x) => [x.key, x.messages]), tp('partition.idle', { n: idle.length })]);
  if (p.idle.dataset.sig !== sig) {
    p.idle.dataset.sig = sig;
    appendAll(clear(p.idle), idle.length ? [h('span', { class: 'pt-idle-title', text: tp('partition.idle', { n: idle.length }) }),
      ...idle.map((x) => h('button', { type: 'button', class: 'pt-idle-project', title: tp('partition.open_project', { project: nameOf(x.key), facts: factsOf(x) }),
        onclick: () => chooseProject(x.key) }, nameOf(x.key), h('span', { text: formatInteger(x.messages) })))] : []);
  }
  p.idle.hidden = !idle.length;
  const legend = [tp(focus ? 'partition.legend_project' : 'partition.legend'),
    !focus && score.bridges.length > BRIDGES_DRAWN ? tp('partition.bridges_shown', { n: BRIDGES_DRAWN, total: score.bridges.length }) : '', still ? tn('partition.still', still) : '',
    score.totals.unplaced ? tn('partition.unplaced', score.totals.unplaced) : ''].filter(Boolean).join(' · ');
  if (p.legend.textContent !== legend) p.legend.textContent = legend;
}

function placeOf(ev: MouseEvent) {
  const box = parts!.stage.getBoundingClientRect();
  const x = ev.clientX - box.left, y = ev.clientY - box.top;
  return { x, y, t: drawn ? timeAt(drawn.score.axis, drawn.frame, x) : null };
}

function pointAt(ev: MouseEvent) {
  const at = placeOf(ev);
  showInstant(at.t ?? pinnedMs, at.t === null ? null : ev);
}

// ev: the pointer that asks for the details, if any.
function showInstant(t: number | null, ev: MouseEvent | null) {
  if (!parts || !drawn) return;
  const { score, frame, rows } = drawn, { axis } = score, step = t === null ? -1 : stepAt(axis, t);
  if (t === null || step < 0) { parts.cursor.replaceChildren(); parts.tip.hidden = true; return; }
  const x = xOf(axis, frame, t);
  const exchanges = rows.length ? exchangesAt(drawn.messages, axis, t, drawn.headOf, new Set(rows.map((r) => r.id))) : [];
  parts.cursor.replaceChildren(svg('line', { class: 'pt-cursor-line', x1: x, x2: x, y1: 16, y2: drawn.height }),
    ...paintArches(exchanges, rows, x, frame));
  if (!ev) { parts.tip.hidden = true; return; }
  const from = axis.startMs + step * axis.stepMs, y = placeOf(ev).y;
  const when = `${(hours > 24 ? formatShortDayTime : formatHourMinute)(new Date(from))} – ${formatHourMinute(new Date(Math.min(from + axis.stepMs, axis.nowMs)))}`;
  const human = score.pulses.find((q) => q.step === step)?.count || 0;
  const lane = lineAt(drawn.lanes, y), row = lineAt(rows, y);
  const flowing = lane && score.projects.find((q) => q.key === lane.key), lineage = row && drawn.lineages.find((q) => q.id === row.id);
  const line = flowing ? { name: nameOf(flowing.key), value: flowing.value[step] } : lineage ? { name: lineage.label, value: lineage.value[step] } : null;
  appendAll(clear(parts.tip), [h('div', { class: 'pt-tip-when', text: when }),
    line ? h('div', null, h('b', { text: line.name }), ` · ${tp('partition.at_work', { n: formatDecimal(line.value, 1) })}`) : null,
    human ? h('div', { class: 'pt-tip-human', text: tn('partition.human', human) }) : null,
    ...threadsOf(exchanges).map(([thread, n]) => h('div', { class: 'pt-tip-thread',
      text: `${drawn!.subjects.get(thread) || `#${thread}`} · ${tn('partition.messages', n)}` }))].filter(Boolean));
  parts.tip.hidden = false;
  placeTip(parts, ev);
}

function threadsOf(exchanges: Exchange[]): [number, number][] {
  const byThread = new Map<number, number>();
  for (const e of exchanges) byThread.set(e.thread, (byThread.get(e.thread) || 0) + e.count);
  return [...byThread].sort((a, b) => b[1] - a[1]).slice(0, TIP_THREADS);
}

function placeTip(p: Parts, ev: MouseEvent) {
  const box = p.root.getBoundingClientRect(), wide = p.tip.offsetWidth, tall = p.tip.offsetHeight;
  const x = ev.clientX - box.left, y = ev.clientY - box.top;
  p.tip.style.setProperty('left', `${Math.max(8, x + 16 + wide > box.width ? x - 16 - wide : x + 16)}px`);
  p.tip.style.setProperty('top', `${Math.max(8, Math.min(y + 14, box.height - tall - 8))}px`);
}

addEventListener('odea:theme', () => { if (parts) { forgetPalette(); askDraw(); } });
addEventListener('odea:lang', () => { if (parts) askDraw(); });
