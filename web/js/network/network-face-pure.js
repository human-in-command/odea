// @ts-check
/*
 * Odea v2 — network-face-pure.js: what the face view of the forest shows of a project: a column
 * per chain of sessions, as thick as its context, lit while it works at the instant looked at;
 * a veil per message; the threads open at that instant.
 *
 * Pure logic: neither DOM nor network.
 */

import { crownPlaces } from './network-forest-places-pure.js';

const HALF_MS = 30 * 60 * 1000, HOUR = 60 * 60 * 1000;
/** How far back the view goes. */
export const REACH_MS = 8 * HOUR;
/** How low the instant looked at may stand, as a share of the height: what is older still has
 * room under it. */
export const AT_LOWEST = 0.74;
/** How far down the view goes: the whole period, and an hour under the instant looked at. */
export const reachOf = (/** @type {number} */ at, /** @type {number} */ now) =>
  Math.max(REACH_MS, Math.ceil((now - at + HOUR) / (10 * 60000)) * 10 * 60000);

/**
 * Where a depth stands once the instant looked at is kept in sight: above it and under it are
 * each spread evenly, the present and the far end stay put. The shader does the same.
 *
 * @param {number} depth 0 now, 1 at the far end @param {number} at the depth of the instant looked at
 */
export function inSight(depth, at) {
  const to = Math.min(at, AT_LOWEST);
  if (depth <= at) return at > 0 ? depth * to / at : depth;
  return to + (depth - at) * (1 - to) / Math.max(1e-4, 1 - at);
}

/** A column is as thick as its context: one at most `LOW` tokens, five times that from `HIGH`. */
const LOW = 40000, HIGH = 270000, THIN = 3.8;
/** The ground of a project, in scene units, and how much the view flattens its depth. */
export const GROUND = 800;
const ACROSS = 1, DEEP = 1;
/** The most talkative stand apart, for their veils not to meet in one knot. */
const LOUD = 10;
/** A thread is open on the slice when it spoke this long before the instant looked at. */
const SPOKE_MS = HOUR;
/** Ended this long before the instant looked at: nearly gone. */
const GONE_MS = HOUR;

/**
 * @typedef {{id: string, repo: string, codes: string[], code: string, name: string, born: number,
 *   end: number, launcher: string|null, busy: boolean, work: (number|null)[],
 *   context: (number|null)[], fine?: [number, number][]}} Column `end` is Infinity while it lives;
 *   `fine` the context measured every few minutes, oldest first, as `[instant, tokens]`
 * @typedef {{id: number, thread: number, code: string|null, readers?: string[]|null,
 *   at: number, human?: boolean, sentAt?: number}} Message
 * @typedef {{id: string, from: string|null, to: string, at: number, message: number, count: number}} Veil
 *   `from` null: from the human; `from` and `to` are column ids
 */

/** One column per chain of sessions. @param {any[]} sessions the overview's @returns {Column[]} */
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
    // the last of the chain says who it is and what it did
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
 * Gives each column the finer measures of its sessions, when the history carries them.
 *
 * @param {Column[]} columns @param {Map<string, Map<number, number>>} contexts by session code
 */
export function withContext(columns, contexts) {
  for (const c of columns) {
    const points = c.codes.flatMap((code) => [...contexts.get(code) || []]);
    if (points.length) c.fine = points.sort((a, b) => a[0] - b[0]);
  }
  return columns;
}

/** The column of each session code. @param {Column[]} columns */
export const byCode = (columns) => new Map(columns.flatMap((c) => c.codes.map((code) => /** @type {[string, Column]} */ ([code, c]))));

/** The place of an instant in a series of half hours ending with the one of `now`. */
const slot = (/** @type {number} */ length, /** @type {number} */ ms, /** @type {number} */ now) =>
  length - 1 - (Math.floor(now / HALF_MS) - Math.floor(ms / HALF_MS));

/** The last context known at an instant, in tokens. @param {Column} c @param {number} ms @param {number} now */
export function contextAt(c, ms, now) {
  // before the first measure held, the half hours tell
  if (c.fine && c.fine[0][0] <= ms) {
    let low = 0, high = c.fine.length - 1;
    while (low < high) {
      const mid = (low + high + 1) >> 1;
      if (c.fine[mid][0] <= ms) low = mid; else high = mid - 1;
    }
    // a measure older than a half hour may stand before a hole in what was read
    if (ms - c.fine[low][0] <= HALF_MS) return c.fine[low][1];
  }
  if (c.context.length === 1) return c.context[0] || 0;
  for (let i = Math.min(c.context.length - 1, slot(c.context.length, ms, now)); i >= 0; i--) {
    const v = c.context[i];
    if (v !== null && v !== undefined) return v;
  }
  return 0;
}

/** The radius of a column holding this many tokens. */
export const radiusOf = (/** @type {number} */ tokens) =>
  THIN * (1 + 4 * Math.max(0, Math.min(1, (tokens - LOW) / (HIGH - LOW))));

/** Whether a column works at the instant looked at. @param {Column} c @param {number} at @param {number} now */
export function worksAt(c, at, now) {
  if (c.born > at || c.end <= at) return false;
  if (now - at < 60000) return c.busy;
  return (c.work[slot(c.work.length, at, now)] || 0) > 120;
}

/** What is left of one that ended well before the instant looked at. */
export const presence = (/** @type {Column} */ c, /** @type {number} */ at) => (c.end < at - GONE_MS ? 0.05 : 1);

/** Whether a column ended too long ago to be part of the shape of the present. */
export const gone = (/** @type {Column} */ c, /** @type {number} */ now) => c.end < now - GONE_MS;

/**
 * The columns of a project that show on the period looked at.
 *
 * @param {Column[]} columns @param {string} repo @param {number} now
 * @param {number} [reach] how far down the view goes (`reachOf`)
 */
export const shownOfProject = (columns, repo, now, reach = REACH_MS) =>
  columns.filter((c) => c.repo === repo && c.born < now && c.end > now - reach);

/**
 * The columns that make the shape of a project: those of the present, else those of its period,
 * else all of them. Never a matter of the instant looked at, so that no column moves while one
 * goes through time.
 *
 * @param {Column[]} columns @param {string} repo @param {number} now
 */
export function shapeOf(columns, repo, now) {
  const all = columns.filter((c) => c.repo === repo && c.born < now), present = all.filter((c) => !gone(c, now));
  if (present.length) return present;
  const period = shownOfProject(all, repo, now);
  return period.length ? period : all;
}

/**
 * Where the columns of a project stand: the crowns of those each launched, spread across the
 * screen, the most talkative on a wide arc. Those long ended stand apart, behind, out of the
 * shape of the others.
 *
 * @param {Column[]} columns of one project @param {Map<number, string[]>} members by thread, column ids
 * @param {Map<string, number>} said messages by column id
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

/**
 * The places of those long ended, on a wide, shallow arc far behind: the latest ended first,
 * so that looking further back only adds places after those already taken.
 *
 * @param {Column[]} columns
 * @returns {Map<string, {x: number, z: number}>}
 */
export function behindPlaces(columns) {
  return new Map([...columns].sort((a, b) => b.end - a.end || (a.id < b.id ? -1 : 1)).map((c, i) => {
    const q = ((i * 0.618) % 1) * 2 - 1;
    return [c.id, { x: q * GROUND * 1.2, z: -GROUND * (1.2 + 0.5 * ((i * 0.382) % 1)) }];
  }));
}

/** The places of those that make the shape. */
function seated(/** @type {Column[]} */ columns, /** @type {Map<number, string[]>} */ members,
  /** @type {Map<string, number>} */ said) {
  const nets = [...members].map(([thread, ends]) => ({ id: String(thread), ends }));
  const at = crownPlaces(columns.map((c) => ({ id: c.id, code: c.codes[0], launcher: c.launcher, started: c.born, repo: c.repo })),
    [{ repo: columns[0]?.repo || '', x: 0, z: 0, R: GROUND }], nets);
  // a launcher is named by any code of its chain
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
 * Who speaks on each thread (column ids) and how much each column said.
 *
 * @param {any[]} threads the overview's @param {Iterable<Message>} messages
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

/** The one named the most, among ids. */
const most = (/** @type {Map<string, number>} */ tally) => [...tally].sort((a, b) => b[1] - a[1])[0]?.[0];

/**
 * One link per discussion and half hour: from who spoke the most to who was spoken to the most;
 * what the human said there stands as its own link, from them.
 *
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
 * The threads open at the instant looked at, with their columns and whether the human spoke.
 *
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
 * The column, those that launched it and all it launched.
 *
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

/*
 * The view of the forest: a zoom and a slide. The wheel and a pinch zoom toward the point under
 * the pointer; one finger or a drag slides the view, once it is zoomed in. Neither moves the
 * instant looked at.
 */

/** How near the view may come, and how far it goes: the distance at opening is the farthest. */
export const ZOOM_NEAR = 0.3, ZOOM_FAR = 1;
/** Half the height the camera sees, per unit of distance: the field of view is 36 degrees. */
export const HALF_VIEW = Math.tan(18 * Math.PI / 180);

/**
 * @typedef {{zoom: number, x: number, y: number}} View the distance as a share of the one at
 *   opening, and where the middle of the view stands from where it opens, in scene units
 * @typedef {{distance: number, aspect: number, height: number, halfWidth: number, lookY: number}} Frame
 *   the distance at opening, the width over the height of the view, the height of the forest,
 *   how far the forest reaches to each side of its middle, and the height the middle stands at
 *   when the view opens
 */

/** The half sizes of the view at a zoom, in scene units at the depth of its middle. */
const halfSize = (/** @type {number} */ zoom, /** @type {Frame} */ frame) => {
  const high = frame.distance * zoom * HALF_VIEW;
  return { high, wide: high * frame.aspect };
};

/**
 * Keeps a view where the forest stays on screen: the edges of the view do not go past the edges
 * of the forest, unless the opening already did; when the whole height fits, it does not slide
 * up or down; back at the opening distance, it stands where it opened.
 *
 * @param {View} view @param {Frame} frame
 * @returns {View}
 */
function kept(view, frame) {
  if (view.zoom >= ZOOM_FAR) return { zoom: ZOOM_FAR, x: 0, y: 0 };
  const { high, wide } = halfSize(view.zoom, frame);
  const across = Math.max(0, frame.halfWidth - wide);
  const fits = 2 * high >= frame.height;
  const low = fits ? 0 : Math.min(0, high - frame.lookY), top = fits ? 0 : Math.max(0, frame.height - high - frame.lookY);
  return { zoom: view.zoom, x: Math.max(-across, Math.min(across, view.x)), y: Math.max(low, Math.min(top, view.y)) };
}

/**
 * The view after a zoom by `factor` (below 1 comes nearer), holding the point under the pointer
 * in place as far as the limits allow.
 *
 * @param {View} view @param {number} factor the new distance as a share of the current one
 * @param {{x: number, y: number}} pointer where the pointer stands, from -1 to 1 from the middle of
 *   the view, up positive
 * @param {Frame} frame
 * @returns {View}
 */
export function zoomed(view, factor, pointer, frame) {
  const zoom = Math.max(ZOOM_NEAR, Math.min(ZOOM_FAR, view.zoom * factor));
  // the point under the pointer is at the depth of the middle: the middle moves toward it by the change of distance
  const shift = frame.distance * HALF_VIEW * (view.zoom - zoom);
  return kept({ zoom, x: view.x + shift * pointer.x * frame.aspect, y: view.y + shift * pointer.y }, frame);
}

/**
 * The view after a drag of `dx` and `dy` pixels: the forest follows the pointer, so a drag down
 * brings what is above into sight.
 *
 * @param {View} view @param {{dx: number, dy: number, height: number}} drag the pixels, and the height
 *   of the view in pixels
 * @param {Frame} frame
 * @returns {View}
 */
export function slid(view, drag, frame) {
  const unit = 2 * halfSize(view.zoom, frame).high / Math.max(1, drag.height);
  return kept({ zoom: view.zoom, x: view.x - drag.dx * unit, y: view.y + drag.dy * unit }, frame);
}
