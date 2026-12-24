// @ts-check

import { placeNames } from './network-view-names-pure.js';

export const SESSION_NAMES_MAX = 9;
export const THREAD_NAMES_MAX = 6;
export const MARGIN_SIDE = 3;
export const MARGIN_VERTICAL = 2;

/**
 * @typedef {{ x: number, y: number, w: number, h: number }} Box
 * @typedef {object} NameItem
 * @property {string} id
 * @property {'session' | 'thread' | 'project'} kind
 * @property {number} rank lower first
 * @property {boolean} chosen the object the reader chose: its name comes back at once
 * @property {Box} box
 */

/**
 * @param {NameItem[]} items
 * @returns {NameItem[]} the names to consider: chosen first, then by rank, at most the opening limits per kind
 */
export function limitNames(items) {
  const sorted = [...items].sort((a, b) => (a.chosen === b.chosen ? 0 : a.chosen ? -1 : 1) || a.rank - b.rank);
  const counts = { session: 0, thread: 0, project: 0 };
  /** @type {NameItem[]} */
  const out = [];
  for (const item of sorted) {
    if (item.chosen) { out.push(item); continue; }
    if (item.kind === 'session' && counts.session >= SESSION_NAMES_MAX) continue;
    if (item.kind === 'thread' && counts.thread >= THREAD_NAMES_MAX) continue;
    if (item.kind === 'session') counts.session++;
    if (item.kind === 'thread') counts.thread++;
    out.push(item);
  }
  return out;
}

/**
 * @param {Box} box
 * @returns {Box} the box with the margin of the page around it
 */
export function withMargin(box) {
  return { x: box.x - MARGIN_SIDE, y: box.y - MARGIN_VERTICAL, w: box.w + 2 * MARGIN_SIDE, h: box.h + 2 * MARGIN_VERTICAL };
}

/**
 * @param {NameItem[]} items
 * @param {Record<string, number>} leftAt the instant each name left, in milliseconds
 * @returns {{ names: { id: string, box: Box }[], leftAt: Record<string, number> }} the names to place, with the leave times to use
 */
export function preparedNames(items, leftAt) {
  const list = limitNames(items);
  /** @type {Record<string, number>} */
  const left = { ...leftAt };
  for (const item of list) if (item.chosen) delete left[item.id];
  return { names: list.map((item) => ({ id: item.id, box: withMargin(item.box) })), leftAt: left };
}

/**
 * @param {NameItem[]} items
 * @param {Record<string, number>} leftAt
 * @param {number} nowMs
 * @returns {string[]} the ids of the names shown, in placing order
 */
export function placeForestNames(items, leftAt, nowMs) {
  const prepared = preparedNames(items, leftAt);
  return placeNames(prepared.names, prepared.leftAt, nowMs);
}
