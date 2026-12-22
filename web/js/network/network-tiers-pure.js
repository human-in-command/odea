// @ts-check
/*
 * Odea v2 — network-tiers-pure.js: the vertical tiers of the island: the floor of each thread, the tier and the style of each link, the unified human participation of a thread, and the place of the labels clear of the crossings. Everything derives from closed properties; never from a role, a tool or a session name.
 *
 * Pure logic: neither DOM nor network.
 */

import { segmentsCross } from './network-stability-pure.js';

/**
 * @typedef {'local_pair'|'cross_stream'|'cross_repo'|'human'} ThreadScope
 * @typedef {'human_chain'|'mute_member'|'stream_core'|'transversal'} LinkTier
 * @typedef {{
 *   id: number|string, memberIds: number[], humanCount?: number, humanParticipating?: boolean,
 * }} TierThread
 * @typedef {{ role: string, streamIndex?: number|null, repo?: string|null }} TierMember
 * @typedef {import('./network-stability-pure.js').Segment} Segment
 */

/** The height of each floor of threads above the ground. */
export const SCOPE_HEIGHTS = { local_pair: 58, cross_stream: 100, cross_repo: 100, human: 138 };
/** The theme token of the descending edges of a thread where a human takes part. */
export const HUMAN_CHAIN_TOKEN = '--scene-humain-2';
/** A thread with more sessions than this is collective: its human chain is softened. */
export const COLLECTIVE_FROM = 3;

/**
 * The unified property: a thread has a human taking part when the server says so or when a human is among its members. The floor, the ring and the edges all read this one answer.
 * @param {TierThread} thread
 * @returns {boolean}
 */
export function humanParticipating(thread) {
  return thread.humanParticipating === true || (thread.humanCount || 0) > 0;
}

/**
 * The scope of a thread, which decides its floor. A human thread rides the human floor; a thread among at most three members of one stream, with no root or bridge, stays on the local floor; a thread across repositories gets its own; the others cross streams.
 * @param {TierThread} thread
 * @param {TierMember[]} members the sessions of the thread, in the same order as its member ids
 * @returns {ThreadScope}
 */
export function threadScope(thread, members) {
  if (humanParticipating(thread)) return 'human';
  const streams = new Set(members.filter((m) => m.role === 'stream_member').map((m) => m.streamIndex));
  const others = members.some((m) => m.role !== 'stream_member');
  if (members.length <= COLLECTIVE_FROM && streams.size === 1 && !others) return 'local_pair';
  const repos = new Set(members.map((m) => m.repo || null));
  return repos.size > 1 ? 'cross_repo' : 'cross_stream';
}

/**
 * @param {ThreadScope} scope
 * @returns {number}
 */
export function scopeHeight(scope) {
  return SCOPE_HEIGHTS[scope];
}

/**
 * The tier of the link between a thread and one of its members.
 * @param {{ scope: ThreadScope, mute?: boolean }} link
 * @returns {LinkTier}
 */
export function linkTier({ scope, mute = false }) {
  if (mute) return 'mute_member';
  if (scope === 'human') return 'human_chain';
  return scope === 'local_pair' ? 'stream_core' : 'transversal';
}

/**
 * How much a thread weighs on a link: the more sessions share it, the less specific each link is (1 for a pair, 1/(k-1) in general).
 * @param {number} sessionCount
 * @returns {number}
 */
export function specificity(sessionCount) {
  return 1 / Math.max(1, sessionCount - 1);
}

/**
 * The softening of a large collective human thread, so bilateral human threads stand out without the collective ones saturating the scene: 1 up to the collective size, then down by a tenth per further session, never under 0.55.
 * @param {number} sessionCount
 * @returns {number}
 */
export function collectiveSoftening(sessionCount) {
  return Math.max(0.55, 1 - 0.1 * Math.max(0, sessionCount - COLLECTIVE_FROM));
}

/**
 * The style of a link: its width and aura grow with the liveliness of the thread (0 to 1) and with its specificity; a human chain takes the human token and is softened on a collective thread.
 * @param {{ tier: LinkTier, liveliness: number, sessionCount: number, soften?: boolean }} link
 * @returns {{ width: number, aura: number, opacity: number, token: string|null }}
 */
export function linkStyle({ tier, liveliness, sessionCount, soften = true }) {
  const alive = Math.min(1, Math.max(0, Number.isFinite(liveliness) ? liveliness : 0));
  const spec = specificity(sessionCount);
  const base = tier === 'stream_core' ? 1.5 : tier === 'human_chain' ? 1.4 : tier === 'mute_member' ? 0.6 : 1;
  const softening = tier === 'human_chain' && soften ? collectiveSoftening(sessionCount) : 1;
  const strength = (0.4 + 0.6 * alive) * (0.5 + 0.5 * spec);
  return {
    width: Math.round(base * (0.6 + 1.4 * strength) * softening * 100) / 100,
    aura: Math.round(alive * (0.4 + 0.6 * spec) * softening * 100) / 100,
    opacity: Math.round((0.35 + 0.65 * strength) * softening * 100) / 100,
    token: tier === 'human_chain' ? HUMAN_CHAIN_TOKEN : null,
  };
}

/** The offsets tried around the anchor of a label, nearest first, as shares of its size. */
const OFFSETS = [[0, 0], [0, -1], [0, 1], [1, 0], [-1, 0], [1, -1], [-1, -1], [1, 1], [-1, 1]];
/** The weight of a crossed line against an overlapped label. */
const CROSSED = 3;

/**
 * @param {{ x: number, y: number, w: number, h: number }} box
 * @returns {Segment[]}
 */
function edgesOf(box) {
  const { x, y, w, h } = box;
  return [
    { x1: x, y1: y, x2: x + w, y2: y, ends: [] }, { x1: x + w, y1: y, x2: x + w, y2: y + h, ends: [] },
    { x1: x + w, y1: y + h, x2: x, y2: y + h, ends: [] }, { x1: x, y1: y + h, x2: x, y2: y, ends: [] },
  ];
}

/**
 * @param {{ x: number, y: number, w: number, h: number }} a
 * @param {{ x: number, y: number, w: number, h: number }} b
 * @returns {boolean}
 */
function overlap(a, b) {
  return a.x < b.x + b.w && b.x < a.x + a.w && a.y < b.y + b.h && b.y < a.y + a.h;
}

/**
 * Places the labels clear of the crossings. A structural label (a hub) keeps its anchor; each other label takes, among the nearby offsets, the one whose box is crossed by the fewest lines and overlaps the fewest labels already placed. Deterministic: labels are handled by id, the nearest offset wins ties.
 * @param {{ id: string, x: number, y: number, w: number, h: number, structural?: boolean }[]} labels
 * @param {Segment[]} lines the lines of the scene, projected on the screen
 * @returns {Map<string, { x: number, y: number }>}
 */
export function placeLabels(labels, lines) {
  /** @type {Map<string, { x: number, y: number }>} */
  const out = new Map();
  /** @type {{ x: number, y: number, w: number, h: number }[]} */
  const taken = labels.filter((l) => l.structural).map((l) => ({ x: l.x, y: l.y, w: l.w, h: l.h }));
  for (const l of labels) if (l.structural) out.set(l.id, { x: l.x, y: l.y });
  const free = labels.filter((l) => !l.structural).sort((a, b) => (a.id < b.id ? -1 : a.id > b.id ? 1 : 0));
  for (const l of free) {
    let best = { x: l.x, y: l.y }, bestCost = Infinity;
    for (const [ox, oy] of OFFSETS) {
      const box = { x: l.x + ox * l.w * 0.6, y: l.y + oy * l.h * 1.1, w: l.w, h: l.h };
      const sides = edgesOf(box);
      const crossed = lines.filter((line) => sides.some((s) => segmentsCross(line, s))).length;
      const cost = crossed * CROSSED + taken.filter((t) => overlap(box, t)).length * CROSSED * 2;
      if (cost < bestCost) { bestCost = cost; best = { x: box.x, y: box.y }; }
    }
    out.set(l.id, best);
    taken.push({ x: best.x, y: best.y, w: l.w, h: l.h });
  }
  return out;
}
