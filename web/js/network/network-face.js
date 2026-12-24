/*
 * Odea v2 — the user's interface, network-face.js:
 * the face view of the forest of time, a trial: one project stands before the viewer, the next
 * ones wait at the sides; its columns go down into the past through a lens held on the instant the
 * bar sets. The wheel zooms the view and a drag slides it; neither moves that instant.
 * Drawn on its own canvas over the scene of the graph. Owner of that canvas and its labels.
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { h } from '../core/core.js';
import { fmtHM } from '../core/core.js';
import { lensDepth } from './network-forest-pure.js';
import { REDUCED, paletteScene } from './network-palette.js';
import { getSceneCtx } from './network-graph.js';
import { GROUND, REACH_MS, behindPlaces, byCode, columnsOf, contextAt, facePlaces, gone, inSight, lineageOf, presence, reachOf, radiusOf, shapeOf, shownOfProject, sliceOf, talkOf,
  veilsOf, withContext, worksAt, slid, zoomed } from './network-face-pure.js';
import { FACE_HEIGHT, addBranch, addCap, addColumn, addLine, addLink, emptyShape, faceMesh, faceUniforms, linkCurve } from './network-face-mesh.js';

/** The inks of the view, the `--face-*` tokens: read when it opens, and again with each theme. */
let GOLD = '', PALE = '', OPEN = '', PLAIN = '', SUN_CORE = '', PAPER = '', STRONG = '';
function readInks() {
  const css = getComputedStyle(document.documentElement);
  const ink = (/** @type {string} */ name) => css.getPropertyValue(`--face-${name}`).trim();
  [GOLD, PALE, OPEN, PLAIN, SUN_CORE, PAPER, STRONG] = ['gold', 'link', 'open', 'project', 'sun', 'ground', 'strong'].map(ink);
}
/** Where the three projects on screen stand: before, left, right. */
const STANDS = [{ x: 0, z: 0, dim: 1, scale: 1 }, { x: -2150, z: -1600, dim: 0.75, scale: 0.85 }, { x: 2150, z: -1600, dim: 0.75, scale: 0.85 }];
/** The sun of the human stands before the columns. */
const SUN = { x: GROUND * 1.25, z: GROUND * 0.5 };
/** The hours stand left of the project. */
const HOURS_X = -GROUND - 260;
/** The longest branch drawn for a birth, in scene units. */
const BRANCH = 260;
/** The foot of the view, left to the playback bar. */
const FOOT = 72;
const GLIDE_MS = 700, DROP_MS = 1400, NAMES = 5, SEG_MS = 5 * 60 * 1000;
/** The middle of the view when it opens, up the forest, and how far the forest reaches to each side. */
const LOOK_Y = FACE_HEIGHT * 0.62, SIDE = STANDS[2].x + GROUND;
/** The distance at opening, from the camera to the middle: far enough to hold the whole height, as one sees a project from a distance. */
const distanceOf = (/** @type {number} */ aspect) => 5500 * Math.max(1, 1.7 / Math.max(0.5, aspect));

let view = /** @type {any} */ (null);

/** Takes the view off the screen. */
export function closeFace() {
  if (!view) return;
  for (const p of view.projects.values()) p.group.traverse((/** @type {any} */ o) => { o.geometry?.dispose(); o.material?.dispose(); });
  const closed = view;
  view = null;
  closed.renderer.dispose();
  closed.renderer.forceContextLoss();
  closed.root.remove();
}

function open(/** @type {any} */ THREE, /** @type {any} */ host, /** @type {any} */ fail) {
  const root = h('div', { class: 'face-view' });
  root.style.cssText = 'position:absolute;inset:0;z-index:5;background:var(--face-ground);overflow:hidden;touch-action:none';
  const renderer = new THREE.WebGLRenderer({ antialias: true });
  renderer.setPixelRatio(Math.min(2, devicePixelRatio));
  renderer.setClearColor(PAPER);
  const labels = h('div');
  labels.style.cssText = `position:absolute;inset:0 0 ${FOOT}px;pointer-events:none;`
    + 'color:var(--face-text);font-size:13px';
  root.append(renderer.domElement, labels);
  host.append(root);
  const scene = new THREE.Scene(), camera = new THREE.PerspectiveCamera(36, 1, 10, 40000);
  const v = { THREE, root, renderer, labels, stage: labels, scene, camera, uniforms: faceUniforms(), projects: new Map(), focus: '',
    order: [], theme: 0, sheet: '', view: { zoom: 1, x: 0, y: 0 }, hover: '', glided: 0, drawn: '', size: '' };
  // closing the view releases its context too: only the loss of a view still on screen is one
  renderer.domElement.addEventListener('webglcontextlost', () => { if (view === v) fail(new Error('context lost')); });
  bindGestures(v);
  return v;
}

/** The height of an instant in the scene. */
const heightOf = (/** @type {any} */ data, /** @type {any} */ ms) => {
  const depth = (/** @type {number} */ t) => lensDepth(t, data.at, data.now, data.reach);
  return FACE_HEIGHT * (1 - inSight(depth(ms), depth(data.at)));
};

/** A color of the page, kept as it is by the scene. */
const inkOf = (/** @type {any} */ v, /** @type {any} */ css) => new v.THREE.Color().setStyle(css, 'srgb-linear');

/** The same colour, stronger: what is at work stands out without paling. */
const deep = (/** @type {any} */ color) => color.clone().offsetHSL(0, 0.15, -0.1);

/** The point of the view under a client position, in pixels of the view. */
const local = (/** @type {any} */ v, /** @type {number} */ x, /** @type {number} */ y) => {
  const box = v.stage.getBoundingClientRect();
  return { x: x - box.left, y: y - box.top };
};

/** The frame the view moves in: as it is drawn. */
const frameOf = (/** @type {any} */ v) => ({ distance: distanceOf(v.camera.aspect), aspect: v.camera.aspect,
  height: FACE_HEIGHT, halfWidth: SIDE, lookY: LOOK_Y });

/** Zooms toward a client position: the point under it stays there as far as the limits allow. */
function zoomAt(/** @type {any} */ v, /** @type {number} */ factor, /** @type {number} */ x, /** @type {number} */ y) {
  const at = local(v, x, y), w = v.stage.clientWidth, hi = v.stage.clientHeight;
  v.view = zoomed(v.view, factor, { x: at.x / w * 2 - 1, y: 1 - at.y / hi * 2 }, frameOf(v));
}

/** Slides the view by pixels of the screen. */
function slideBy(/** @type {any} */ v, /** @type {number} */ dx, /** @type {number} */ dy) {
  v.view = slid(v.view, { dx, dy, height: v.stage.clientHeight }, frameOf(v));
}

/**
 * The wheel, Ctrl with it and two fingers zoom toward the pointer or the middle of the fingers;
 * one finger or a drag slides the view, once it is zoomed in; a click opens. None of them moves
 * the instant looked at.
 */
function bindGestures(/** @type {any} */ v) {
  const root = v.root, fingers = new Map();
  let moved = false, spread = 0;
  const apart = () => { const [a, b] = [...fingers.values()]; return Math.hypot(a.x - b.x, a.y - b.y); };
  root.addEventListener('wheel', (/** @type {any} */ ev) => {
    ev.preventDefault(); ev.stopPropagation();
    zoomAt(v, Math.exp(ev.deltaY / 600), ev.clientX, ev.clientY);
  }, { passive: false });
  root.addEventListener('pointerdown', (/** @type {any} */ ev) => {
    ev.stopPropagation();
    if (!fingers.size) moved = false;
    fingers.set(ev.pointerId, { x: ev.clientX, y: ev.clientY });
    if (fingers.size === 2) { spread = apart(); moved = true; }
  });
  root.addEventListener('pointermove', (/** @type {any} */ ev) => {
    const last = fingers.get(ev.pointerId);
    if (!ev.buttons) {
      if (ev.pointerType === 'mouse') v.hover = columnUnder(v, ev);
      root.style.cursor = v.hover ? 'pointer' : '';
      return;
    }
    if (!last || (!moved && Math.hypot(ev.clientX - last.x, ev.clientY - last.y) < 6)) return;
    moved = true;
    fingers.set(ev.pointerId, { x: ev.clientX, y: ev.clientY });
    if (fingers.size > 1) {
      const now = apart(), [a, b] = [...fingers.values()];
      if (now > 0 && spread > 0) zoomAt(v, spread / now, (a.x + b.x) / 2, (a.y + b.y) / 2);
      spread = now;
    } else slideBy(v, ev.clientX - last.x, ev.clientY - last.y);
  });
  for (const end of ['pointerup', 'pointercancel', 'pointerleave']) {
    root.addEventListener(end, (/** @type {any} */ ev) => { fingers.delete(ev.pointerId); });
  }
  root.addEventListener('click', (/** @type {any} */ ev) => {
    ev.stopPropagation();
    if (moved) return;
    const id = columnUnder(v, ev), box = root.getBoundingClientRect(), share = (ev.clientX - box.left) / box.width;
    if (id) openSheet(v, id);
    else {
      const next = share < 0.17 ? v.order[1] : share > 0.83 ? v.order[2] : null;
      // the project brought in front is seen from the start
      if (next) { v.focus = next; v.view = { zoom: 1, x: 0, y: 0 }; }
    }
  });
}

/** Opens the sheet of the last session of a column. */
function openSheet(/** @type {any} */ v, /** @type {any} */ id) {
  const column = v.data.columns.find((/** @type {any} */ c) => c.id === id);
  const session = column && v.data.sessions.find((/** @type {any} */ s) => s.code === column.code);
  if (!session) return;
  v.hover = id;
  getSceneCtx().openOvSessionSheet(session.session_id);
}

/** The column of the standing project under the pointer. */
function columnUnder(/** @type {any} */ v, /** @type {any} */ ev) {
  const p = v.projects.get(v.focus), data = v.data;
  if (!p || !data) return '';
  const box = v.stage.getBoundingClientRect(), x = ev.clientX - box.left, y = ev.clientY - box.top;
  const on = (/** @type {any} */ q, /** @type {any} */ t) => {
    const s = new v.THREE.Vector3(q.x, heightOf(data, t), q.z).project(v.camera);
    return [(s.x + 1) / 2 * box.width, (1 - s.y) / 2 * box.height];
  };
  // a finger is wider than a pointer
  let found = '', near = matchMedia('(pointer: coarse)').matches ? 16 : 7;
  for (const c of data.columns) {
    const q = c.repo === v.focus && p.places.get(c.id);
    if (!q) continue;
    const top = on(q, Math.min(c.end, data.now)), foot = on(q, Math.max(c.born, data.now - data.reach));
    if (y < top[1] - 6 || y > foot[1] + 6) continue;
    const d = Math.abs(x - (top[0] + (foot[0] - top[0]) * (y - top[1]) / (foot[1] - top[1] || 1)));
    if (d < near) { near = d; found = c.id; }
  }
  return found;
}

/**
 * A session is born as a branch: a short line from the column that launched it; from one far
 * off, only its end, unless `whole`.
 */
function addBirth(/** @type {any} */ shape, /** @type {any} */ p, /** @type {any} */ c, /** @type {any} */ data, /** @type {any} */ color, /** @type {any} */ alpha, /** @type {any} */ width, /** @type {any} */ whole) {
  const up = c.launcher && data.codes.get(c.launcher);
  const from = up && up.id !== c.id && p.places.get(up.id), to = p.places.get(c.id);
  if (from && to && c.born > data.now - data.reach) {
    const share = whole ? 1 : Math.min(1, BRANCH / (Math.hypot(from.x - to.x, from.z - to.z) || 1));
    const start = { x: to.x + (from.x - to.x) * share, z: to.z + (from.z - to.z) * share };
    addBranch(shape, start, to, (c.born - data.base) / 1000, color, alpha, width);
  }
}

/** The lineage of the column under the pointer, lit. */
function buildLineage(/** @type {any} */ v, /** @type {any} */ p, /** @type {any} */ data, /** @type {any} */ tint) {
  const shape = emptyShape(), births = emptyShape(), color = inkOf(v, tint).lerp(inkOf(v, STRONG), 0.7);
  const ids = v.hover ? lineageOf(data.columns, data.codes, v.hover) : new Set();
  for (const c of data.columns) {
    const q = ids.has(c.id) && p.places.get(c.id);
    if (!q) continue;
    addBirth(births, p, c, data, color, 1, 9, true);
    const from = Math.max(c.born, data.now - data.reach), to = Math.min(c.end, data.now);
    const level = (/** @type {any} */ t) => ({ when: (t - data.base) / 1000, r: radiusOf(contextAt(c, t, data.now)) * 0.5, color, alpha: 0.8 });
    addColumn(shape, q.x, q.z, [level(from), level((from + to) / 2), level(to)]);
  }
  swap(v, p, 'lineage', shape, 'column');
  swap(v, p, 'kin', births, 'branch');
}

/** The meshes of one project: its columns, its veils and its slice. */
function projectOf(/** @type {any} */ v, /** @type {any} */ repo) {
  let p = v.projects.get(repo);
  if (!p) {
    p = { group: new v.THREE.Group(), dim: { value: 1 }, columns: '', links: '', lineage: '', slice: '', places: new Map(), placed: '' };
    v.scene.add(p.group);
    v.projects.set(repo, p);
  }
  return p;
}

function swap(/** @type {any} */ v, /** @type {any} */ p, /** @type {any} */ name, /** @type {any} */ shape, /** @type {any} */ kind) {
  const old = p.group.getObjectByName(name);
  if (old) { p.group.remove(old); old.geometry.dispose(); old.material.dispose(); }
  if (!shape.position.length) return;
  const mesh = faceMesh(v.THREE, shape, kind, v.uniforms, p.dim);
  mesh.name = name;
  mesh.renderOrder = name === 'columns' ? 1 : name === 'links' ? 2 : 3;
  p.group.add(mesh);
}

function buildColumns(/** @type {any} */ v, /** @type {any} */ p, /** @type {any} */ columns, /** @type {any} */ data, /** @type {any} */ tint) {
  const shape = emptyShape(), births = emptyShape(), { at, now, base } = data, strong = inkOf(v, STRONG), paper = inkOf(v, PAPER);
  const hue = inkOf(v, tint), seconds = (/** @type {any} */ ms) => (ms - base) / 1000;
  const list = [...columns].sort((a, b) => p.places.get(a.id).z - p.places.get(b.id).z);
  for (const c of list) {
    const from = Math.max(c.born, now - data.reach), to = Math.min(c.end, now);
    if (to <= from) continue;
    const lit = worksAt(c, at, now), here = presence(c, at), { x, z } = p.places.get(c.id);
    const color = lit ? deep(hue) : hue.clone().lerp(paper, 0.3);
    const level = (/** @type {any} */ t) => ({ when: seconds(t), r: radiusOf(contextAt(c, t, now)), color,
      alpha: (lit ? 0.92 - 0.3 * Math.max(0, (at - t) / REACH_MS) : 0.56 - 0.18 * Math.max(0, (at - t) / REACH_MS)) * here });
    const levels = [level(from)];
    for (let t = (Math.floor(from / SEG_MS) + 1) * SEG_MS; t < to; t += SEG_MS) levels.push(level(t));
    levels.push(level(to));
    addColumn(shape, x, z, levels);
    const ended = c.end <= now;
    addCap(shape, x, z, levels[levels.length - 1].r * (ended ? 1.25 : 1), seconds(to),
      lit ? hue.clone().lerp(strong, 0.3) : hue.clone().lerp(paper, ended ? 0.05 : 0.15), (ended ? 0.85 : lit ? 0.95 : 0.7) * here);
    addBirth(births, p, c, data, hue.clone().lerp(strong, 0.2), 0.34 * here, 7);
  }
  swap(v, p, 'columns', shape, 'column');
  swap(v, p, 'births', births, 'branch');
}

function buildLinks(/** @type {any} */ v, /** @type {any} */ p, /** @type {any} */ data) {
  const pale = emptyShape(), pc = inkOf(v, PALE);
  p.curves = new Map();
  p.gold = [];
  for (const link of veilsOf(data.messages.values(), data.codes, data.members)) {
    const to = p.places.get(link.to), from = link.from ? p.places.get(link.from) : null;
    if (!to || (link.from && !from) || link.at < data.now - data.reach) continue;
    const seed = (link.message % 9973) + link.to.length, wide = Math.min(30, 12 + 4 * Math.sqrt(link.count));
    const curve = linkCurve(from || SUN, to, seed, !link.from, wide);
    if (link.from) addLink(pale, curve, (link.at - data.base) / 1000, pc);
    else p.gold.push({ to, at: link.at });
    p.curves.set(link.message, { curve, at: link.at, human: !link.from });
  }
  swap(v, p, 'links', pale, 'link');
}

function buildSlice(/** @type {any} */ v, /** @type {any} */ p, /** @type {any} */ data) {
  const shape = emptyShape(), open = inkOf(v, OPEN), gold = inkOf(v, GOLD), when = (data.at - data.base) / 1000;
  for (const t of sliceOf(data.members, data.opened, data.messages.values(), data.at)) {
    const points = t.ids.map((id) => p.places.get(id)).filter(Boolean);
    if (!points.length || (points.length < 2 && !t.human)) continue;
    const hub = { x: points.reduce((s, q) => s + q.x, 0) / points.length, z: points.reduce((s, q) => s + q.z, 0) / points.length };
    for (const q of points) addLine(shape, hub, q, when, t.human ? gold : open, t.human ? 0.9 : 0.4, t.human ? 7 : 4);
    addCap(shape, hub.x, hub.z, t.human ? 28 : 18, when, t.human ? gold : open, 0.95);
  }
  swap(v, p, 'slice', shape, 'column');
}

/** A line of text at a point of the scene. */
function label(/** @type {any} */ v, /** @type {any} */ text, /** @type {any} */ point, /** @type {any} */ style) {
  const q = new v.THREE.Vector3(...point).project(v.camera), w = v.stage.clientWidth, hi = v.stage.clientHeight;
  const el = h('span', {}, text);
  el.style.cssText = `position:absolute;left:${(q.x + 1) / 2 * w}px;top:${(1 - q.y) / 2 * hi}px;transform:translate(-50%,-50%);white-space:nowrap;text-shadow:0 0 6px var(--face-ground);${style || ''}`;
  v.labels.append(el);
  return el;
}

function writeLabels(/** @type {any} */ v, /** @type {any} */ data) {
  v.labels.replaceChildren();
  const level = (/** @type {any} */ ms) => heightOf(data, ms);
  const p = v.projects.get(v.focus);
  if (!p) return;
  const title = label(v, v.focus.toUpperCase(), [0, 0, 0], `font-weight:700;font-size:28px;letter-spacing:.3em;color:${data.tints.get(v.focus)}`);
  title.style.left = '50%'; title.style.top = '66px';
  [1, 2].forEach((i) => {
    if (!v.order[i]) return;
    const side = label(v, v.order[i].toUpperCase(), [0, 0, 0], `letter-spacing:.2em;font-weight:600;opacity:.85;color:${data.tints.get(v.order[i])}`);
    standOver(v, data, v.order[i], side, level(data.now));
    side.style.opacity = String(0.85 * (REDUCED ? 1 : Math.min(1, (performance.now() - v.glided) / GLIDE_MS)));
  });
  // the hours, newest first, each clear of the one above
  let last = -1e9;
  const hi = v.stage.clientHeight;
  const screen = (/** @type {any} */ ms) => (1 - new v.THREE.Vector3(HOURS_X, level(ms), 0).project(v.camera).y) / 2 * hi;
  const marks = [data.at];
  for (let t = Math.floor(data.now / 1800000) * 1800000; t > data.now - data.reach; t -= 1800000) marks.push(t);
  for (const t of marks.sort((a, b) => b - a)) {
    const y = screen(t);
    if (t !== data.at && (y - last < 26 || Math.abs(y - screen(data.at)) < 26)) continue;
    last = y;
    label(v, fmtHM.format(new Date(t)), [HOURS_X, level(t), 0], t === data.at ? 'font:700 15px var(--mono);color:var(--face-strong)' : 'font:12px var(--mono);opacity:.6');
  }
  const sun = writeSun(v, data, p, level);
  writeNames(v, data, p, level(data.at), sun);
}

/** Puts the name of a project at the side above the middle of its columns. */
function standOver(/** @type {any} */ v, /** @type {any} */ data, /** @type {any} */ repo, /** @type {any} */ el, /** @type {any} */ height) {
  const p = v.projects.get(repo), w = v.stage.clientWidth, hi = v.stage.clientHeight;
  const all = data.columns.filter((/** @type {any} */ c) => c.repo === repo && p.places.has(c.id));
  const present = all.filter((/** @type {any} */ c) => !gone(c, data.now)), here = present.length ? present : all;
  if (!here.length) return;
  const tops = here.map((/** @type {any} */ c) => {
    const q = p.places.get(c.id);
    const s = new v.THREE.Vector3(q.x, height, q.z).multiply(p.group.scale).add(p.group.position).project(v.camera);
    return [(s.x + 1) / 2 * w, (1 - s.y) / 2 * hi];
  });
  const xs = tops.map((/** @type {number[]} */ t) => t[0]), half = el.offsetWidth / 2 + 8;
  el.style.left = `${Math.max(half, Math.min(w - half, (Math.min(...xs) + Math.max(...xs)) / 2))}px`;
  el.style.top = `${Math.max(110, Math.min(...tops.map((/** @type {number[]} */ t) => t[1])) - 28)}px`;
}

/** The sun of the human beside the trunk, a little above the slice, and what they said going
 * from it to whom they spoke to. Returns where it stands on screen. */
function writeSun(/** @type {any} */ v, /** @type {any} */ data, /** @type {any} */ p, /** @type {any} */ level) {
  const w = v.stage.clientWidth, hi = v.stage.clientHeight;
  const on = (/** @type {any} */ x, /** @type {any} */ y, /** @type {any} */ z) => { const s = new v.THREE.Vector3(x, y, z).project(v.camera); return [(s.x + 1) / 2 * w, (1 - s.y) / 2 * hi]; };
  const sun = on(SUN.x, level(data.at) + 90, SUN.z);
  const svg = (/** @type {any} */ tag, /** @type {any} */ attributes) => {
    const el = document.createElementNS('http://www.w3.org/2000/svg', tag);
    for (const [key, value] of Object.entries(attributes)) el.setAttribute(key, String(value));
    return el;
  };
  const layer = svg('svg', { width: w, height: hi });
  // the page refuses a style written as an attribute
  layer.style.cssText = 'position:absolute;inset:0';
  for (const said of p.gold || []) {
    const age = Math.abs(data.at - said.at) / 1000, faded = Math.max(0.3, Math.min(1, (8100 - age) / 3600));
    const near = Math.max(0, Math.min(1, (2100 - age) / 1500)), end = on(said.to.x, level(said.at), said.to.z);
    layer.append(svg('path', { d: `M${sun[0]} ${sun[1]}Q${(sun[0] + end[0]) / 2} ${Math.max(sun[1], end[1]) + 26} ${end[0]} ${end[1]}`,
      fill: 'none', stroke: GOLD, 'stroke-width': 1 + 2 * near, opacity: (0.25 + 0.65 * near) * faded * (said.at > data.at ? 0.4 : 1) }));
  }
  const glow = svg('radialGradient', { id: 'face-sun' });
  for (const [offset, color, opacity] of [[0, SUN_CORE, 1], [0.3, GOLD, 1], [1, GOLD, 0]]) {
    glow.append(svg('stop', { offset, 'stop-color': color, 'stop-opacity': opacity }));
  }
  layer.append(glow, svg('circle', { cx: sun[0], cy: sun[1], r: 24, fill: 'url(#face-sun)' }));
  v.labels.prepend(layer);
  label(v, data.human || '', [SUN.x, level(data.at) + 90, SUN.z], `color:${GOLD};margin-top:30px`);
  return sun;
}

/** The names of those at work with the most in mind, each right above its column. */
function writeNames(/** @type {any} */ v, /** @type {any} */ data, /** @type {any} */ p, /** @type {any} */ height, /** @type {any} */ sun) {
  const w = v.stage.clientWidth, hi = v.stage.clientHeight;
  const on = (/** @type {any} */ q) => { const s = new v.THREE.Vector3(q.x, height, q.z).project(v.camera); return [(s.x + 1) / 2 * w, (1 - s.y) / 2 * hi]; };
  const named = data.columns.filter((/** @type {any} */ c) => c.repo === v.focus && p.places.has(c.id) && worksAt(c, data.at, data.now))
    .sort((/** @type {any} */ a, /** @type {any} */ b) => contextAt(b, data.at, data.now) - contextAt(a, data.at, data.now)).slice(0, NAMES);
  const hovered = v.hover && data.columns.find((/** @type {any} */ c) => c.id === v.hover);
  if (hovered && !named.includes(hovered) && p.places.has(hovered.id)) named.push(hovered);
  if (!named.length) return;
  const at = named.map((/** @type {any} */ c) => ({ c, s: on(p.places.get(c.id)) })).sort((/** @type {any} */ a, /** @type {any} */ b) => a.s[1] - b.s[1]);
  // above every column of the shape, not only the named ones
  const shape = data.columns.filter((/** @type {any} */ c) => c.repo === v.focus && p.places.has(c.id) && !gone(c, data.now));
  const top = Math.max(96 + 20 * (named.length - 1), Math.min(...shape.map((/** @type {any} */ c) => on(p.places.get(c.id))[1])) - 30);
  // the sun and its name are taken already
  /** @type {{x: number, y: number, half: number}[]} */ const taken = [{ x: sun[0], y: sun[1], half: 30 }, { x: sun[0], y: sun[1] + 30, half: 40 }];
  for (const { c, s } of at) {
    const name = h('span', {}, c.name.slice(0, 28)), tie = h('div');
    name.style.cssText = 'position:absolute;white-space:nowrap;color:var(--face-strong);background:color-mix(in srgb,var(--face-ground) 80%,transparent);padding:0 5px;border-radius:4px;z-index:1;transform:translate(-50%,-50%)';
    v.labels.append(tie, name);
    const half = name.offsetWidth / 2 + 5;
    let y = top;
    // a name stays above its column and climbs until it is clear of the others
    while (taken.some((t) => Math.abs(t.y - y) < 19 && Math.abs(t.x - s[0]) < t.half + half)) y -= 20;
    taken.push({ x: s[0], y, half });
    name.style.left = `${s[0]}px`;
    name.style.top = `${y}px`;
    tie.style.cssText = `position:absolute;left:${s[0]}px;top:${y + 9}px;width:1px;height:${Math.max(0, s[1] - y - 9)}px;background:var(--face-tie)`;
  }
}

/** The drops of the messages on their way, along their veils. */
function writeDrops(/** @type {any} */ v, /** @type {any} */ data) {
  const p = v.projects.get(v.focus), clock = performance.now();
  let any = false;
  for (const m of data.messages.values()) {
    const way = p?.curves?.get(m.id), share = way ? (clock - (m.sentAt ?? -1e9)) / DROP_MS : 2;
    if (share < 0 || share >= 1) continue;
    any = true;
    const q = way.curve(share, 0.5), before = way.curve(Math.max(0, share - 0.08), 0.5);
    const y = heightOf(data, way.at);
    const project = (/** @type {any} */ s) => { const r = new v.THREE.Vector3(s[0], y + s[1], s[2]).project(v.camera); return [(r.x + 1) / 2 * v.stage.clientWidth, (1 - r.y) / 2 * v.stage.clientHeight]; };
    const head = project(q), tail = project(before), long = Math.max(12, Math.hypot(head[0] - tail[0], head[1] - tail[1]));
    const drop = h('i', { class: 'face-drop' });
    drop.style.cssText = `position:absolute;left:${head[0] - long}px;top:${head[1] - 3}px;width:${long}px;height:6px;border-radius:0 3px 3px 0;transform-origin:100% 50%;`
      + `transform:rotate(${Math.atan2(head[1] - tail[1], head[0] - tail[0])}rad);background:linear-gradient(90deg,transparent,${way.human ? GOLD : 'var(--face-strong)'});filter:drop-shadow(0 0 5px ${way.human ? GOLD : 'var(--face-strong)'})`;
    v.labels.append(drop);
  }
  return any;
}

/**
 * Each frame: shows the face view of this instant, opening it if needed.
 *
 * @param {{THREE: any, host: HTMLElement, at: number, now: number, sessions: any[], threads: any[],
 *   messages: Map<number, any>, opened: Map<number, any>, contexts: Map<string, Map<number, number>>,
 *   tints: Map<string, string>,
 *   human: string, stamp: string, fail: (error: unknown) => void}} input
 */
export function drawFace(input) {
  const theme = paletteScene().version;
  if (view && (view.root.parentNode !== input.host || view.theme !== theme)) closeFace();
  if (!view) readInks();
  const v = view || (view = open(input.THREE, input.host, input.fail));
  v.theme = theme;
  const w = input.host.clientWidth, hi = Math.max(1, input.host.clientHeight - FOOT), size = `${w}x${hi}`;
  if (size !== v.size) {
    v.size = size;
    v.renderer.setSize(w, hi);
    v.camera.aspect = w / Math.max(1, hi);
    v.camera.updateProjectionMatrix();
  }
  const base = Math.floor(input.now / 3600000) * 3600000 - REACH_MS, atStep = Math.floor(input.at / 30000);
  // with reduced motion, nothing glides nor flies
  const glide = REDUCED ? 1 : Math.min(1, (performance.now() - v.glided) / GLIDE_MS);
  const signature = `${size}|${v.view.zoom}|${v.view.x}|${v.view.y}|${v.hover}|${atStep}|${Math.floor(input.now / 30000)}|${input.stamp}|${input.messages.size}|${v.focus}`;
  const moving = glide < 1 || !REDUCED && [...input.messages.values()].some((m) => performance.now() - (m.sentAt ?? -1e9) < DROP_MS + 100);
  if (signature === v.drawn && !moving) return;
  const rebuild = signature !== v.drawn;
  v.drawn = signature;

  let data = v.data;
  if (rebuild) {
    const columns = withContext(columnsOf(input.sessions), input.contexts), codes = byCode(columns);
    const talk = talkOf(input.threads, input.messages.values(), codes);
    const busy = new Map(), reach = reachOf(input.at, input.now);
    for (const c of columns) if (shownOfProject([c], c.repo, input.now, reach).length) busy.set(c.repo, (busy.get(c.repo) || 0) + (c.busy ? 100 : 1));
    const repos = [...busy.keys()].filter(Boolean).sort((a, b) => busy.get(b) - busy.get(a));
    if (!busy.has(v.focus)) v.focus = repos[0] || '';
    const i = repos.indexOf(v.focus), n = repos.length;
    let order = [v.focus, n > 2 ? repos[(i + n - 1) % n] : null, n > 1 ? repos[(i + 1) % n] : null];
    const back = input.now - input.at > 60000;
    if (back && v.order[0] === v.focus && v.order.every((/** @type {any} */ r, /** @type {number} */ k) => (r ? busy.has(r) : !order[k]))) order = v.order;
    if (order.join() !== v.order.join()) { v.was = v.order; v.glided = v.order.length ? performance.now() : 0; }
    v.order = order;
    data = v.data = { ...input, columns, codes, ...talk, base, reach };
    for (const [repo, p] of v.projects) p.group.visible = order.includes(repo) || v.was?.includes(repo);
    for (const repo of order.filter(Boolean)) {
      const p = projectOf(v, repo), here = shownOfProject(columns, repo, input.now, reach);
      const placed = here.map((c) => `${c.id}${gone(c, input.now) ? '-' : ''}`).join();
      const shape = shapeOf(columns, repo, input.now), seats = shape.map((c) => c.id).join();
      // the shape is seated again only when it changes; the others take their places behind it
      if (seats !== p.seats) { p.seats = seats; p.shape = facePlaces(shape, talk.members, talk.said, input.now); }
      if (placed !== p.placed) {
        p.placed = placed;
        p.places = new Map([...behindPlaces(here.filter((c) => !p.shape.has(c.id))), ...p.shape]);
      }
      const hour = Math.floor(input.at / (30 * 60000));
      const measured = here.reduce((n, c) => n + (c.fine?.length || 0), 0);
      const key = `${placed}|${data.reach}|${measured}|${hour}|${Math.floor(input.now / 60000)}|${base}|${here.map((c) => (c.busy ? 1 : 0)).join('')}|${input.tints.get(repo)}`;
      if (key !== p.columns) { p.columns = key; buildColumns(v, p, here, data, input.tints.get(repo) || PLAIN); }
      const links = `${placed}|${data.reach}|${input.messages.size}|${base}`;
      if (links !== p.links) { p.links = links; buildLinks(v, p, data); }
      const lineage = `${placed}|${data.reach}|${repo === v.focus ? v.hover : ''}|${base}`;
      if (lineage !== p.lineage) { p.lineage = lineage; if (repo === v.focus) buildLineage(v, p, data, input.tints.get(repo) || PLAIN); }
      const slice = `${placed}|${atStep}|${input.messages.size}`;
      if (slice !== p.slice) { p.slice = slice; buildSlice(v, p, data); }
    }
  }
  if (!data) return;
  Object.assign(data, { at: input.at, now: input.now });
  v.uniforms.uReach.value = data.reach / 1000;
  v.uniforms.uAt.value = (input.at - data.base) / 1000;
  v.uniforms.uNow.value = (input.now - data.base) / 1000;
  const ease = glide * glide * (3 - 2 * glide);
  v.order.forEach((/** @type {any} */ repo, /** @type {any} */ slot) => {
    const p = repo && v.projects.get(repo);
    if (!p) return;
    // a newcomer slides in with a turn of the ring, and fades in where the ring stays
    const to = STANDS[slot], from = STANDS[v.was?.indexOf(repo) ?? -1] || (v.was?.[0] === v.order[0] ? { ...to, dim: 0 } : { ...to, x: to.x * 2 });
    const mix = (/** @type {'x'|'z'|'dim'|'scale'} */ key) => from[key] + (to[key] - from[key]) * ease;
    p.group.position.set(mix('x'), 0, mix('z'));
    p.group.scale.set(mix('scale'), 1, mix('scale'));
    p.dim.value = mix('dim');
  });
  // one that left fades where it stood
  (v.was || []).forEach((/** @type {any} */ repo, /** @type {any} */ slot) => {
    const p = repo && !v.order.includes(repo) && v.projects.get(repo);
    if (!p) return;
    p.dim.value = STANDS[slot].dim * (1 - ease);
    p.group.visible = ease < 1;
  });
  // the view dips at the present, for the slice to open, and straightens going back
  const dip = Math.max(0.5, 1 - (input.now - input.at) / (6 * 3600000));
  // the camera keeps its line of sight as the view zooms and slides: its middle is where the view stands
  const { x, y, zoom } = v.view, away = distanceOf(v.camera.aspect) * zoom;
  v.camera.position.set(x, LOOK_Y + y + away * (0.1 + 0.2 * dip) - FACE_HEIGHT * 0.08 * zoom, away);
  // the forest sits low on the screen: the names stand above it
  v.camera.lookAt(x, LOOK_Y + y, 0);
  v.camera.updateMatrixWorld();
  v.renderer.render(v.scene, v.camera);
  writeLabels(v, data);
  if (!REDUCED) writeDrops(v, data);
}
