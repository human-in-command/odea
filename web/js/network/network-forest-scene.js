// @ts-check

import { currentAppLanguage, tp } from '../i18n/i18n-pure.js';
import { motionMs, ZOOM_EASE_MS } from './network-view-gestures-pure.js';
import {
  approachInstant, bandShift, DISTANCE, eyeOf, FLY_EASE_MS, flyStep, HOME, hourCandidates, hourStep, hourTicks,
  INSTANT_EASE_MS, levelOf, playedTo, rayToPlane, skyTarget, clamp, zoomAround, zoomStep,
} from './network-forest-camera-pure.js';
import { hourLabel } from './network-forest-data-pure.js';
import { createBar } from './network-forest-bar.js';
import { bindCamera } from './network-forest-gestures.js';
import { REDUCED } from './network-palette.js';
import { TOOLS } from '../core/tools.js';
import { chainsOf } from './network-forest-columns-pure.js';
import { livesOf } from './network-forest-model-pure.js';
import { keepPlaces, placesOfText, placesToText } from './network-forest-kept-places-pure.js';
import { drawColumns, clearColumns, heightOf } from './network-forest-columns.js';
import { drawArches } from './network-forest-messages.js';
import { clearNames, drawNames } from './network-forest-names.js';
import { activity } from './network-forest-activity.js';
import { lives, messages as messagesOf } from './network-forest-time.js';

/** @type {any} */
let view = null;

const PLACES_KEY = 'odea_forest_new_places';
const GAP = 90;
const RESIDE_MS = 500;
const NAME_MS = 110;

/** @returns {string} */
function groundColor() {
  return getComputedStyle(document.documentElement).getPropertyValue('--view-ground').trim() || 'black';
}

/**
 * @param {any} v
 * @param {number} x
 * @param {number} y
 * @param {number} z
 * @returns {{ x: number, y: number }} the screen place of a point, in pixels
 */
function screenOf(v, x, y, z) {
  const p = new v.THREE.Vector3(x, y, z).project(v.camera);
  return { x: (p.x + 1) / 2 * v.width, y: (1 - p.y) / 2 * v.height };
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
 * @param {number} minute
 */
function setGoal(v, minute) {
  v.state.goal = clamp(minute, v.first, 0);
}

/**
 * @param {any} v
 * @param {boolean} on
 */
function play(v, on) {
  const s = v.state;
  if (on && s.at > -5) s.at = s.goal = v.first + 100;
  s.play = on;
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
  const ticks = hourTicks(hourCandidates(v.first, s.at, step), (m) => screenOf(v, s.x, levelOf(m), s.z).y, nowY, v.height);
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
}

/**
 * @param {any} v
 * @param {number} now
 */
function step(v, now) {
  const s = v.state;
  const dt = v.last ? now - v.last : 16;
  v.last = now;
  if (s.play) {
    s.goal = playedTo(s.goal, dt);
    if (s.goal === 0) s.play = false;
    s.at = s.goal;
  }
  s.goal = clamp(s.goal, v.first, 0);
  if (s.fly) {
    const next = flyStep(s, s.fly, dt, motionMs(REDUCED, FLY_EASE_MS));
    Object.assign(s, next.camera);
    if (next.arrived) s.fly = null;
  }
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
    if (Math.abs(px) > 1e-6) s.y += shift * v.height / px;
  }
  placeCamera(v);
  if (v.model && now - v.built >= RESIDE_MS) {
    v.built = now;
    buildModel(v, Date.now());
  }
  if (now - v.named >= NAME_MS) {
    v.named = now;
    placeNameLabels(v, Date.now());
  }
  v.renderer.render(v.scene, v.camera);
  drawHours(v, Date.now(), levelOf(s.at));
  v.bar.update({ first: v.first, goal: s.goal, at: s.at, playing: s.play, lang: currentAppLanguage(), nowMs: Date.now() });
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
  renderer.setClearColor(new THREE.Color(groundColor()), 1);
  const labels = document.createElement('div');
  labels.className = 'forest-new-hours';
  const sky = document.createElement('button');
  sky.type = 'button';
  sky.className = 'forest-new-sky';
  sky.textContent = tp('net.forest_from_above');
  /** @type {any} */
  const v = {
    THREE, root, renderer, labels, sky, scene: new THREE.Scene(), camera: new THREE.PerspectiveCamera(36, 1, 8, 30000),
    state: { ...HOME, at: 0, goal: 0, play: false, fly: null, zoomLeft: 0, zoomPivot: null, zoomAt: { x: 0, y: 0 }, pick: null },
    first: -840, ticks: new Map(), frame: 0, last: 0, size: '', width: 1, height: 1, fail, unbind: () => {},
  };
  v.bar = createBar({
    seek: (minute) => { play(v, false); setGoal(v, minute); },
    play: () => play(v, !v.state.play),
    now: () => { play(v, false); setGoal(v, 0); },
  });
  v.columns = new THREE.Group();
  v.arches = new THREE.Group();
  v.scene.add(v.columns, v.arches);
  v.names = document.createElement('div');
  v.names.className = 'forest-new-names';
  v.model = null;
  v.built = -Infinity;
  v.named = -Infinity;
  v.alive = [];
  v.places = placesOfText(localStorage.getItem(PLACES_KEY));
  root.append(renderer.domElement, labels, sky, v.bar.el, v.names);
  v.unbind = bindCamera(root, v.state, {
    aim: (x, y) => pointAt(v, x, y),
    height: () => v.height,
    pick: () => null,
    play: () => play(v, !v.state.play),
    pinch: (ratio, x, y) => {
      const s = v.state, focusY = levelOf(s.at);
      const d = clamp(s.d * ratio, DISTANCE.min, DISTANCE.max);
      Object.assign(s, zoomAround(s, pointAt(v, x, y) || { x: s.x, y: focusY, z: s.z }, d / s.d, focusY));
      s.d = d;
      s.fly = null;
    },
  });
  sky.addEventListener('click', () => { v.state.fly = skyTarget(v.state, levelOf(v.state.at)); });
  renderer.domElement.addEventListener('webglcontextlost', () => { if (view === v) fail(new Error('context lost')); });
  host.append(root);
  v.frame = requestAnimationFrame((now) => tick(v, now));
  return v;
}

/**
 * @param {any} v
 * @param {number} now
 */
function tick(v, now) {
  if (view !== v) return;
  v.frame = requestAnimationFrame((next) => tick(v, next));
  try {
    step(v, now);
  } catch (error) {
    v.fail(error);
  }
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
  view.first = input.first;
  view.model = input.model || null;
  return true;
}

/**
 * @param {any} v
 * @param {number} nowMs
 */
function buildModel(v, nowMs) {
  const m = v.model;
  /** @type {Map<string, any>} */
  const sorted = new Map();
  const readers = {
    contextOf: (/** @type {string} */ code) => {
      if (!sorted.has(code)) sorted.set(code, [...(m.contexts.get(code) || new Map())].sort((a, b) => a[0] - b[0]));
      return sorted.get(code);
    },
    activityOf: (/** @type {number} */ id) => activity.get(id) || [],
    lifetimeOf: (/** @type {string} */ type) => TOOLS[type]?.promptCache?.lifetime_minutes ?? null,
    worksOf: (/** @type {string} */ code) => m.works.get(code) === true,
  };
  const all = livesOf(m.sessions, lives, readers);
  const chains = chainsOf(all);
  v.alive = all.filter((l) => l.endMs > nowMs);
  const known = v.places.size;
  v.places = keepPlaces(v.places, all.map((l) => ({ id: l.code, launcherId: l.sess.live_launcher_code || null })), m.fallback, GAP);
  if (v.places.size !== known) localStorage.setItem(PLACES_KEY, placesToText(v.places));
  drawColumns(v.THREE, v.columns, { chains, nowMs, from: nowMs + v.first * 60000, places: v.places, tints: m.tints, light: m.light, ground: groundColor() });
  drawArches(v.THREE, v.arches, { messages: [...messagesOf.values()], nowMs, places: v.places,
    heightOf: (/** @type {number} */ t) => heightOf(t, nowMs),
    color: getComputedStyle(document.documentElement).getPropertyValue('--view-discussion').trim() });
}

/**
 * @param {any} v
 * @param {number} nowMs
 */
function placeNameLabels(v, nowMs) {
  const m = v.model;
  const items = [];
  for (const l of v.alive) {
    const place = v.places.get(l.code);
    const handle = l.sess.agent_handle;
    if (!place || !handle) continue;
    const p = screenOf(v, place.x, heightOf(nowMs, nowMs) + 40, place.z);
    items.push({ id: l.code, text: String(handle), x: p.x, y: p.y, rank: l.startMs, color: m.tints.get(l.sess.repo) || null, light: m.light });
  }
  drawNames(v.names, items, nowMs);
}

export function closeForestNew() {
  const v = view;
  if (!v) return;
  view = null;
  cancelAnimationFrame(v.frame);
  v.unbind();
  clearNames();
  clearColumns(v.columns);
  clearColumns(v.arches);
  v.names.remove();
  v.renderer.dispose();
  v.renderer.forceContextLoss();
  v.root.remove();
  v.ticks.clear();
  document.documentElement.classList.remove('forest-new-on');
}
