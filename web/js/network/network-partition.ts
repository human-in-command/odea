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
import {
  TEMPORAL_MODES,
  dialFrameOf,
  dialProjectAt,
  dialSessionAt,
  dialTimeAt,
  inDialHub,
  normalizeTemporalMode,
} from './network-dial-pure.ts';
import type { DialFrame, DialProjectRing, DialSessionRing, TemporalMode } from './network-dial-pure.ts';
import { paintDialCursor, paintDialFocus, paintDialOverview } from './network-dial-paint.ts';
import { createTemporalReader } from './network-temporal-data.ts';
import type { HeadOf } from './network-temporal-pure.ts';
import { WINDOW_HOURS, axisOf, exchangesAt, lineageIndex, lineagesOf, scoreOf, stepAt } from './network-temporal-pure.ts';
import type { Exchange, Facts, Lineage, Message, Project, Score } from './network-temporal-pure.ts';
import type { Frame, Lane, Row } from './network-partition-pure.ts';
import type { UiOverviewWindow } from '../../../tests/front/types/api.generated.js';

interface Drawn {
  mode: TemporalMode;
  score: Score;
  frame: Frame;
  dialFrame: DialFrame | null;
  lanes: Lane[];
  rows: Row[];
  dialRings: DialProjectRing[];
  dialSessions: DialSessionRing[];
  dialSessionMap: Map<number, DialSessionRing>;
  dialOverflow: Project[];
  dialHiddenSessions: number;
  lineages: Lineage[];
  messages: Message[];
  headOf: HeadOf;
  subjects: Map<number, string>;
  height: number;
}
type Parts = ReturnType<typeof buildParts>;

const WINDOW_STORE = 'odea-partition-window';
const MODE_STORE = 'odea-partition-mode';
const TIP_THREADS = 4;

let hours = 24;
let mode: TemporalMode = 'partition';
try {
  const kept = Number(localStorage.getItem(WINDOW_STORE));
  if (WINDOW_HOURS.includes(kept)) hours = kept;
  mode = normalizeTemporalMode(localStorage.getItem(MODE_STORE));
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
  const modes = h('div', { class: 'pt-modes', role: 'group' }, TEMPORAL_MODES.map((m) =>
    h('button', { type: 'button', class: 'pt-mode', dataset: { mode: m }, onclick: () => chooseMode(m) })));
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
  const root = h('section', { class: 'partition' }, h('div', { class: 'pt-bar' }, windows, modes, choice, note), scroll, hoursLine,
    h('div', { class: 'pt-foot' }, idle, legend), tip);
  return { root, windows, modes, choice, picture, hoursLine, layer, cursor, names, stage, scroll, tip, idle, note, legend };
}

function bindParts(p: Parts) {
  for (const kind of ['pointermove', 'pointerdown', 'pointerup']) p.root.addEventListener(kind, (ev: Event) => ev.stopPropagation());
  p.stage.addEventListener('pointermove', (ev: PointerEvent) => { if (ev.pointerType === 'mouse') pointAt(ev); });
  p.stage.addEventListener('pointerleave', () => { setDialHighlight(p, null); showInstant(pinnedMs, null); });
  p.stage.addEventListener('click', (ev: MouseEvent) => onStageClick(ev));
  p.root.addEventListener('keydown', (ev: KeyboardEvent) => {
    const target = ev.target as Element | null;
    if ((ev.key === 'Enter' || ev.key === ' ') && target?.closest('.dl-hub-back')) {
      ev.preventDefault();
      chooseProject(null);
      return;
    }
    if (ev.key !== 'Escape' || (project === null && pinnedMs === null)) return;
    ev.stopPropagation();
    if (pinnedMs !== null) { pinnedMs = null; showInstant(null, null); } else chooseProject(null);
  });
  new ResizeObserver(() => {
    if (mode === 'dial' && drawn?.mode === 'dial' && drawn.dialFrame) {
      const w = p.scroll.clientWidth, h = p.scroll.clientHeight;
      if (w === drawn.dialFrame.width && (drawn.dialFrame.narrow || h === drawn.dialFrame.height)) return;
    }
    askDraw();
  }).observe(p.scroll);
}

function onStageClick(ev: MouseEvent) {
  const target = ev.target as Element;
  if (target.closest('button')) return;
  if (target.closest('.dl-hub-back')) { chooseProject(null); return; }
  const river = target.closest('.pt-river, .dl-ring');
  if (river) { chooseProject(river.getAttribute('data-key')); return; }
  const at = placeOf(ev);
  if (drawn?.mode === 'dial' && drawn.dialFrame && project !== null && inDialHub(drawn.dialFrame, at.x, at.y)) {
    chooseProject(null);
    return;
  }
  if (!drawn || at.t === null) { pinnedMs = null; showInstant(null, null); return; }
  pinnedMs = pinnedMs !== null && stepAt(drawn.score.axis, pinnedMs) === stepAt(drawn.score.axis, at.t) ? null : at.t;
  showInstant(pinnedMs, pinnedMs === null ? null : ev);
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

function chooseMode(next: TemporalMode) {
  if (next === mode) return;
  mode = next;
  pendingDrawCause = 'filter_or_period';
  try { localStorage.setItem(MODE_STORE, next); } catch {}
  if (parts) parts.scroll.scrollTop = 0;
  askDraw();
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

function drawPartitionScene(
  p: Parts,
  score: Score,
  focus: Project | undefined,
  lineages: Lineage[],
  facts: Facts,
  subjects: Map<number, string>,
  width: number,
  room: number,
) {
  const frame = frameOf(width);
  const texts = {
    now: tp('partition.now'),
    tick: (at: number, day: boolean) => (day ? formatShortDay(new Date(at)) : formatHourMinute(new Date(at))),
    alone: (n: number) => tp('partition.alone', { messages: tn('partition.messages', n, { n: formatInteger(n) }) }),
  };
  const rivers = focus ? null : paintRivers(score, frame, room, tintOf, texts);
  const tree = focus ? paintLineages(score, lineages, frame, room, tintOf(focus), texts) : null;
  const height = (rivers || tree)?.height || room;
  drawn = {
    mode: 'partition', score, frame, dialFrame: null,
    lanes: rivers?.lanes || [], rows: tree?.rows || [],
    dialRings: [], dialSessions: [], dialSessionMap: new Map(), dialOverflow: [], dialHiddenSessions: 0,
    lineages, messages: facts.messages, headOf: lineageIndex(facts.sessions).headOf, subjects, height,
  };
  for (const [k, v] of [['width', width], ['height', height], ['viewBox', `0 0 ${width} ${height}`]]) p.picture.setAttribute(String(k), String(v));
  p.stage.style.setProperty('height', `${height}px`);
  p.root.classList.toggle('narrow', frame.narrow);
  p.root.classList.remove('dial');
  p.layer.replaceChildren(...(rivers || tree)?.nodes || []);
  p.hoursLine.removeAttribute('hidden');
  p.hoursLine.setAttribute('width', String(width));
  p.hoursLine.replaceChildren(...(rivers || tree)?.hours || []);
}

function drawDialScene(
  p: Parts,
  score: Score,
  focus: Project | undefined,
  lineages: Lineage[],
  facts: Facts,
  subjects: Map<number, string>,
  width: number,
  room: number,
) {
  const dialFrame = dialFrameOf(width, room);
  const texts = {
    now: tp('partition.now'),
    tick: (at: number, day: boolean) => (day ? formatShortDay(new Date(at)) : formatHourMinute(new Date(at))),
    projectName: nameOf,
    count: formatInteger,
    messagesUnit: (n: number) => tn('net.msg', n),
    messagesCount: (n: number, compact: boolean) => (compact
      ? tp('partition.dial_msg_short', { n: formatInteger(n) })
      : tn('partition.messages', n, { n: formatInteger(n) })),
    sessionsCount: (n: number) => tn('partition.sessions', n),
    bridgesShort: (n: number) => tn('partition.dial_bridges', n),
    back: tp('partition.dial_back'),
    backShort: tp('partition.dial_back_short'),
  };
  const overview = focus ? null : paintDialOverview(score, dialFrame, tintOf, texts);
  const zoomed = focus ? paintDialFocus(score, focus, lineages, dialFrame, tintOf(focus), texts) : null;
  drawn = {
    mode: 'dial', score, frame: frameOf(width), dialFrame,
    lanes: [], rows: [],
    dialRings: overview?.rings || [],
    dialSessions: zoomed?.rings || [],
    dialSessionMap: zoomed?.ringBySessionId || new Map(),
    dialOverflow: overview?.overflow || [],
    dialHiddenSessions: zoomed?.hiddenSessions || 0,
    lineages, messages: facts.messages, headOf: lineageIndex(facts.sessions).headOf, subjects, height: dialFrame.svgHeight,
  };
  for (const [k, v] of [['width', dialFrame.svgWidth], ['height', dialFrame.svgHeight], ['viewBox', `0 0 ${dialFrame.svgWidth} ${dialFrame.svgHeight}`]]) {
    p.picture.setAttribute(String(k), String(v));
  }
  p.stage.style.removeProperty('height');
  p.root.classList.toggle('narrow', dialFrame.narrow);
  p.root.classList.add('dial');
  p.layer.replaceChildren(...(overview || zoomed)?.nodes || []);
  p.hoursLine.setAttribute('hidden', '');
  p.hoursLine.replaceChildren();
}

function draw(p: Parts) {
  const width = p.scroll.clientWidth, room = p.scroll.clientHeight;
  if (!width || !room) return;
  const t0 = redrawNowMs();
  const { facts, subjects, state } = reader.facts(hours, shownWindow);
  const axis = axisOf(hours, now()), score = scoreOf(facts, axis);
  if (project !== null && score.projects.length && !score.projects.some((x) => x.key === project)) project = null;
  const focus = score.projects.find((x) => x.key === project);
  const { rows: lineages, still } = focus ? lineagesOf(facts, axis, focus.key) : { rows: [], still: 0 };
  if (mode === 'dial') drawDialScene(p, score, focus, lineages, facts, subjects, width, room);
  else drawPartitionScene(p, score, focus, lineages, facts, subjects, width, room);
  const active = drawn as Drawn;
  drawNames(p, active, focus);
  drawControls(p, score, state);
  drawFoot(p, score, focus, still, active);
  showInstant(pinnedMs, null);
  const drawCause = pendingDrawCause ?? undefined;
  pendingDrawCause = null;
  recordNetworkRedraw({
    step: 'scene_reinit',
    cause: drawCause,
    view: 'partition',
    moved: 0,
    nodes: active.mode === 'dial' ? active.dialRings.length + active.dialSessions.length : active.lanes.length + active.rows.length,
    durationMs: redrawNowMs() - t0,
  });
}

function nameLinesOf(d: Drawn, focus: Project | undefined) {
  if (d.mode === 'dial') {
    if (focus) {
      const tint = tintOf(focus);
      return d.lineages.map((l) => ({
        id: `s#${l.sessionId}`, y: 0, indent: Math.min(l.depth, 3) * 10, text: l.label, facts: '', tint,
        title: tp('partition.open_session', { session: l.label }), open: () => getSceneCtx().openOvSessionSheet(l.sessionId),
      }));
    }
    return d.dialRings.map((ring) => {
      const x = d.score.projects.find((y) => y.key === ring.key) as Project;
      return {
        id: `p${ring.key}`, y: 0, indent: 0, text: nameOf(ring.key), facts: factsOf(x), tint: tintOf(x),
        title: tp('partition.open_project', { project: nameOf(ring.key), facts: factsOf(x) }), open: () => chooseProject(ring.key),
      };
    });
  }
  if (d.rows.length) {
    return d.rows.map((r, i) => ({
      id: `s#${d.lineages[i].sessionId}`, y: r.nameY, indent: r.indent, text: d.lineages[i].label, facts: '', tint: '',
      title: tp('partition.open_session', { session: d.lineages[i].label }), open: () => getSceneCtx().openOvSessionSheet(d.lineages[i].sessionId),
    }));
  }
  return d.lanes.map((l) => {
    const x = d.score.projects.find((y) => y.key === l.key) as Project;
    return {
      id: `p${l.key}`, y: l.nameY, indent: 0, text: nameOf(l.key), facts: factsOf(x), tint: '',
      title: tp('partition.open_project', { project: nameOf(l.key), facts: factsOf(x) }), open: () => chooseProject(l.key),
    };
  });
}

function drawNames(p: Parts, d: Drawn, focus: Project | undefined) {
  const known = new Map([...p.names.children].map((el) => [(el as HTMLElement).dataset.name, el as HTMLElement]));
  const lines = nameLinesOf(d, focus);
  const els = lines.map((line) => {
    const el = known.get(line.id) || h('button', { type: 'button', class: 'pt-name', dataset: { name: line.id } }, h('b'), h('span')) as HTMLElement;
    known.delete(line.id);
    el.onclick = line.open;
    el.onpointerenter = d.mode === 'dial' ? () => setDialHighlight(p, line.id) : null;
    el.onpointerleave = d.mode === 'dial' ? () => setDialHighlight(p, null) : null;
    el.title = line.title;
    el.setAttribute('aria-label', line.title);
    el.children[0].textContent = line.text;
    el.children[1].textContent = line.facts;
    if (d.mode === 'dial') {
      el.style.removeProperty('top');
      el.style.removeProperty('left');
      el.style.removeProperty('width');
      el.style.setProperty('--river', line.tint);
      el.style.setProperty('--indent', `${line.indent}px`);
    } else {
      el.style.removeProperty('--river');
      el.style.removeProperty('--indent');
      el.style.setProperty('top', `${line.y}px`);
      el.style.setProperty('left', `${line.indent}px`);
      el.style.setProperty('width', `${(d.frame.narrow ? d.frame.right : d.frame.left - 12) - line.indent}px`);
    }
    if (!el.parentNode) p.names.appendChild(el);
    return el;
  });
  for (const el of known.values()) el.remove();
  els.forEach((el, i) => { if (p.names.children[i] !== el) p.names.insertBefore(el, p.names.children[i] || null); });
  if (d.mode === 'dial' && d.dialFrame && !d.dialFrame.narrow) {
    p.names.style.setProperty('max-height', `${d.dialFrame.svgHeight}px`);
  } else {
    p.names.style.removeProperty('max-height');
  }
  p.names.dataset.humans = tp('partition.humans');
}

function setDialHighlight(p: Parts, id: string | null) {
  for (const el of p.names.children) {
    (el as HTMLElement).classList.toggle('hl', id !== null && (el as HTMLElement).dataset.name === id);
  }
  for (const el of p.layer.querySelectorAll('.dl-ring, .dl-lineage')) {
    const match = id !== null && (
      (el.classList.contains('dl-ring') && `p${el.getAttribute('data-key')}` === id)
      || (el.classList.contains('dl-lineage') && `s#${el.getAttribute('data-session-id')}` === id)
    );
    el.classList.toggle('hl', match);
  }
}

function drawControls(p: Parts, score: Score, state: 'loading' | 'ready' | 'failed') {
  p.root.setAttribute('aria-label', tp(mode === 'dial' ? 'partition.dial_aria' : 'partition.aria'));
  p.windows.setAttribute('aria-label', tp('partition.window_aria'));
  for (const b of p.windows.children) {
    const n = Number((b as HTMLElement).dataset.hours);
    b.textContent = n === 6 ? tp('partition.window_6') : n === 24 ? tp('partition.window_24') : tp('partition.window_168');
    b.classList.toggle('on', n === hours);
    b.setAttribute('aria-pressed', String(n === hours));
  }
  p.modes.setAttribute('aria-label', tp('partition.mode_aria'));
  for (const b of p.modes.children) {
    const m = (b as HTMLElement).dataset.mode;
    b.textContent = m === 'dial' ? tp('partition.mode_dial') : tp('partition.mode_partition');
    b.classList.toggle('on', m === mode);
    b.setAttribute('aria-pressed', String(m === mode));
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

function drawFoot(p: Parts, score: Score, focus: Project | undefined, still: number, d: Drawn) {
  const idle = focus ? [] : [...(d.mode === 'dial' ? d.dialOverflow : []), ...score.projects.filter((x) => !x.active)];
  const sig = JSON.stringify([idle.map((x) => [x.key, x.messages]), tp('partition.idle', { n: idle.length })]);
  if (p.idle.dataset.sig !== sig) {
    p.idle.dataset.sig = sig;
    appendAll(clear(p.idle), idle.length ? [h('span', { class: 'pt-idle-title', text: tp('partition.idle', { n: idle.length }) }),
      ...idle.map((x) => h('button', { type: 'button', class: 'pt-idle-project', title: tp('partition.open_project', { project: nameOf(x.key), facts: factsOf(x) }),
        onclick: () => chooseProject(x.key) }, nameOf(x.key), h('span', { text: formatInteger(x.messages) })))] : []);
  }
  p.idle.hidden = !idle.length;
  const legendKey = d.mode === 'dial'
    ? (focus ? 'partition.dial_legend_project' : 'partition.dial_legend')
    : (focus ? 'partition.legend_project' : 'partition.legend');
  const legend = [tp(legendKey),
    !focus && score.bridges.length > BRIDGES_DRAWN ? tp('partition.bridges_shown', { n: BRIDGES_DRAWN, total: score.bridges.length }) : '',
    d.mode === 'dial' && d.dialHiddenSessions ? tn('partition.dial_more', d.dialHiddenSessions) : '',
    still ? tn('partition.still', still) : '',
    score.totals.unplaced ? tn('partition.unplaced', score.totals.unplaced) : ''].filter(Boolean).join(' · ');
  if (p.legend.textContent !== legend) p.legend.textContent = legend;
}

function placeOf(ev: MouseEvent) {
  if (drawn?.mode === 'dial' && drawn.dialFrame) {
    const box = parts!.picture.getBoundingClientRect();
    const x = ev.clientX - box.left, y = ev.clientY - box.top;
    return { x, y, t: dialTimeAt(drawn.score.axis, drawn.dialFrame, x, y) };
  }
  const box = parts!.stage.getBoundingClientRect();
  const x = ev.clientX - box.left, y = ev.clientY - box.top;
  return { x, y, t: drawn ? timeAt(drawn.score.axis, drawn.frame, x) : null };
}

function pointAt(ev: MouseEvent) {
  const at = placeOf(ev);
  if (drawn?.mode === 'dial' && drawn.dialFrame) {
    const proj = drawn.dialRings.length ? dialProjectAt(drawn.dialRings, drawn.dialFrame, at.x, at.y) : null;
    const sess = drawn.dialSessions.length ? dialSessionAt(drawn.dialSessions, drawn.score.axis, drawn.dialFrame, at.x, at.y) : null;
    setDialHighlight(parts!, proj ? `p${proj.key}` : sess ? `s#${sess.sessionId}` : null);
  }
  showInstant(at.t ?? pinnedMs, at.t === null ? null : ev);
}

function hoveredLine(d: Drawn, step: number, x: number, y: number): { name: string; value: number } | null {
  if (d.mode === 'dial' && d.dialFrame) {
    const projRing = d.dialRings.length ? dialProjectAt(d.dialRings, d.dialFrame, x, y) : null;
    if (projRing) {
      const flowing = d.score.projects.find((q) => q.key === projRing.key);
      return flowing ? { name: nameOf(flowing.key), value: flowing.value[step] } : null;
    }
    const sessRing = d.dialSessions.length ? dialSessionAt(d.dialSessions, d.score.axis, d.dialFrame, x, y) : null;
    if (sessRing) {
      const lineage = d.lineages.find((q) => q.sessionId === sessRing.sessionId);
      return lineage ? { name: lineage.label, value: lineage.value[step] } : null;
    }
    return null;
  }
  const lane = lineAt(d.lanes, y), row = lineAt(d.rows, y);
  const flowing = lane && d.score.projects.find((q) => q.key === lane.key);
  const lineage = row && d.lineages.find((q) => q.id === row.id);
  return flowing ? { name: nameOf(flowing.key), value: flowing.value[step] } : lineage ? { name: lineage.label, value: lineage.value[step] } : null;
}

// ev: the pointer that asks for the details, if any.
function showInstant(t: number | null, ev: MouseEvent | null) {
  if (!parts || !drawn) return;
  const { score, frame, rows } = drawn, { axis } = score, step = t === null ? -1 : stepAt(axis, t);
  if (t === null || step < 0) { parts.cursor.replaceChildren(); parts.tip.hidden = true; return; }
  const shownIds = new Set(drawn.lineages.map((l) => l.id));
  const exchanges = drawn.lineages.length ? exchangesAt(drawn.messages, axis, t, drawn.headOf, shownIds) : [];
  if (drawn.mode === 'dial' && drawn.dialFrame) {
    parts.cursor.replaceChildren(...paintDialCursor(axis, drawn.dialFrame, t, exchanges, drawn.lineages, drawn.dialSessionMap));
  } else {
    const x = xOf(axis, frame, t);
    parts.cursor.replaceChildren(svg('line', { class: 'pt-cursor-line', x1: x, x2: x, y1: 16, y2: drawn.height }),
      ...paintArches(exchanges, rows, x, frame));
  }
  if (!ev) { parts.tip.hidden = true; return; }
  const from = axis.startMs + step * axis.stepMs, at = placeOf(ev);
  const when = `${(hours > 24 ? formatShortDayTime : formatHourMinute)(new Date(from))} – ${formatHourMinute(new Date(Math.min(from + axis.stepMs, axis.nowMs)))}`;
  const human = score.pulses.find((q) => q.step === step)?.count || 0;
  const line = hoveredLine(drawn, step, at.x, at.y);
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
  const left = x + 16 + wide + 8 > box.width ? x - 16 - wide : x + 16;
  p.tip.style.setProperty('left', `${Math.max(8, Math.min(left, box.width - wide - 8))}px`);
  p.tip.style.setProperty('top', `${Math.max(8, Math.min(y + 14, box.height - tall - 8))}px`);
}

addEventListener('odea:theme', () => { if (parts) { forgetPalette(); askDraw(); } });
addEventListener('odea:lang', () => { if (parts) askDraw(); });
