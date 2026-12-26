// @ts-check

import { projectOf } from './network-forest-picking.js';
import { lifeAt, rgbOfHex } from './network-forest-columns-pure.js';
import { discussionModel, islandsOf, messagesStamp } from './network-forest-messages-pure.js';
import { disposeMessages, makeMessages, setMessages, setHalos } from './network-forest-messages.js';
import { disposeHeads, frameHeads, makeHeads } from './network-forest-heads.js';
import { PLACE_EVERY_MS } from './network-forest-names-pure.js';
import { candidatesOf, followNames, layoutNames } from './network-forest-names.js';
import { toolOf } from './network-identity-pure.js';
import { haloValues, headsAt, workingAt } from './network-forest-heads-pure.js';
import { lightNameColor } from './network-view-colors-pure.js';
import { columnLit, filterDiscussion } from './network-forest-filter-pure.js';
import { visibleForestLabelThreads } from './network-forest-neural-canopy-pure.js';

/**
 * @param {[number, number, number] | null | undefined} rgb
 * @param {boolean} light
 * @returns {[number, number, number] | null | undefined}
 */
function nameRgbOf(rgb, light) {
  if (!light || !rgb) return rgb;
  const hex = `#${rgb.map((c) => Math.round(c * 255).toString(16).padStart(2, '0')).join('')}`;
  const lightHex = lightNameColor(hex);
  return (lightHex && rgbOfHex(lightHex)) || rgb;
}

/**
 * @returns {{ wax: number[], gold: number[], mint: number[], dark: number[] }} the colours of the scene, read from its tokens
 */
function scenePalette() {
  const style = getComputedStyle(document.documentElement);
  const rgb = (/** @type {string} */ name) => rgbOfHex(style.getPropertyValue(name).trim()) ?? [0, 0, 0];
  return { wax: rgb('--view-scene-trace'), gold: rgb('--view-scene-gold'), mint: rgb('--view-scene-mint'), dark: rgb('--view-scene-dark') };
}

/**
 * @param {any} v
 * @param {{ chains: any[][], colour: Map<string, [number, number, number] | null>, placed: Map<string, { x: number, z: number }>, minute: number }} input
 */
export function buildMessagesOf(v, input) {
  const m = v.model;
  const signature = `${input.minute}|${m.light ? 1 : 0}|${v.signature}|${v.filterKey}|${messagesStamp(m.messages.values())}`;
  if (signature === v.messagesSignature) return;
  v.messagesSignature = signature;
  if (!v.msg || v.msg.light !== !!m.light) {
    if (v.msg) disposeMessages(v.msg);
    v.msg = makeMessages(v.THREE, !!m.light, scenePalette());
    v.msg.choice = v.currentChoice || null;
    v.scene.add(v.msg.group);
  }
  const raw = discussionModel({ messages: m.messages.values(), chains: input.chains, nowMs: input.minute, placeOf: (/** @type {string} */ root) => input.placed.get(root) });
  const discussion = filterDiscussion(raw, v.keptColumns ?? null);
  v.births = discussion.births;
  /** @type {{ repo: string, x: number, z: number, R: number, rgb: [number, number, number] }[]} */
  const islands = [];
  const shapes = m.note === 'net.forest_history_failed' ? [] : islandsOf(v.columns.map((/** @type {any} */ c) => ({ repo: c.chain[0].sess.repo, x: c.place.x, z: c.place.z })));
  for (const isl of shapes) {
    const hex = m.tints.get(isl.repo);
    const rgb = hex ? rgbOfHex(hex) : null;
    if (rgb) islands.push({ ...isl, rgb });
  }
  setMessages(v.msg, { nowMs: input.minute, placeOf: (/** @type {string} */ root) => input.placed.get(root),
    rgbOf: (/** @type {string} */ root) => input.colour.get(root) ?? null, threads: discussion.threads, births: discussion.births,
    humans: discussion.humans, islands });
}

/**
 * @param {any} v
 * @param {number} atMs
 * @param {number} at the height of the instant
 * @param {number} nowMs the present
 * @param {(v: any, atMs: number) => import('./network-forest-choice-pure.js').Links} linksAt
 */
export function headsFrame(v, atMs, at, nowMs, linksAt) {
  if (!v.heads || v.heads.light !== !!v.model.light) {
    if (v.heads) disposeHeads(v.heads);
    v.heads = makeHeads(v.THREE, !!v.model.light, scenePalette());
    v.scene.add(v.heads.group);
  }
  const kept = v.keptColumns ?? null;
  v.heads.uniforms.uFilter.value = kept ? 1 : 0;
  const rawLit = linksAt(v, atMs).people;
  const hasChoice = v.currentChoice !== null;
  const lit = new Map(v.columns.map((/** @type {any} */ c) => {
    const root = c.chain[0].code;
    return [root, columnLit(root, rawLit.get(root) ?? 0, kept, hasChoice)];
  }));
  const heads = headsAt(v.columns, { atMs, at, works: workingAt(v.columns, atMs, nowMs), lit,
    rgbOf: (/** @type {string} */ code) => v.colour.get(code) ?? null, toolOf });
  frameHeads(v.heads, heads, v.width, v.height);
  if (v.msg && v.msg.group.visible) setHalos(v.msg, haloValues(heads, Math.max(v.fk, kept ? 1 : 0)));
}

/**
 * @param {any} v
 * @param {number} atMs
 * @param {number} at
 * @param {any} s the state of the view
 * @param {number} nowMs the present
 * @param {(v: any, atMs: number) => import('./network-forest-choice-pure.js').Links} linksAt
 */
export function namesFrame(v, atMs, at, s, nowMs, linksAt) {
  const project = (/** @type {number} */ x, /** @type {number} */ y, /** @type {number} */ z) => projectOf(v, x, y, z);
  if (Date.now() - v.names.layAt >= PLACE_EVERY_MS) {
    const links = linksAt(v, atMs);
    const activePick = v.neural ? (s.pick ?? v.hoverPick ?? null) : (s.pick ?? null);
    const labelThreads = v.neural
      ? visibleForestLabelThreads({
        threads: v.msg ? v.msg.threads : [],
        threadsMode: v.threadsMode,
        threadMeta: v.model?.threadMeta,
        openedMap: v.model?.opened,
        atMs,
        nowMs,
        activePick,
        linkedThreads: links.threads,
      })
      : (v.msg ? v.msg.threads : []);
    const data = { atMs, at, camera: v.camera.position, distance: s.d, width: v.width, height: v.height, columns: v.columns,
      threads: labelThreads, subjects: v.model.threads, islands: v.msg ? v.msg.islands.map((/** @type {any} */ i) => ({ ...i, rgb: nameRgbOf(i.rgb, v.model.light) })) : [],
      works: workingAt(v.columns, atMs, nowMs), chosen: activePick, links, keptColumns: v.keptColumns ?? null, chrome: chromeBoxes(v),
      hideHumanPoint: !!v.neural, alwaysProjects: !!v.neural,
      humanLabel: v.model?.humanLabel || '', humanPlace: v.humanPlace ?? null, humanVisible: !!v.neural?.human?.group?.visible };
    const cand = candidatesOf(v.names, data, project);
    layoutNames(v.names, { inputs: cand.inputs, reserved: cand.reserved, width: v.width, height: v.height, distance: s.d,
      nowMs: Date.now() }, project);
  }
  followNames(v.names, project);
}

/**
 * @param {any} v
 * @returns {{ x: number, y: number, w: number, h: number }[]} the boxes of the buttons over the view, in its pixels, kept free of names
 */
function chromeBoxes(v) {
  const r = v.root.getBoundingClientRect();
  const els = [v.sky, v.hud?.bar, v.hud && !v.hud.legend.hidden ? v.hud.legend : null, ...document.querySelectorAll('#view-reseau .graph-tools')].filter(Boolean);
  return els.map((el) => el.getBoundingClientRect())
    .filter((k) => k.width > 0).map((k) => ({ x: k.left - r.left, y: k.top - r.top, w: k.width, h: k.height }));
}

/**
 * @param {any} v
 * @param {number} atMs
 * @param {number} nowMs the present
 * @returns {Map<string, number>} the sessions at work in each project at the instant
 */
export function worksByRepo(v, atMs, nowMs) {
  const works = workingAt(v.columns, atMs, nowMs);
  const out = new Map();
  for (const c of v.columns) {
    const life = lifeAt(c.chain, atMs);
    if (life && works.get(life.code) === true) out.set(c.chain[0].sess.repo, (out.get(c.chain[0].sess.repo) || 0) + 1);
  }
  return out;
}
