// @ts-check

import { placeNames } from './network-view-names-pure.js';
import { preparedNames } from './network-forest-names-pure.js';
import { lightNameColor } from './network-view-colors-pure.js';

const CHAR_PX = 7;
const PAD_PX = 8;
const LINE_PX = 18;

/** @type {Map<string, HTMLElement>} */
const labels = new Map();
/** @type {Record<string, number>} */
const leftAt = {};

/**
 * @param {HTMLElement} layer
 * @param {{ id: string, kind: 'session' | 'thread' | 'project', chosen: boolean, text: string, x: number, y: number,
 *   rank: number, color: string | null, light: boolean }[]} items
 * @param {number} nowMs
 */
export function drawNames(layer, items, nowMs) {
  const boxes = items.map((it) => ({
    id: it.id, kind: it.kind, rank: it.rank, chosen: it.chosen,
    box: { x: it.x, y: it.y, w: it.text.length * CHAR_PX + PAD_PX, h: LINE_PX },
  }));
  const prepared = preparedNames(boxes, leftAt);
  const shown = new Set(placeNames(prepared.names, prepared.leftAt, nowMs));
  for (const it of items) {
    if (!shown.has(it.id)) continue;
    let el = labels.get(it.id);
    if (!el) {
      el = document.createElement('span');
      el.className = `forest-new-name forest-new-name-${it.kind}`;
      layer.append(el);
      labels.set(it.id, el);
    }
    if (el.textContent !== it.text) el.textContent = it.text;
    el.style.left = `${it.x}px`;
    el.style.top = `${it.y}px`;
    el.style.color = it.kind === 'thread' ? '' : (it.color && (it.light ? lightNameColor(it.color) : it.color)) || '';
    el.hidden = false;
  }
  for (const [id, el] of labels) {
    if (shown.has(id)) { delete leftAt[id]; continue; }
    if (!el.hidden) leftAt[id] = nowMs;
    el.hidden = true;
  }
}

export function clearNames() {
  for (const el of labels.values()) el.remove();
  labels.clear();
  for (const id of Object.keys(leftAt)) delete leftAt[id];
}
