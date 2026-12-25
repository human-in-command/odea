// @ts-check

import { crownPlaces } from './network-forest-places-pure.js';

const HALF_MS = 30 * 60 * 1000, HOUR = 60 * 60 * 1000;
export const REACH_MS = 8 * HOUR;
// Leave room below the looked-at instant so older history remains visible.
export const AT_LOWEST = 0.74;
export const reachOf = (/** @type {number} */ at, /** @type {number} */ now) =>
  Math.max(REACH_MS, Math.ceil((now - at + HOUR) / (10 * 60000)) * 10 * 60000);

// Match shader depth remapping while keeping present and far end fixed.
/**
 * @param {number} depth @param {number} at
 */
export function inSight(depth, at) {
  const to = Math.min(at, AT_LOWEST);
  if (depth <= at) return at > 0 ? depth * to / at : depth;
  return to + (depth - at) * (1 - to) / Math.max(1e-4, 1 - at);
}

const LOW = 40000, HIGH = 270000, THIN = 3.8;
export const GROUND = 800;
const ACROSS = 1, DEEP = 1;
// Spread loudest columns on an arc so their message veils do not tangle.
const LOUD = 10;
const SPOKE_MS = HOUR;
const GONE_MS = HOUR;

/**
 * @typedef {{id: string, repo: string, codes: string[], code: string, name: string, born: number,
 *   end: number, launcher: string|null, busy: boolean, work: (number|null)[],
 *   context: (number|null)[], fine?: [number, number][]}} Column `end` is Infinity while it lives;
 * @typedef {{id: number, thread: number, code: string|null, readers?: string[]|null,
 *   at: number, human?: boolean, sentAt?: number}} Message
 * @typedef {{id: string, from: string|null, to: string, at: number, message: number, count: number}} Veil
 */

/** Columns by chain. @param {any[]} sessions @returns {Column[]} */
export function columnsOf(sessions) {
  /** @type {Map<string, Column>} */ const out = new Map();
  const ordered = [...sessions].sort((a, b) => Date.parse(a.started_at || '') - Date.parse(b.started_at || ''));
  for (const s of ordered) {
    const id = String(s.chain || s.code), ended = s.state === 'ended' && s.ended_at ? Date.parse(s.ended_at) : Infinity;
    let c = out.get(id);
    if (!c) {
      out.set(id, c = { id, repo: s.repo || '', codes: [], code: s.code, name: '', born: Date.parse(s.started_at),
        end: ended, launcher: null, busy: false, work: [], context: [] });
    } else c.end = Math.max(c.end, ended);
    c.codes.push(s.code, ...(s.handoff_codes || []));
    // Latest session in a chain sets its display name and active code.
    c.code = s.code;
    c.name = s.role || s.name || c.name;
    c.busy = c.busy || s.state === 'busy';
    c.launcher = c.launcher || s.launcher_code || s.live_launcher_code || null;
    if (s.work_half_hours?.length) c.work = s.work_half_hours;
    if (s.context_half_hours?.length) c.context = s.context_half_hours;
    else if (!c.context.length && s.metrics?.context_used) c.context = [s.metrics.context_used];
  }
  return [...out.values()];
}

/**
 * @param {Column[]} columns @param {Map<string, Map<number, number>>} contexts
 */
export function withContext(columns, contexts) {
  for (const c of columns) {
    const points = c.codes.flatMap((code) => [...contexts.get(code) || []]);
    if (points.length) c.fine = points.sort((a, b) => a[0] - b[0]);
  }
  return columns;
}

/** Code map. @param {Column[]} columns */
export const byCode = (columns) => new Map(columns.flatMap((c) => c.codes.map((code) => /** @type {[string, Column]} */ ([code, c]))));

const slot = (/** @type {number} */ length, /** @type {number} */ ms, /** @type {number} */ now) =>
  length - 1 - (Math.floor(now / HALF_MS) - Math.floor(ms / HALF_MS));

/** Context tokens. @param {Column} c @param {number} ms @param {number} now */
export function contextAt(c, ms, now) {
  if (c.fine && c.fine[0][0] <= ms) {
    let low = 0, high = c.fine.length - 1;
    while (low < high) {
      const mid = (low + high + 1) >> 1;
      if (c.fine[mid][0] <= ms) low = mid; else high = mid - 1;
    }
    // Ignore stale fine measure across a gap older than one half-hour.
    if (ms - c.fine[low][0] <= HALF_MS) return c.fine[low][1];
  }
  if (c.context.length === 1) return c.context[0] || 0;
  for (let i = Math.min(c.context.length - 1, slot(c.context.length, ms, now)); i >= 0; i--) {
    const v = c.context[i];
    if (v !== null && v !== undefined) return v;
  }
  return 0;
}

export const radiusOf = (/** @type {number} */ tokens) =>
  THIN * (1 + 4 * Math.max(0, Math.min(1, (tokens - LOW) / (HIGH - LOW))));

/** Active check. @param {Column} c @param {number} at @param {number} now */
export function worksAt(c, at, now) {
  if (c.born > at || c.end <= at) return false;
  if (now - at < 60000) return c.busy;
  return (c.work[slot(c.work.length, at, now)] || 0) > 120;
}

export const presence = (/** @type {Column} */ c, /** @type {number} */ at) => (c.end < at - GONE_MS ? 0.05 : 1);

export const gone = (/** @type {Column} */ c, /** @type {number} */ now) => c.end < now - GONE_MS;

/**
 * @param {Column[]} columns @param {string} repo @param {number} now
 * @param {number} [reach]
 */
export const shownOfProject = (columns, repo, now, reach = REACH_MS) =>
  columns.filter((c) => c.repo === repo && c.born < now && c.end > now - reach);

// Independent of looked-at instant so columns never jump while scrubbing time.
/**
 * @param {Column[]} columns @param {string} repo @param {number} now
 */
export function shapeOf(columns, repo, now) {
  const all = columns.filter((c) => c.repo === repo && c.born < now), present = all.filter((c) => !gone(c, now));
  if (present.length) return present;
  const period = shownOfProject(all, repo, now);
  return period.length ? period : all;
}

/**
 * @param {Column[]} columns @param {Map<number, string[]>} members
 * @param {Map<string, number>} said
 * @param {number} [now]
 * @returns {Map<string, {x: number, z: number}>}
 */
export function facePlaces(columns, members, said, now = 0) {
  const core = columns.filter((c) => !gone(c, now));
  const out = seated(core.length ? core : columns, members, said);
  if (!core.length) return out;
  if (core.length < columns.length) for (const [id, q] of behindPlaces(columns.filter((c) => gone(c, now)))) out.set(id, q);
  return out;
}

// Ordered latest-ended first so extending lookback only appends behind.
/**
 * @param {Column[]} columns
 * @returns {Map<string, {x: number, z: number}>}
 */
export function behindPlaces(columns) {
  return new Map([...columns].sort((a, b) => b.end - a.end || (a.id < b.id ? -1 : 1)).map((c, i) => {
    const q = ((i * 0.618) % 1) * 2 - 1;
    return [c.id, { x: q * GROUND * 1.2, z: -GROUND * (1.2 + 0.5 * ((i * 0.382) % 1)) }];
  }));
}

function seated(/** @type {Column[]} */ columns, /** @type {Map<number, string[]>} */ members,
  /** @type {Map<string, number>} */ said) {
  const nets = [...members].map(([thread, ends]) => ({ id: String(thread), ends }));
  const at = crownPlaces(columns.map((c) => ({ id: c.id, code: c.codes[0], launcher: c.launcher, started: c.born, repo: c.repo })),
    [{ repo: columns[0]?.repo || '', x: 0, z: 0, R: GROUND }], nets);
  const out = new Map(columns.map((c) => {
    const p = at.get(c.id) || { x: 0, z: 0 };
    return [c.id, { x: p.x * ACROSS, z: p.z * DEEP }];
  }));
  const loud = columns.filter((c) => (said.get(c.id) || 0) > 0)
    .sort((a, b) => (said.get(b.id) || 0) - (said.get(a.id) || 0)).slice(0, LOUD);
  loud.forEach((c, i) => {
    const q = (i % 2 ? -1 : 1) * (Math.floor(i / 2) + 0.6) / 5.6;
    out.set(c.id, { x: q * GROUND * 1.1, z: (Math.cos(q * Math.PI) * -0.45 + 0.1) * GROUND * DEEP + (i % 4 < 2 ? 70 : -70) });
  });
  return out;
}

/**
 * @param {any[]} threads @param {Iterable<Message>} messages
 * @param {Map<string, Column>} codes
 */
export function talkOf(threads, messages, codes) {
  /** @type {Map<number, Set<string>>} */ const members = new Map();
  /** @type {Map<string, number>} */ const said = new Map();
  const join = (/** @type {number} */ thread, /** @type {string|null|undefined} */ code) => {
    const c = code ? codes.get(code) : null;
    if (c) members.set(thread, (members.get(thread) || new Set()).add(c.id));
    return c;
  };
  for (const t of threads) for (const s of t.sessions || []) join(t.id, s.code);
  for (const m of messages) {
    const c = join(m.thread, m.code);
    if (c) said.set(c.id, (said.get(c.id) || 0) + 1);
  }
  return { members: new Map([...members].map(([t, ids]) => [t, [...ids]])), said };
}

const most = (/** @type {Map<string, number>} */ tally) => [...tally].sort((a, b) => b[1] - a[1])[0]?.[0];

/**
 * @param {Iterable<Message>} messages @param {Map<string, Column>} codes
 * @param {Map<number, string[]>} members
 * @returns {Veil[]}
 */
export function veilsOf(messages, codes, members) {
  /** @type {Map<string, {at: number, message: number, count: number, human: boolean,
   *   from: Map<string, number>, to: Map<string, number>}>} */
  const groups = new Map();
  const count = (/** @type {Map<string, number>} */ tally, /** @type {string} */ id) => tally.set(id, (tally.get(id) || 0) + 1);
  for (const m of messages) {
    const from = m.code ? codes.get(m.code)?.id : undefined;
    if (!from && !m.human) continue;
    const key = `${m.thread}:${Math.floor(m.at / HALF_MS)}:${from ? 0 : 1}`;
    let g = groups.get(key);
    if (!g) groups.set(key, g = { at: 0, message: 0, count: 0, human: !from, from: new Map(), to: new Map() });
    if (m.at >= g.at) { g.at = m.at; g.message = m.id; }
    g.count += 1;
    if (from) count(g.from, from);
    const readers = m.readers?.length ? m.readers.map((r) => codes.get(r)?.id) : members.get(m.thread) || [];
    for (const id of readers) if (id && id !== from) count(g.to, id);
  }
  /** @type {Veil[]} */ const out = [];
  for (const [key, g] of groups) {
    const from = g.human ? null : most(g.from) || null;
    if (from) g.to.delete(from);
    const to = most(g.to);
    if (to) out.push({ id: key, from, to, at: g.at, message: g.message, count: g.count });
  }
  return out;
}

/**
 * @param {Map<number, string[]>} members @param {Map<number, {opened: number, closed: number}>} opened
 * @param {Iterable<Message>} messages @param {number} at
 */
export function sliceOf(members, opened, messages, at) {
  /** @type {Map<number, {spoke: boolean, human: boolean}>} */ const heard = new Map();
  for (const m of messages) {
    if (m.at > at || at - m.at > SPOKE_MS) continue;
    const h = heard.get(m.thread) || { spoke: true, human: false };
    h.human = h.human || !!m.human;
    heard.set(m.thread, h);
  }
  /** @type {{thread: number, ids: string[], human: boolean}[]} */ const out = [];
  for (const [thread, h] of heard) {
    const span = opened.get(thread), ids = members.get(thread) || [];
    if (span && (span.opened > at || span.closed <= at)) continue;
    if (ids.length > 1 || (h.human && ids.length)) out.push({ thread, ids, human: h.human });
  }
  return out;
}

/**
 * @param {Column[]} columns @param {Map<string, Column>} codes @param {string} id
 */
export function lineageOf(columns, codes, id) {
  const up = new Map(columns.map((c) => [c.id, c.launcher ? codes.get(c.launcher)?.id : undefined]));
  const out = new Set([id]);
  for (let p = up.get(id); p && !out.has(p); p = up.get(p)) out.add(p);
  const down = new Set([id]);
  for (let grew = true; grew;) {
    grew = false;
    for (const [child, parent] of up) {
      if (parent && down.has(parent) && !down.has(child)) { down.add(child); out.add(child); grew = true; }
    }
  }
  return out;
}

export const ZOOM_NEAR = 0.3, ZOOM_FAR = 1;
export const HALF_VIEW = Math.tan(18 * Math.PI / 180);

/**
 * @typedef {{zoom: number, x: number, y: number}} View
 * @typedef {{distance: number, aspect: number, height: number, halfWidth: number, lookY: number}} Frame
 */

const halfSize = (/** @type {number} */ zoom, /** @type {Frame} */ frame) => {
  const high = frame.distance * zoom * HALF_VIEW;
  return { high, wide: high * frame.aspect };
};

/** Clamp center. @param {View} view @param {Frame} frame @returns {View} */
function kept(view, frame) {
  if (view.zoom >= ZOOM_FAR) return { zoom: ZOOM_FAR, x: 0, y: 0 };
  const reach = ZOOM_FAR - view.zoom;
  const across = frame.halfWidth * reach, low = -frame.lookY * reach, top = (frame.height - frame.lookY) * reach;
  return { zoom: view.zoom, x: Math.max(-across, Math.min(across, view.x)), y: Math.max(low, Math.min(top, view.y)) };
}

/** Zoom at pointer. @param {View} view @param {number} factor @param {{x: number, y: number}} pointer @param {Frame} frame @returns {View} */
export function zoomed(view, factor, pointer, frame) {
  const zoom = Math.max(ZOOM_NEAR, Math.min(ZOOM_FAR, view.zoom * factor));
  const shift = frame.distance * HALF_VIEW * (view.zoom - zoom);
  return kept({ zoom, x: view.x + shift * pointer.x * frame.aspect, y: view.y + shift * pointer.y }, frame);
}

/** Pan view. @param {View} view @param {{dx: number, dy: number, height: number}} drag @param {Frame} frame @returns {View} */
export function slid(view, drag, frame) {
  const unit = 2 * halfSize(view.zoom, frame).high / Math.max(1, drag.height);
  // Suppress vertical pan when full height fits in viewport.
  const dy = 2 * halfSize(view.zoom, frame).high >= frame.height ? 0 : drag.dy;
  return kept({ zoom: view.zoom, x: view.x - drag.dx * unit, y: view.y + dy * unit }, frame);
}
