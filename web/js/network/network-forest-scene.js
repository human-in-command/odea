// @ts-check

import { currentAppLanguage, tp } from '../i18n/i18n-pure.js';
import { motionMs, ZOOM_EASE_MS } from './network-view-gestures-pure.js';
import {
  approachInstant, bandMove, bandShift, DISTANCE, easeToFrame, eyeOf, FLY_EASE_MS, flyStep, HOME, homeTarget,
  hourCandidates, hourStep, hourTicks, INSTANT_EASE_MS, levelOf, rayToPlane, clamp, UNIT, zoomAround, zoomStep,
} from './network-forest-camera-pure.js';
import { focusStep, forestStepActive, viewShown } from './network-forest-look-pure.js';
import { frameOfChoice, pickAt, screenOf } from './network-forest-picking.js';
import { cacheLifetimeMinutes } from './network-signs-pure.js';
import { hourLabel, zoneOffsetMs } from './network-forest-data-pure.js';
import { bindCamera } from './network-forest-gestures.js';
import { REDUCED } from './network-palette.js';
import { buildColumnsMesh, chainsOf, columnStates, rgbOfHex } from './network-forest-columns-pure.js';
import { livesOf, periodStartOf } from './network-forest-model-pure.js';
import { adoptPlaces, placesOfText, placesStep, placesToText, placingOf, scaleForestPlaces } from './network-forest-kept-places-pure.js';
import { disposeColumns, makeColumns, setColumns, setInstant, setStates } from './network-forest-columns.js';
import { activity } from './network-forest-activity.js';
import { disposeMessages, frameMessages, setChoice } from './network-forest-messages.js';
import { messagesStamp } from './network-forest-messages-pure.js';
import { disposeHeads } from './network-forest-heads.js';
import { makeNames } from './network-forest-names.js';
import { linksOf } from './network-forest-choice-pure.js';
import { columnLit, filterSignature, keptColumnRoots, keptPick } from './network-forest-filter-pure.js';
import { buildMessagesOf, headsFrame, namesFrame, worksByRepo } from './network-forest-frame.js';
export { NAME_RETURN_WAIT_MS } from './network-view-names-pure.js';
import { lives } from './network-forest-time.js';
import { disposeNeuralForest } from './network-forest-neural.js';
import { makeNeuralHud } from './network-forest-neural-hud.js';
import { applyForestConfigure, applyThreadsMode, frameNeuralLayer, initNeuralState, neuralLinksAt, rebuildNeuralModel, renderNeuralBackdrop } from './network-forest-neural-frame.js';
import { FOREST_COLUMN_GAP, forestHomeDistance, forestSkyTarget, forestSpanOf, separateProjectIslands } from './network-forest-neural-pure.js';

/** @type {any} */
let view = null;

const PLACES_KEY = 'odea_forest_new_lineages_v2';
const GAP = FOREST_COLUMN_GAP;
const RESIDE_MS = 500;
const MINUTE = 60000;
const BUILD_MS = 5 * MINUTE;

/** @returns {string} */
function groundColor() {
  return getComputedStyle(document.documentElement).getPropertyValue('--view-ground').trim() || 'black';
}

/** @param {any} THREE @returns {any} */
function clearColor(THREE) {
  const color = new THREE.Color();
  if (typeof color.setStyle === 'function') color.setStyle(groundColor(), THREE.LinearSRGBColorSpace);
  else return new THREE.Color(groundColor());
  return color;
}

/**
 * @param {any} model
 * @param {number} minute
 * @returns {string}
 */
function modelStamp(model, minute) {
  if (!model) return '';
  const bucket = Math.floor(minute / BUILD_MS);
  const sessions = (model.sessions || []).map((/** @type {any} */ s) =>
    `${s?.code},${s?.state},${s?.ended_at ?? ''},${s?.hibernated ? 1 : 0},${s?.level ?? ''},${s?.work_half_hours?.length ?? 0},`
    + `${model.works?.get(s?.code) ? 1 : 0},${model.contexts?.get(s?.code)?.size ?? 0},${activity.get(s?.code)?.length ?? 0},${model.tints?.get(s?.repo) ?? ''}`).join(';');
  const msgs = model.messages ? messagesStamp(model.messages.values()) : '';
  return `${minute}|${bucket}|${model.light ? 1 : 0}|${model.crown ? 1 : 0}|${model.lives ?? ''}:${lives.size}|`
    + `${model.note ?? ''}|${filterSignature(model.keptSessions ?? null)}|${model.threads?.size ?? 0}|${sessions}|${msgs}`;
}


/**
 * @param {any} v
 */
function resize(v) {
  const w = v.root.clientWidth, h = v.root.clientHeight;
  if (w < 1 || h < 1 || `${w}x${h}` === v.size) return;
  v.size = `${w}x${h}`;
  v.width = w;
  v.height = h;
  v.renderer.setSize(w, h);
  v.camera.aspect = w / h;
  v.camera.updateProjectionMatrix();
}

/**
 * @param {any} v
 * @param {number} now
 * @param {number} focusY
 */
function drawHours(v, now, focusY) {
  const s = v.state;
  const lang = currentAppLanguage();
  const pixels = Math.abs(screenOf(v, s.x, s.y, s.z).y - screenOf(v, s.x, s.y + 100, s.z).y) / 100;
  const step = hourStep(pixels);
  const nowY = screenOf(v, s.x, focusY, s.z).y;
  const ticks = hourTicks(hourCandidates(v.first, s.at, step, now, zoneOffsetMs(now)), (m) => screenOf(v, s.x, levelOf(m), s.z).y, nowY, v.height);
  const kept = new Set();
  for (const tick of ticks) {
    let el = v.ticks.get(tick.minute);
    if (!el) {
      el = document.createElement('span');
      el.className = 'forest-new-hour';
      v.labels.append(el);
      v.ticks.set(tick.minute, el);
    }
    const text = hourLabel(tick.minute, now, lang);
    if (el.textContent !== text) el.textContent = text;
    el.style.top = `${tick.y}px`;
    kept.add(tick.minute);
  }
  for (const [minute, el] of v.ticks) {
    if (kept.has(minute)) continue;
    el.remove();
    v.ticks.delete(minute);
  }
  const text = `${hourLabel(Math.round(s.at), now, lang)} —`;
  if (v.instantEl.textContent !== text) v.instantEl.textContent = text;
  v.instantEl.style.top = `${nowY}px`;
}

/**
 * @param {any} v
 * @param {number} minute the present minute, in milliseconds
 */
function updateInstant(v, minute) {
  const s = v.state;
  setInstant(v.columnsView, levelOf(s.at), s.d, ((v.builtAt - minute) / MINUTE) * UNIT);
  const seconds = Math.round(s.at * 60);
  const key = `${seconds}|${minute}|${v.columnsEpoch}|${v.choiceKey}|${v.filterKey || ''}`;
  if (key === v.statesKey) return;
  v.statesKey = key;
  const links = linksAt(v, minute + seconds * 1000);
  const hasChoice = v.currentChoice !== null;
  setStates(v.columnsView, columnStates(v.columns, minute + seconds * 1000, minute, (code) => v.colour.get(code) ?? null,
    (root) => columnLit(root, links.people.get(root) ?? 0, v.keptColumns ?? null, hasChoice)));
}

/**
 * @param {any} v
 * @param {number} now
 * @returns {boolean} whether another frame is needed
 */
function step(v, now) {
  const s = v.state;
  const dt = v.last ? now - v.last : 16;
  v.last = now;
  v.needsDraw = false;
  s.goal = clamp(s.goal, v.first, 0);
  if (s.fly) {
    const next = flyStep(s, s.fly.home ? homeTarget(s.at, v.homeDistance) : s.fly, dt, motionMs(REDUCED, FLY_EASE_MS));
    Object.assign(s, next.camera);
    if (next.arrived) s.fly = null;
  }
  if ((s.pick ?? null) !== v.focus) {
    v.focus = s.pick ?? null;
    s.frameTo = v.focus === null ? null : frameOfChoice(v, v.focus);
  }
  if (s.frameTo && easeToFrame(s, s.frameTo, dt, motionMs(REDUCED, FLY_EASE_MS))) s.frameTo = null;
  const focusY = levelOf(s.at);
  if (s.zoomLeft !== 0) {
    const z = zoomStep(s.d, s.zoomLeft, dt, motionMs(REDUCED, ZOOM_EASE_MS));
    Object.assign(s, zoomAround(s, s.zoomPivot || { x: s.x, y: focusY, z: s.z }, z.factor, focusY));
    s.d = z.distance;
    s.zoomLeft = z.left;
    if (!z.left) s.zoomPivot = null;
  }
  s.at = approachInstant(s.at, s.goal, dt, motionMs(REDUCED, INSTANT_EASE_MS));
  resize(v);
  placeCamera(v);
  const p = screenOf(v, s.x, levelOf(s.at), s.z).y / v.height;
  const shift = bandShift(p);
  if (shift !== 0) {
    const px = (screenOf(v, s.x, s.y, s.z).y - screenOf(v, s.x, s.y + 100, s.z).y) / 100;
    if (Math.abs(px) > 1e-6) {
      bandMove(s, s.frameTo, shift * v.height / px);
    }
  }
  placeCamera(v);
  const minute = Math.floor(Date.now() / MINUTE) * MINUTE;
  const buildAt = Math.floor(Date.now() / BUILD_MS) * BUILD_MS;
  if (v.model && (v.modelDirty || buildAt !== v.builtAt) && (v.built === -Infinity || now - v.built >= RESIDE_MS)) {
    v.built = now;
    v.modelDirty = false;
    buildModel(v, buildAt);
  }
  updateInstant(v, minute);
  const atMs = minute + s.at * MINUTE;
  const atY = levelOf(s.at);
  if (v.msg && v.msg.group.visible) frameMessages(v.msg, { atMs, at: atY, dist: s.d, width: v.width, height: v.height,
    focus: v.fk, dt, reduced: REDUCED, works: worksByRepo(v, atMs, minute), linked: linksAt(v, atMs).threads });
  if (v.model) headsFrame(v, atMs, atY, minute, linksAt);
  focusFrame(v, dt, s.pick ?? v.hoverPick ?? null);
  if (v.neural && v.model) frameNeuralLayer(v, atMs, atY, minute, now);
  const active = forestStepActive({
    flying: !!s.fly, framing: !!s.frameTo, zooming: s.zoomLeft !== 0, instantMoving: s.at !== s.goal,
    focusMoving: v.fk !== ((s.pick ?? v.hoverPick) ? 1 : 0), dosageMoving: !!(v.msg && v.msg.group.visible && v.msg.dose !== v.msg.goal),
    dirty: v.needsDraw || v.modelDirty,
  });
  if (!active) v.names.layAt = -Infinity;
  if (v.model) namesFrame(v, atMs, atY, s, minute, linksAt);
  renderNeuralBackdrop(v);
  v.renderer.render(v.scene, v.camera);
  drawHours(v, minute, atY);
  return active;
}

/**
 * @param {any} v
 */
function placeCamera(v) {
  const e = eyeOf(v.state);
  v.camera.position.set(e.x, e.y, e.z);
  v.camera.lookAt(v.state.x, v.state.y, v.state.z);
  v.camera.updateMatrixWorld(true);
}


/**
 * @param {any} v
 * @param {number} dt
 * @param {string | null} pick the chosen object
 */
function focusFrame(v, dt, pick) {
  const target = pick ? 1 : 0;
  v.fk = focusStep(v.fk, target, dt, REDUCED);
  const choice = pick === null ? null : pick.startsWith('thread:') ? { thread: Number(pick.slice(7)), root: null } : { thread: null, root: pick };
  const key = pick === null ? '' : pick;
  if (key !== v.choiceKey) {
    v.choiceKey = key;
    v.currentChoice = choice;
    if (v.msg) setChoice(v.msg, choice ?? { thread: null, root: null });
  }
  if (v.columnsView) v.columnsView.shared.uFocus.value = v.fk;
  if (v.heads) v.heads.uniforms.uFocus.value = v.fk;
}

/**
 * @param {any} v
 * @param {number} atMs the instant looked at
 * @returns {import('./network-forest-choice-pure.js').Links} the links of the choice at the instant
 */
function linksAt(v, atMs) {
  if (v.neural) return neuralLinksAt(v, atMs);
  return linksOf(v.currentChoice || { thread: null, root: null }, v.msg ? v.msg.threads : [], atMs);
}

/**
 * @param {any} v
 * @param {number} x
 * @param {number} y
 * @returns {{ x: number, y: number, z: number } | null} the ground point under a pixel of the screen
 */
function pointAt(v, x, y) {
  const r = v.root.getBoundingClientRect();
  const ndc = new v.THREE.Vector3(((x - r.left) / r.width) * 2 - 1, -((y - r.top) / r.height) * 2 + 1, 0.5).unproject(v.camera);
  const origin = v.camera.position;
  const direction = ndc.sub(origin).normalize();
  return rayToPlane(origin, direction, levelOf(v.state.at));
}

/**
 * @param {any} THREE
 * @param {HTMLElement} host
 * @param {(error: unknown) => void} fail
 * @returns {any}
 */
function newView(THREE, host, fail) {
  const root = document.createElement('div');
  root.className = 'forest-new';
  const renderer = new THREE.WebGLRenderer({ antialias: true });
  renderer.setPixelRatio(Math.min(2, devicePixelRatio));
  renderer.outputColorSpace = THREE.LinearSRGBColorSpace;
  renderer.setClearColor(clearColor(THREE), 1);
  const labels = document.createElement('div');
  labels.className = 'forest-new-hours';
  const sky = document.createElement('button');
  sky.type = 'button';
  sky.className = 'forest-new-sky';
  sky.textContent = tp('net.forest_from_above');
  const note = document.createElement('p');
  note.className = 'forest-new-note';
  note.hidden = true;
  note.setAttribute('role', 'status');
  /** @type {any} */
  const v = {
    THREE, root, renderer, labels, sky, scene: new THREE.Scene(), camera: new THREE.PerspectiveCamera(36, 1, 8, 45000),
    state: { ...HOME, at: 0, goal: 0, fly: null, frameTo: null, zoomLeft: 0, zoomPivot: null, pick: null },
    first: -840, ticks: new Map(), frame: 0, last: 0, size: '', width: 1, height: 1, fail, unbind: () => {}, running: false, note,
  };
  v.columnsView = makeColumns(THREE);
  v.columnsView.group.visible = false;
  v.scene.add(v.columnsView.group);
  v.columns = [];
  v.colour = new Map();
  v.builtAt = Math.floor(Date.now() / BUILD_MS) * BUILD_MS;
  v.focus = null;
  v.signature = '';
  v.columnsEpoch = 0;
  v.statesKey = '';
  v.instantEl = document.createElement('span');
  v.instantEl.className = 'forest-new-instant';
  labels.append(v.instantEl);
  v.model = null;
  v.built = -Infinity;
  v.modelStamp = '';
  v.modelDirty = false;
  v.needsDraw = true;
  v.renderedOnce = false;
  v.homeDistance = HOME.d;
  v.cameraMoved = false;
  v.lastNote = null;
  v.places = placesOfText(localStorage.getItem(PLACES_KEY));
  v.savedPlaces = placesToText(v.places);
  v.names = makeNames(root);
  v.fk = 0;
  v.currentChoice = null;
  v.choiceKey = null;
  v.keptColumns = null;
  v.filterKey = '';
  v.modelFilterKey = '';
  v.heads = null;
  root.append(renderer.domElement, labels, note);
  const neuralHooks = initNeuralState(v, sky, () => askDraw(v), pickAt, makeNeuralHud);
  const unbindCam = bindCamera(root, v.state, {
    aim: (x, y) => pointAt(v, x, y),
    height: () => v.height,
    play: () => /** @type {HTMLElement | null} */ (document.querySelector('#ov-frise .ov-reading'))?.click(),
    pinch: (ratio, x, y) => {
      const s = v.state, focusY = levelOf(s.at);
      const d = clamp(s.d * ratio, DISTANCE.min, DISTANCE.max);
      Object.assign(s, zoomAround(s, pointAt(v, x, y) || { x: s.x, y: focusY, z: s.z }, d / s.d, focusY));
      s.d = d;
      s.fly = null;
      s.frameTo = null;
    },
    shown: () => viewShown(root),
    wake: () => { v.cameraMoved = true; askDraw(v); },
    ...neuralHooks,
  });
  const onResize = () => askDraw(v);
  const ro = typeof ResizeObserver === 'function' ? new ResizeObserver(onResize) : null;
  ro?.observe(root);
  window.addEventListener('resize', onResize);
  v.unbind = () => { unbindCam(); ro?.disconnect(); window.removeEventListener('resize', onResize); };
  sky.addEventListener('click', () => {
    v.cameraMoved = true;
    v.state.fly = forestSkyTarget(v.state, levelOf(v.state.at), v.forestSpan || 0, v.homeDistance);
    v.state.frameTo = null;
    askDraw(v);
  });
  renderer.domElement.addEventListener('webglcontextlost', () => { if (view === v) fail(new Error('context lost')); });
  host.append(root);
  askDraw(v);
  return v;
}

/**
 * @param {any} v
 */
function askDraw(v) {
  if (view !== v || v.running) return;
  v.running = true;
  v.frame = requestAnimationFrame((now) => tick(v, now));
}

/**
 * @param {any} v
 * @param {number} now
 */
function tick(v, now) {
  if (view !== v) return;
  v.running = false;
  if (!viewShown(v.root)) {
    v.last = 0;
    return;
  }
  let again = false;
  try {
    again = step(v, now);
    v.renderedOnce = true;
  } catch (error) {
    v.fail(error);
    return;
  }
  if (again) askDraw(v);
  else v.last = 0;
}

/** @param {HTMLElement} el @param {string | null} key */
function setNote(el, key) {
  el.hidden = !key;
  el.classList.toggle('forest-new-note-centre', key === 'net.forest_empty_none');
  const text = key ? tp(key) : '';
  if (el.textContent !== text) el.textContent = text;
}

/** @param {HTMLElement} host @param {string | null} key */
export function setHostNote(host, key) {
  const el = /** @type {HTMLElement | null} */ (host.querySelector(':scope > .forest-new-note'));
  if (!key) {
    el?.remove();
    return;
  }
  const note = el || document.createElement('p');
  if (!el) {
    note.className = 'forest-new-note forest-new-note-host';
    note.setAttribute('role', 'status');
    host.append(note);
  }
  setNote(note, key);
}

/**
 * @param {{ THREE: any, host: HTMLElement, first: number, fail: (error: unknown) => void, model?: any }} input
 * @returns {boolean}
 */
export function frameForestNew(input) {
  if (view && view.root.parentNode !== input.host) closeForestNew();
  if (!view) {
    try {
      view = newView(input.THREE, input.host, input.fail);
    } catch (error) {
      input.fail(error);
      return false;
    }
    document.documentElement.classList.add('forest-new-on');
  }
  if (view.first !== input.first) {
    view.first = input.first;
    view.needsDraw = true;
  }
  const minute = Math.floor(Date.now() / MINUTE) * MINUTE;
  const atMs = input.model?.atMs;
  if (Number.isFinite(atMs)) {
    const nextGoal = clamp((atMs - minute) / MINUTE, input.first, 0);
    if (nextGoal !== view.state.goal) {
      view.state.goal = nextGoal;
      view.needsDraw = true;
    }
  }
  view.model = input.model || null;
  const nextModelFilter = filterSignature(input.model?.keptSessions ?? null);
  if (nextModelFilter !== view.modelFilterKey) {
    view.modelFilterKey = nextModelFilter;
    view.built = -Infinity;
    view.modelDirty = true;
    view.needsDraw = true;
    view.names.layAt = -Infinity;
  }
  const stamp = modelStamp(view.model, minute);
  if (stamp !== view.modelStamp) {
    view.modelStamp = stamp;
    view.modelDirty = true;
    view.needsDraw = true;
  }
  const light = !!input.model?.light;
  if (view.clearLight !== light) {
    view.clearLight = light;
    view.renderer.setClearColor(clearColor(view.THREE), 1);
    view.needsDraw = true;
  }
  const nextNote = input.model?.note ?? null;
  if (nextNote !== view.lastNote) {
    view.lastNote = nextNote;
    setNote(view.note, nextNote);
    view.needsDraw = true;
  }
  if (!view.renderedOnce || view.needsDraw || view.modelDirty) askDraw(view);
  return true;
}

/**
 * @param {any} v
 * @param {number} nowMs the instant the geometry is built for: five-minute steps, see updateInstant
 */
function buildModel(v, nowMs) {
  v.builtAt = nowMs;
  const m = v.model;
  /** @type {Map<string, any>} */
  const sorted = new Map();
  const readers = {
    contextOf: (/** @type {string} */ code) => {
      if (!sorted.has(code)) sorted.set(code, [...(m.contexts.get(code) || new Map())].sort((a, b) => a[0] - b[0]));
      return sorted.get(code);
    },
    activityOf: (/** @type {string} */ code) => activity.get(code) || [],
    lifetimeOf: (/** @type {string} */ type) => cacheLifetimeMinutes(type),
    worksOf: (/** @type {string} */ code) => m.works.get(code) === true,
  };
  const chains = chainsOf(livesOf(m.sessions, lives, readers));
  const lineageOf = new Map();
  for (const chain of chains) for (const l of chain) lineageOf.set(l.code, chain[0].code);
  const newcomers = chains.map((chain) => ({ id: chain[0].code, launcherId: lineageOf.get(chain[0].sess.live_launcher_code) ?? null }));
  /** @type {Map<string, { x: number, z: number }>} */
  const fallback = new Map();
  for (const chain of chains) {
    const place = chain.map((l) => m.fallback.get(l.code)).find((p) => p);
    if (place) fallback.set(chain[0].code, place);
  }
  const placing = placingOf(m.crown, m.lives);
  v.places = adoptPlaces(v.places, chains.map((chain) => chain.map((l) => l.code)));
  if (v.state.pick) v.state.pick = lineageOf.get(v.state.pick) ?? v.state.pick;
  const scaledFallback = scaleForestPlaces(fallback, GAP);
  const step = placesStep(v.places, placing, newcomers, scaledFallback, GAP);
  v.places = step.kept;
  const repoByRoot = new Map(chains.map((chain) => [chain[0].code, chain[0].sess?.repo || '']));
  v.shownPlaces = separateProjectIslands(step.shown, repoByRoot);
  const text = placesToText(v.places);
  if (placing.save && text !== v.savedPlaces) {
    localStorage.setItem(PLACES_KEY, text);
    v.savedPlaces = text;
  }
  const columns = [];
  for (const chain of chains) {
    const place = v.shownPlaces.get(chain[0].code);
    if (place) columns.push({ chain, place });
  }
  /** @type {Map<string, [number, number, number] | null>} */
  const colour = new Map();
  for (const { chain } of columns) {
    for (const l of chain) {
      const hex = m.tints.get(l.sess.repo);
      if (hex) colour.set(l.code, rgbOfHex(hex));
    }
  }
  const from = periodStartOf(nowMs, v.first, BUILD_MS);
  v.colour = colour;
  if (v.columnsView.light !== !!m.light) {
    disposeColumns(v.columnsView);
    v.scene.remove(v.columnsView.group);
    v.columnsView = makeColumns(v.THREE, !!m.light);
    v.scene.add(v.columnsView.group);
    v.signature = '';
  }
  const signature = `${nowMs}|${from}|${m.light ? 1 : 0}|${columns.map(({ chain, place }) => `${chain[0].code}@${place.x},${place.z}:${chain.map((l) =>
    `${l.code},${l.startMs},${l.endMs},${l.hibernatedMs},${l.wokenMs},${l.successorCode},${l.context.length},${l.activity.length},${colour.get(l.code)},${l.sess?.level}`).join('/')}`).join(';')}`;
  if (signature !== v.signature) {
    v.signature = signature;
    const mesh = v.columnsView.group.visible
      ? buildColumnsMesh(columns, { nowMs, from, rgbOf: (code) => colour.get(code) ?? null })
      : { vertices: new Float32Array(0), indices: new Uint32Array(0), glow: new Float32Array(0), glowIndices: new Uint32Array(0) };
    setColumns(v.columnsView, mesh, columns.length);
    v.columnsEpoch += 1;
    v.statesKey = '';
  }
  v.columns = columns;
  v.keptColumns = keptColumnRoots(columns, m.keptSessions ?? null);
  v.filterKey = filterSignature(v.keptColumns);
  v.columnsView.shared.uFilter.value = v.keptColumns ? 1 : 0;
  if (v.heads) v.heads.uniforms.uFilter.value = v.keptColumns ? 1 : 0;
  const minute = Math.floor(Date.now() / MINUTE) * MINUTE;
  buildMessagesOf(v, { chains, colour, placed: v.shownPlaces, minute });
  rebuildNeuralModel(v, { nowMs: minute, from, chains, placed: v.shownPlaces });
  v.forestSpan = forestSpanOf(v.msg ? v.msg.islands : [], v.shownPlaces.values(), v.humanPlace ?? null);
  v.homeDistance = forestHomeDistance(v.forestSpan);
  if (!v.cameraMoved && !v.state.fly && !v.state.frameTo && v.state.zoomLeft === 0) {
    v.state.d = v.homeDistance;
    placeCamera(v);
  }
  if (v.state.pick) v.state.pick = keptPick(v.state.pick, v.keptColumns, v.msg ? v.msg.threads : []);
}

/** @param {string} nextMode */
export function setForestThreadsMode(nextMode) { applyThreadsMode(view, nextMode, () => { if (view) askDraw(view); }); }

/** @param {{ threadsMode?: string, legendOpen?: boolean, hover?: string | null, hoverPos?: { x: number, y: number }, camera?: Record<string, number> }} opts */
export function configureForestView(opts) { return applyForestConfigure(view, opts, () => { if (view) placeCamera(view); }, () => { if (view) askDraw(view); }); }

export function reframeForest() {
  if (!view) return false;
  const s = view.state;
  s.fly = { home: true };
  s.frameTo = null;
  s.zoomLeft = 0;
  s.zoomPivot = null;
  askDraw(view);
  return true;
}

export function closeForestNew() {
  const v = view;
  if (!v) return;
  view = null;
  cancelAnimationFrame(v.frame);
  v.unbind();
  disposeColumns(v.columnsView);
  if (v.neural) disposeNeuralForest(v.neural);
  if (v.hud) v.hud.dispose();
  if (v.msg) disposeMessages(v.msg);
  if (v.heads) disposeHeads(v.heads);
  v.names.layer.remove();
  v.renderer.dispose();
  v.renderer.forceContextLoss();
  v.root.remove();
  v.ticks.clear();
  document.documentElement.classList.remove('forest-new-on');
}
