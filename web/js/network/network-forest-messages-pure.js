// @ts-check

import { UNIT } from './network-forest-camera-pure.js';

export const MINUTE_MS = 60000;
export const TALK_MIN = 35;
export const LEAVE_MIN = 180;
export const DOSE_REACH_MIN = 480;
export const DOSE_LOW = 20;
export const DOSE_HIGH = 140;
export const DOSE_STEP = 0.15;
export const DOSE_TAU_MS = 1500;
export const DOSE_CAP_MS = 60;
export const NODE_PULL = 0.65;
export const NODE_OFFSET = 34;
export const LIVE_LINK_MIN = 120;
export const WEB_SEGMENTS = 7;
export const HUMAN_POINT = Object.freeze({ x: 0, y: 420, z: -350 });

/**
 * @typedef {{ x: number, z: number }} Point2
 * @typedef {{ startMs: number, endMs: number }} Span
 * @typedef {{ thread: number, at: number, code: string | null, human: boolean, readers?: string[] }} Message
 * @typedef {{ thread: number, atMs: number, human: boolean, author: string | null, people: string[], humanPeople: string[], n: number, node: Point2 | null }} Curve
 * @typedef {{ y0Ms: number, y1Ms: number, node: Point2, people: string[], h: number, talkedMs: number }} Web
 */

/**
 * @param {number} thread
 * @returns {number} the angle at which a discussion's node is set off from the people who speak in it
 */
export function threadAngle(thread) {
  return thread * 2.4;
}

/**
 * @param {number} thread
 * @returns {number} the height of the arches of a discussion above the instant, in units
 */
export function archHeight(thread) {
  return 100 + ((thread * 37) % 80);
}

/**
 * @param {string[]} codes
 * @param {(code: string) => Span | undefined} spanOf
 * @param {number} atMs
 * @returns {string[]} the sessions alive at the instant, once each
 */
export function participantsAt(codes, spanOf, atMs) {
  /** @type {string[]} */
  const out = [];
  for (const code of codes) {
    const span = spanOf(code);
    if (span && span.startMs <= atMs && atMs < span.endMs && !out.includes(code)) out.push(code);
  }
  return out;
}

/**
 * @param {Message[]} messages
 * @param {(code: string) => Span | undefined} spanOf the life of each session
 * @param {(code: string) => string | null} rootOf the first session of the lineage of each session
 * @returns {Curve[]} the discussions as they were at each minute: who took part then, in time order, and who heard the human
 */
export function curvesOf(messages, spanOf, rootOf) {
  /** @type {Map<string, Curve>} */
  const groups = new Map();
  for (const m of messages) {
    const atMs = Math.floor(m.at / MINUTE_MS) * MINUTE_MS;
    const key = `${m.thread}|${atMs}`;
    const codes = [m.code, ...(m.readers || [])].filter((/** @type {string | null} */ c) => !!c);
    const alive = participantsAt(/** @type {string[]} */ (codes), spanOf, m.at);
    let group = groups.get(key);
    if (!group) {
      group = { thread: m.thread, atMs, human: false, author: null, people: [], humanPeople: [], n: 0, node: null };
      groups.set(key, group);
    }
    group.n += 1;
    if (m.human) group.human = true;
    const author = m.code && alive.includes(m.code) ? rootOf(m.code) : null;
    if (author && group.author === null) group.author = author;
    for (const code of alive) {
      const root = rootOf(code);
      if (root && !group.people.includes(root)) group.people.push(root);
    }
    if (m.human) {
      for (const code of participantsAt((m.readers || []), spanOf, m.at)) {
        const root = rootOf(code);
        if (root && !group.humanPeople.includes(root)) group.humanPeople.push(root);
      }
    }
  }
  return [...groups.values()].filter((g) => g.people.length > 0).sort((a, b) => a.atMs - b.atMs || a.thread - b.thread);
}

/**
 * @param {Curve[]} curves the curves of one discussion, in time order
 * @param {(root: string) => Point2 | undefined} placeOf the place of each lineage
 * @returns {Curve[]} the same curves, each with the node it is drawn at (null when no place is known)
 */
export function nodesOf(curves, placeOf) {
  /** @type {Point2 | null} */
  let prev = null;
  return curves.map((curve) => {
    /** @type {Point2[]} */
    const places = [];
    for (const root of curve.people) {
      const p = placeOf(root);
      if (p) places.push(p);
    }
    if (places.length === 0) return { ...curve, node: null };
    const cx = places.reduce((sum, p) => sum + p.x, 0) / places.length;
    const cz = places.reduce((sum, p) => sum + p.z, 0) / places.length;
    const an = threadAngle(curve.thread);
    const aim = { x: cx + Math.cos(an) * NODE_OFFSET, z: cz + Math.sin(an) * NODE_OFFSET };
    prev = prev ? { x: prev.x + (aim.x - prev.x) * NODE_PULL, z: prev.z + (aim.z - prev.z) * NODE_PULL } : aim;
    return { ...curve, node: prev };
  });
}

/**
 * @param {Iterable<Message>} messages
 * @returns {string} what the discussions draw from each message: its minute, author, readers and human mark
 */
export function messagesStamp(messages) {
  let out = '';
  for (const m of messages) out += `${m.thread}:${m.at}:${m.code ?? ''}:${m.human ? 1 : 0}:${(m.readers || []).join(',')};`;
  return out;
}

/**
 * @param {number} count the discussions that spoke in the eight hours before the instant
 * @returns {number} the strength the past is aimed at, from 1 (up to DOSE_LOW) to 0 (from DOSE_HIGH)
 */
export function dosageRaw(count) {
  const x = Math.log(Math.max(count, 1) / DOSE_LOW) / Math.log(DOSE_HIGH / DOSE_LOW);
  return 1 - Math.min(1, Math.max(0, x));
}

/**
 * @param {number | null} goal the strength aimed at so far, null before the first reading
 * @param {number} raw the strength just read
 * @returns {number} the strength aimed at now: it moves only by more than DOSE_STEP, or to 0 or 1
 */
export function dosageGoal(goal, raw) {
  if (goal === null || raw === 0 || raw === 1 || Math.abs(raw - goal) > DOSE_STEP) return raw;
  return goal;
}

/**
 * @param {number} value the strength shown
 * @param {number} goal the strength aimed at
 * @param {number} dtMs the time since the last image
 * @returns {number} the strength shown after the image: it joins the goal over about 1.5 seconds
 */
export function dosageStep(value, goal, dtMs) {
  const d = goal - value;
  if (d === 0) return value;
  if (Math.abs(d) < 0.004) return goal;
  return value + d * (1 - Math.exp(-Math.min(dtMs, DOSE_CAP_MS) / DOSE_TAU_MS));
}

/**
 * @param {Curve[]} curves
 * @param {number} atMs the instant looked at
 * @returns {number} the discussions that spoke in the eight hours up to the instant
 */
export function activeThreads(curves, atMs) {
  const from = atMs - DOSE_REACH_MIN * MINUTE_MS;
  const seen = new Set();
  for (const c of curves) if (c.atMs <= atMs && c.atMs > from) seen.add(c.thread);
  return seen.size;
}

/**
 * @param {number} talkedMs the last message of a discussion
 * @param {number} atMs
 * @returns {boolean} whether the discussion spoke within the minutes that make it stand out
 */
export function talkingAt(talkedMs, atMs) {
  return atMs >= talkedMs && atMs - talkedMs < TALK_MIN * MINUTE_MS;
}

/**
 * @param {number} lastMs the last message of a discussion
 * @param {number} atMs the instant looked at
 * @returns {boolean} whether the discussion is still on the canvas at the instant
 */
export function stillOn(lastMs, atMs) {
  return atMs < lastMs + LEAVE_MIN * MINUTE_MS;
}

/**
 * @param {number} atMs the instant of the link
 * @param {number} nowMs the instant looked at
 * @returns {boolean} whether a link of the human is live: within the last LIVE_LINK_MIN minutes before the instant
 */
export function liveLink(atMs, nowMs) {
  return atMs <= nowMs && nowMs - atMs <= LIVE_LINK_MIN * MINUTE_MS;
}

/**
 * @template {{ atMs: number }} T
 * @param {T[]} links the links of the human, all kept in the model
 * @param {number} atMs the instant looked at
 * @returns {T[]} the links live at the instant
 */
export function liveLinksAt(links, atMs) {
  return links.filter((l) => liveLink(l.atMs, atMs));
}

/**
 * @param {Curve[]} curves the curves of one discussion, in time order, each with its node
 * @param {Map<string, Span>} spans the span of each lineage: from its first life to its last
 * @returns {Web[]} the stretches of time in which the discussion has two people or more alive and a node
 */
export function websOf(curves, spans) {
  if (curves.length === 0) return [];
  const thread = curves[0].thread;
  const people = [...new Set(curves.flatMap((c) => c.people))];
  const last = curves[curves.length - 1].atMs + LEAVE_MIN * MINUTE_MS;
  const cuts = new Set([...curves.map((c) => c.atMs), last]);
  for (const root of people) {
    const span = spans.get(root);
    if (!span) continue;
    cuts.add(span.startMs);
    if (Number.isFinite(span.endMs)) cuts.add(span.endMs);
  }
  const sorted = [...cuts].filter((t) => t >= curves[0].atMs && t <= last).sort((a, b) => a - b);
  /** @type {Web[]} */
  const out = [];
  for (let i = 0; i + 1 < sorted.length; i++) {
    const y0Ms = sorted[i], y1Ms = sorted[i + 1], mid = (y0Ms + y1Ms) / 2;
    const alive = people.filter((root) => {
      const span = spans.get(root);
      return !!span && span.startMs <= mid && span.endMs > mid;
    });
    if (alive.length < 2 || y1Ms - y0Ms < 0.5 * MINUTE_MS / UNIT) continue;
    let curve = curves[0];
    for (const c of curves) if (c.atMs <= mid) curve = c;
    if (!curve.node) continue;
    out.push({ y0Ms, y1Ms, node: curve.node, people: alive, h: archHeight(thread), talkedMs: curve.atMs });
  }
  return out;
}

/**
 * @param {Point2} person the place of a lineage
 * @param {Point2} node the node of the discussion
 * @param {number} h the height of the arch above the instant
 * @returns {number[][]} the arch from a person up to the node of the discussion, from the ground of the instant
 */
export function archPoints(person, node, h) {
  return bezierCurve([person.x, 4, person.z], [person.x, h * 0.75, person.z],
    [(person.x + node.x) / 2, h, (person.z + node.z) / 2], [node.x, h, node.z], WEB_SEGMENTS);
}

/**
 * @param {number[]} A
 * @param {number[]} B
 * @param {number[]} C
 * @param {number[]} E
 * @param {number} n
 * @returns {number[][]} the points of a cubic Bezier curve in n steps
 */
export function bezierCurve(A, B, C, E, n) {
  return Array.from({ length: n + 1 }, (_, i) => {
    const t = i / n, v = 1 - t;
    return [0, 1, 2].map((k) => v * v * v * A[k] + 3 * v * v * t * B[k] + 3 * v * t * t * C[k] + t * t * t * E[k]);
  });
}

/**
 * @param {Point2} person the place of a lineage
 * @param {number} y the height of the message
 * @param {number[]} node the node of the discussion, with its height
 * @returns {number[][]} the thread from a person to the node of a message, the way the page draws it
 */
export function legPoints(person, y, node) {
  const dx = node[0] - person.x, dz = node[2] - person.z, w = 0.1;
  return bezierCurve([person.x, y, person.z],
    [person.x + dx * 0.33 - dz * w, y, person.z + dz * 0.33 + dx * w],
    [person.x + dx * 0.67 - dz * w, y, person.z + dz * 0.67 + dx * w], node, WEB_SEGMENTS);
}

/**
 * @param {number[][]} points
 * @returns {{ a: number[], b: number[], p: number[], q: number[] }[]} the pieces of a polyline, each with its neighbours
 */
export function piecesOf(points) {
  /** @type {{ a: number[], b: number[], p: number[], q: number[] }[]} */
  const out = [];
  for (let i = 0; i + 1 < points.length; i++) {
    out.push({ a: points[i], b: points[i + 1], p: points[i - 1] ?? points[i], q: points[i + 2] ?? points[i + 1] });
  }
  return out;
}

/**
 * @param {{ messages: Iterable<Message>, chains: { code: string, startMs: number, endMs: number, sess: any, chain: any[] }[][],
 *   placeOf: (root: string) => Point2 | undefined, nowMs: number }} input
 * @returns {{ threads: { thread: number, curves: Curve[], webs: Web[], lastMs: number }[], births: { launcher: string, child: string, startMs: number }[],
 *   spans: Map<string, Span>, humans: { atMs: number, root: string, node: Point2, place: Point2 }[] }} the discussions, the arches, the births and the human's links, in minutes-and-places
 */
export function discussionModel(input) {
  /** @type {Map<string, Span>} */
  const spans = new Map();
  /** @type {Map<string, string>} */
  const rootByCode = new Map();
  /** @type {Map<string, Span>} */
  const rootSpans = new Map();
  for (const chain of input.chains) {
    const root = chain[0].code;
    let end = chain[0].endMs;
    for (const life of chain) {
      spans.set(life.code, { startMs: life.startMs, endMs: life.endMs });
      rootByCode.set(life.code, root);
      end = Math.max(end, life.endMs);
    }
    rootSpans.set(root, { startMs: chain[0].startMs, endMs: end });
  }
  const spanOf = (/** @type {string} */ code) => spans.get(code);
  const rootOf = (/** @type {string} */ code) => rootByCode.get(code) ?? null;
  const curves = curvesOf([...input.messages], spanOf, rootOf);
  /** @type {Map<number, Curve[]>} */
  const byThread = new Map();
  for (const c of curves) {
    const list = byThread.get(c.thread) || [];
    list.push(c);
    byThread.set(c.thread, list);
  }
  const threads = [];
  for (const [thread, list] of byThread) {
    const withNodes = nodesOf(list, input.placeOf);
    const webs = websOf(withNodes, rootSpans);
    threads.push({ thread, curves: withNodes, webs, lastMs: list[list.length - 1].atMs });
  }
  const births = [];
  for (const chain of input.chains) {
    const launcher = chain[0].sess?.live_launcher_code ? rootOf(chain[0].sess.live_launcher_code) : null;
    if (launcher && launcher !== chain[0].code) births.push({ launcher, child: chain[0].code, startMs: chain[0].startMs });
  }
  const humans = [];
  for (const t of threads) {
    for (const c of t.curves) {
      if (!c.node) continue;
      for (const root of c.humanPeople) {
        const place = input.placeOf(root);
        if (place) humans.push({ atMs: c.atMs, root, node: c.node, place });
      }
    }
  }
  return { threads, births, spans: rootSpans, humans };
}

/**
 * @param {{ repo: string, x: number, z: number }[]} places the lineages, with the project each belongs to
 * @returns {{ repo: string, x: number, z: number, R: number }[]} the projects: the centre of their places and the reach of the farthest
 */
export function islandsOf(places) {
  /** @type {Map<string, { x: number, z: number }[]>} */
  const byRepo = new Map();
  for (const p of places) {
    const list = byRepo.get(p.repo) || [];
    list.push(p);
    byRepo.set(p.repo, list);
  }
  return [...byRepo].map(([repo, list]) => {
    const x = list.reduce((sum, p) => sum + p.x, 0) / list.length;
    const z = list.reduce((sum, p) => sum + p.z, 0) / list.length;
    const R = Math.max(40, ...list.map((p) => Math.hypot(p.x - x, p.z - z)));
    return { repo, x, z, R };
  });
}
