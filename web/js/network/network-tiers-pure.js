// @ts-check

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

export const SCOPE_HEIGHTS = { local_pair: 58, cross_stream: 100, cross_repo: 100, human: 138 };
export const HUMAN_CHAIN_TOKEN = '--scene-humain-2';
export const COLLECTIVE_FROM = 3;

/**
 * @param {TierThread} thread
 * @returns {boolean}
 */
export function humanParticipating(thread) {
  return thread.humanParticipating === true || (thread.humanCount || 0) > 0;
}

/**
 * @param {TierThread} thread
 * @param {TierMember[]} members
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
 * @param {{ scope: ThreadScope, mute?: boolean }} link
 * @returns {LinkTier}
 */
export function linkTier({ scope, mute = false }) {
  if (mute) return 'mute_member';
  if (scope === 'human') return 'human_chain';
  return scope === 'local_pair' ? 'stream_core' : 'transversal';
}

/**
 * @param {number} sessionCount
 * @returns {number}
 */
export function specificity(sessionCount) {
  return 1 / Math.max(1, sessionCount - 1);
}

/**
 * Floor softening at 0.55 so collective human threads fade slightly without vanishing.
 * @param {number} sessionCount
 * @returns {number}
 */
export function collectiveSoftening(sessionCount) {
  return Math.max(0.55, 1 - 0.1 * Math.max(0, sessionCount - COLLECTIVE_FROM));
}

/**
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

const OFFSETS = [[0, 0], [0, -1], [0, 1], [1, 0], [-1, 0], [1, -1], [-1, -1], [1, 1], [-1, 1]];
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
 * Structural hub labels stay anchored; non-structural labels are placed deterministically by id.
 * @param {{ id: string, x: number, y: number, w: number, h: number, structural?: boolean }[]} labels
 * @param {Segment[]} lines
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
