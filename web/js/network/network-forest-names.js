// @ts-check

import { doSessionName } from '../core/core.js';
import { lifeAt } from './network-forest-columns-pure.js';
import { PROJECT_DISTANCE, placeNames, sessionScore, threadScore, threadText } from './network-forest-names-pure.js';
import { HUMAN_POINT } from './network-forest-messages-pure.js';
import { hasKeptParticipant, isColumnKept } from './network-forest-filter-pure.js';
import { HUMAN_ORB_LIFT, clearingRadius } from './network-forest-neural-pure.js';

const ELEMENT_KEEP_MS = 4000;

/**
 * @param {HTMLElement} root the view
 * @returns {any} the names of the view: one element each, placed over the scene
 */
export function makeNames(root) {
  const layer = document.createElement('div');
  layer.className = 'forest-new-names';
  const probe = document.createElement('span');
  probe.className = 'forest-new-name';
  probe.style.visibility = 'hidden';
  layer.append(probe);
  root.append(layer);
  return { layer, probe, els: new Map(), widths: new Map(), leftAt: new Map(), layAt: -Infinity, placed: new Set() };
}

/**
 * @param {any} n
 * @param {string} text
 * @param {string} kind
 * @returns {{ w: number, h: number }} the size of a name, as the page sets it
 */
export function sizeOf(n, text, kind) {
  const key = `${kind}|${text}`;
  let size = n.widths.get(key);
  if (!size) {
    n.probe.className = `forest-new-name forest-new-name-${kind}`;
    n.probe.textContent = text;
    size = { w: n.probe.offsetWidth + 14, h: n.probe.offsetHeight };
    n.widths.set(key, size);
  }
  return size;
}

/**
 * @param {any} n
 * @param {string} id
 * @param {string} kind
 * @param {string} text
 * @returns {any} the element of a name, made once
 */
function elementOf(n, id, kind, text) {
  let e = n.els.get(id);
  if (!e) {
    const el = document.createElement('span');
    el.className = `forest-new-name forest-new-name-${kind}`;
    n.layer.append(el);
    e = { el, text: '', kind, shown: false, seen: 0, rel: { x: 0, y: 0 }, anchor: null };
    n.els.set(id, e);
  }
  if (e.text !== text) {
    e.text = text;
    e.el.textContent = text;
  }
  return e;
}

/**
 * @param {any} n the names of the view
 * @param {{ inputs: any[], reserved: { x: number, y: number, w: number, h: number }[], width: number, height: number,
 *   distance: number, nowMs: number }} input the candidates by rank, with their world anchors
 * @param {(x: number, y: number, z: number) => { x: number, y: number, z: number }} project the screen place and depth of a point
 */
export function layoutNames(n, input, project) {
  const anyChosen = input.inputs.some((i) => i.chosen);
  const screened = input.inputs.map((i) => {
    const p = project(i.wx, i.wy, i.wz);
    return { ...i, ax: p.x, ay: p.y, depth: p.z };
  }).filter((i) => i.depth < 1);
  const placed = placeNames(screened.map((i) => ({ id: i.id, kind: i.kind, ax: i.ax, ay: i.ay, w: i.w, h: i.h, dy: i.dy, more: i.more,
    chosen: i.chosen, score: i.score, shown: !!n.els.get(i.id)?.shown, leftAt: n.leftAt.get(i.id) ?? null })),
  { width: input.width, height: input.height, distance: input.distance, leftAt: n.leftAt, nowMs: input.nowMs, anyChosen,
    reserved: input.reserved });
  const byId = new Map(screened.map((i) => [i.id, i]));
  n.placed = new Set(placed.map((p) => p.id));
  for (const p of placed) {
    const item = byId.get(p.id);
    if (!item) continue;
    const e = elementOf(n, p.id, item.kind, item.text);
    if (item.rgb) {
      const css = `rgb(${item.rgb.map((/** @type {number} */ c) => Math.round(c * 255)).join(', ')})`;
      e.el.style.color = css;
      e.el.style.borderColor = css;
    }
    e.rel = { x: p.box.x - item.ax, y: p.box.y - item.ay };
    e.pick = item.pick;
    e.anchor = { x: item.wx, y: item.wy, z: item.wz };
    e.seen = input.nowMs;
  }
  for (const [id, e] of n.els) {
    if (n.placed.has(id)) continue;
    if (e.shown) n.leftAt.set(id, input.nowMs);
    if (input.nowMs - e.seen > ELEMENT_KEEP_MS) {
      e.el.remove();
      n.els.delete(id);
    }
  }
  n.layAt = input.nowMs;
}

/**
 * @param {any} n
 * @param {(x: number, y: number, z: number) => { x: number, y: number, z: number }} project
 */
export function followNames(n, project) {
  for (const [id, e] of n.els) {
    const on = n.placed.has(id);
    if (e.shown !== on) {
      e.shown = on;
      e.el.classList.toggle('on', on);
    }
    if (!on || !e.anchor) continue;
    const p = project(e.anchor.x, e.anchor.y, e.anchor.z);
    if (p.z >= 1) {
      e.el.classList.remove('on');
      e.shown = false;
      continue;
    }
    e.el.style.transform = `translate(${Math.round(p.x + e.rel.x)}px, ${Math.round(p.y + e.rel.y)}px)`;
  }
}

/**
 * @param {any} n the names of the view
 * @param {{ atMs: number, at: number, camera: { x: number, y: number, z: number }, distance: number, width: number, height: number,
 *   columns: { chain: any[], place: { x: number, z: number } }[], threads: any[], subjects: Map<string, string>,
 *   islands: { repo: string, x: number, z: number, R: number, rgb?: [number, number, number] }[], works: Map<string, boolean>, chosen: string | null,
 *   links: { people: Map<string, number>, threads: Set<number> }, keptColumns?: Set<string> | null, chrome?: { x: number, y: number, w: number, h: number }[],
 *   hideHumanPoint?: boolean, alwaysProjects?: boolean, humanLabel?: string, humanPlace?: { x: number, z: number } | null, humanVisible?: boolean }} data
 * @param {(x: number, y: number, z: number) => { x: number, y: number, z: number }} project
 * @returns {{ inputs: any[], reserved: { x: number, y: number, w: number, h: number }[] }} the candidates by rank and the boxes kept free
 */
export function candidatesOf(n, data, project) {
  const { camera: c, at } = data;
  const dist3 = (/** @type {number} */ x, /** @type {number} */ y, /** @type {number} */ z) => Math.hypot(x - c.x, y - c.y, z - c.z);
  /** @type {any[]} */
  const reserved = [];
  /** @type {any[]} */
  const sessions = [];
  /** @type {any[]} */
  const human = [];
  if (!data.hideHumanPoint) {
    const light = project(HUMAN_POINT.x, at + HUMAN_POINT.y, HUMAN_POINT.z);
    if (light.z < 1) reserved.push({ x: light.x - 14, y: light.y - 14, w: 28, h: 28 });
  }
  if (data.humanVisible && data.humanPlace) {
    const orb = project(data.humanPlace.x, at + HUMAN_ORB_LIFT, data.humanPlace.z);
    if (orb.z < 1) {
      reserved.push({ x: orb.x - 28, y: orb.y - 26, w: 56, h: 52 });
      if (data.humanLabel) {
        human.push({
          id: 'h_me', kind: 'human', text: data.humanLabel, ...sizeOf(n, data.humanLabel, 'human'),
          dy: -30, more: true, chosen: false, pick: null,
          wx: data.humanPlace.x, wy: at + HUMAN_ORB_LIFT, wz: data.humanPlace.z, score: 0,
        });
      }
    }
  }
  for (const box of data.chrome || []) reserved.push(box);
  /** @type {Set<string>} */
  const linkedRepos = new Set();
  /** @type {Set<string>} */
  const keptRepos = new Set();
  const keptColumns = data.keptColumns ?? null;
  for (const col of data.columns) {
    const life = lifeAt(col.chain, data.atMs);
    if (!life) continue;
    if (!isColumnKept(col.chain[0].code, keptColumns)) continue;
    keptRepos.add(col.chain[0].sess.repo);
    if (data.chosen !== null && !data.links.people.has(col.chain[0].code)) continue;
    if (data.links.people.has(col.chain[0].code)) linkedRepos.add(col.chain[0].sess.repo);
    const working = data.works.get(life.code) === true;
    const p = project(col.place.x, at, col.place.z);
    if (working && p.z < 1) reserved.push({ x: p.x - 9, y: p.y - 24, w: 18, h: 25 });
    const text = doSessionName(life.sess);
    const size = sizeOf(n, text, 'session');
    const id = `s${life.code}`;
    const chosen = data.chosen === col.chain[0].code;
    sessions.push({ id, kind: 'session', text, ...size, dy: -30, more: true, chosen, pick: col.chain[0].code, wx: col.place.x, wy: at, wz: col.place.z,
      score: sessionScore({ distance: data.distance, dist: dist3(col.place.x, at, col.place.z), working, chosen }) });
  }
  sessions.sort((a, b) => b.score - a.score);
  /** @type {any[]} */
  const threads = [];
  for (const t of data.threads) for (const web of t.webs) {
    if (!(data.atMs >= web.y0Ms && data.atMs < web.y1Ms)) continue;
    if (!hasKeptParticipant(web.people, keptColumns)) continue;
    if (data.chosen !== null && !data.links.threads.has(t.thread)) continue;
    const text = threadText(data.subjects.get(String(t.thread)) ?? '');
    const size = sizeOf(n, text, 'thread');
    const dist = dist3(web.node.x, at, web.node.z);
    if (dist >= data.distance * 1.15) continue;
    const id = `t${t.thread}`;
    threads.push({ id, kind: 'thread', text, ...size, dy: -9, more: false, chosen: data.chosen === `thread:${t.thread}`, pick: `thread:${t.thread}`, wx: web.node.x, wy: at + web.h, wz: web.node.z,
      score: threadScore({ distance: data.distance, dist, members: web.people.length, atMs: web.talkedMs, nowMs: data.atMs,
        chosen: data.chosen === `thread:${t.thread}`, on: !!n.els.get(id)?.shown }) });
  }
  threads.sort((a, b) => a.score - b.score);
  /** @type {any[]} */
  const projects = [];
  if (data.alwaysProjects || data.distance > PROJECT_DISTANCE) {
    for (const isl of data.islands) {
      if (keptColumns && !keptRepos.has(isl.repo)) continue;
      if (data.chosen !== null && !linkedRepos.has(isl.repo)) continue;
      const dx = c.x - isl.x, dz = c.z - isl.z, q = Math.hypot(dx, dz);
      const r = data.alwaysProjects ? clearingRadius(isl.R) : isl.R + 46;
      let wx = q > 1 ? isl.x + dx / q * r : isl.x;
      let wz = q > 1 ? isl.z + dz / q * r : isl.z;
      let p = project(wx, at, wz);
      if (p.z > 1 && data.alwaysProjects) {
        wx = isl.x;
        wz = isl.z;
        p = project(wx, at, wz);
      }
      if (p.z > 1 || (!data.alwaysProjects && data.distance < 4500 && q > data.distance * 1.5)) continue;
      const text = isl.repo;
      projects.push({ id: `p${isl.repo}`, kind: 'project', text, ...sizeOf(n, text, 'project'), dy: p.y < data.height + 60 ? Math.min(12, data.height - 110 - p.y) : 12,
        more: true, chosen: false, pick: null, wx, wy: at, wz, score: 0, rgb: isl.rgb ?? null });
    }
  }
  return { inputs: [...human, ...projects, ...threads, ...sessions], reserved };
}

/**
 * @param {any} n the names of the view
 * @param {(x: number, y: number, z: number) => { x: number, y: number, z: number }} project the screen place and depth of a point
 * @returns {{ id: string | null, x: number, y: number, w: number, h: number }[]} the boxes of the names on screen, with what a click on them picks
 */
export function nameBoxes(n, project) {
  /** @type {{ id: string | null, x: number, y: number, w: number, h: number }[]} */
  const boxes = [];
  for (const e of n.els.values()) {
    if (!e.shown || !e.anchor) continue;
    const p = project(e.anchor.x, e.anchor.y, e.anchor.z);
    if (p.z >= 1) continue;
    boxes.push({ id: e.pick ?? null, x: p.x + e.rel.x, y: p.y + e.rel.y, w: e.el.offsetWidth, h: e.el.offsetHeight });
  }
  return boxes;
}
