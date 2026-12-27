import { CITY_CLOSE_PX } from './network-labels-pure.js';
import { CIRCUIT_WIDE_PROJECTS, circuitHumanPolicy, circuitNameRank, circuitNamed, circuitOnImage, circuitSignOpacity, circuitSignPx, circuitThreadCompact, humanGround, pinnedShare, threadClearancePx } from './network-circuit-names-pure.js';
import { CIRCUIT_HUMAN, CIRCUIT_VIA } from './network-circuit-tracks-pure.js';
import { viewZoomedIn } from './network-city-heads.js';
import { theHuman } from './network-city-rings.js';
import { networkFilter } from './network-filter.js';
import { G5, columnHead } from './network-g5-measures-pure.js';
import { graph } from './network-graph.js';
import { toolOf } from './network-identity-pure.js';
import { icosaSign } from './network-icons.js';
import { paletteScene } from './network-palette.js';
import { sessionSceneState } from './network-session-state.js';
import { sessionTag } from './network-tags.js';
import { icon } from './network-textures.js';
import { replayCut } from './network-timeline.js';
import { NAME_GAP_PX, boxesOverlap, nameMayReturn, placeNames } from './network-view-names-pure.js';
import { currentZone } from './network-zone.js';
import { isHumanOnline } from '../participants/human-presence-pure.js';
import { tp } from '../i18n/i18n-pure.js';

const THREAD_HEAD = 12, THREAD_UP = 13, MARGIN = 4, STILL_SIGN = 0.72, FAR_SIGN = 0.25;
const CHOOSE_MS = 350;

/** @param {any} el a label @returns {{w: number, h: number}} its size, read again when what it shows changes */
function sizeOf(el) {
  const hovered = el.classList.contains('hovered');
  const name = el.querySelector('.gl-name');
  const text = !hovered && name ? name.textContent : el.textContent;
  const sign = hovered ? name?.dataset.sign : undefined;
  const key = [el.className, el.dataset.circuit, el.dataset.wake, text, sign].join('|');
  if (el.__size?.key !== key) el.__size = { key, w: el.offsetWidth || 60, h: el.offsetHeight || 16 };
  return el.__size;
}

/** @param {any} g @param {string} tool @param {boolean} light */
function badge(g, tool, light) {
  return icon(`circuit-${tool}-${light ? 'light' : 'dark'}`, (ctx, m) => {
    const token = (/** @type {string} */ name) => getComputedStyle(document.documentElement).getPropertyValue(`--view-icon-${name}`).trim();
    ctx.beginPath();
    for (let i = 0; i < 6; i++) ctx.lineTo(m + 56 * Math.sin(i * Math.PI / 3), m - 56 * Math.cos(i * Math.PI / 3));
    ctx.closePath();
    ctx.fillStyle = token('socle-bg');
    ctx.fill();
    ctx.lineWidth = 6;
    ctx.strokeStyle = token('socle-border');
    ctx.stroke();
    ctx.translate(m, m); ctx.scale(1.25, 1.25); ctx.translate(-m, -m);
    ctx.strokeStyle = ctx.fillStyle = token('sign');
    ctx.lineCap = ctx.lineJoin = 'round';
    icosaSign(ctx, tool, m);
  });
}

/** @param {any} g @param {any} v */
function signSprite(g, v) {
  if (v.circuitSign) return v.circuitSign;
  const T = g.V.THREE;
  const sprite = v.circuitSign = new T.Sprite(new T.SpriteMaterial({ map: badge(g, toolOf(v.n.sess.agent_type), !!paletteScene().clair),
    transparent: true, depthWrite: false, toneMapped: false }));
  sprite.renderOrder = 8;
  sprite.raycast = () => {};
  v.grp.add(sprite);
  return sprite;
}

/**
 * @param {any} g @param {{width: number, height: number, top: number}} view
 * @param {(key: string) => number} nameHeight
 */
function roofs(g, { width, height, top }, nameHeight) {
  const cam = g.G.camera(), T = g.V.THREE;
  const tan = Math.tan(cam.fov * Math.PI / 360), lift = columnHead(0).ts * 0.42;
  const at = new T.Vector3(), clip = (/** @type {number} */ x, /** @type {number} */ y, /** @type {number} */ z) =>
    new T.Vector4(x, y, z, 1).applyMatrix4(cam.matrixWorldInverse).applyMatrix4(cam.projectionMatrix);
  const out = new Map();
  g.circuitNear = false;
  for (const v of g.aviz.values()) {
    const n = v.n;
    if (!n.sess || !Number.isFinite(n.x) || !v.grp.visible) continue;
    const roof = Math.max(0, n.y - lift);
    const radius = G5.columnRadius * (n.__width || 0) * (height / 2) / (Math.max(1, at.set(n.x, roof, n.z).distanceTo(cam.position)) * tan);
    const state = n.__lit ? 'working' : sessionSceneState(n) === 'hibernated' || n.sess.state === 'hibernated' ? 'hibernated' : 'rest';
    const sign = circuitSignPx(state, radius);
    let y = roof;
    if (radius >= CITY_CLOSE_PX) {
      g.circuitNear ||= Math.abs(at.set(n.x, roof, n.z).project(cam).x) < 1 && Math.abs(at.y) < 1 && at.z < 1;
      const room = top + nameHeight(n.id) + sign * 2 + 5;
      y = roof * pinnedShare(clip(n.x, 0, n.z), clip(n.x, roof, n.z), 1 - room / height * 2);
    }
    const sprite = signSprite(g, v);
    sprite.visible = sign > 0;
    if (sign) {
      const side = sign * 2 * at.set(n.x, y, n.z).distanceTo(cam.position) * 2 * tan / height;
      sprite.scale.set(side, side, 1);
      sprite.position.set(0, y + side * 0.42 - n.y, 0);
      sprite.material.depthTest = y === roof;
      const motionSign = g.circuitLife?.motions.get(n.id)?.sign;
      sprite.material.opacity = circuitSignOpacity(!!v.dim, state, motionSign, { far: FAR_SIGN, still: STILL_SIGN });
    }
    at.set(n.x, y, n.z).project(cam);
    out.set(n.id, { radius, state, x: (at.x + 1) / 2 * width, y: (1 - at.y) / 2 * height - sign * 2 - 5, ahead: at.z < 1 });
  }
  return out;
}

/** @param {HTMLElement} el @param {any} n */
function sayState(el, n) {
  const name = /** @type {HTMLElement|null} */ (el.querySelector('.gl-name'));
  const sign = /** @type {any} */ (graph).circuitLife?.motions.get(n.id)?.sign;
  if (name && sign) name.dataset.sign = tp(`net.sign_${sign}`);
}

/** @param {any} g @returns {number} */
function visibleProjectCount(g) {
  return g.visibleProjects ?? (g.g5?.islands?.length || 0);
}

/**
 * @param {any[]} pending the labels of the frame
 * @param {number} width @param {number} height of the view
 * @param {string|null|undefined} hover
 * @param {{g: number, d: number, h2: number, b: number}[]} plates what no name covers
 */
export function resolveCircuitNames(pending, width, height, hover, plates) {
  const g = /** @type {any} */ (graph), now = performance.now();
  const leftAt = g.circuitLeft || (g.circuitLeft = {});
  const zone = currentZone(width, height), top = zone.haut + MARGIN;
  const chosen = g.hlNode?.id, meId = theHuman()?.id;
  const wide = visibleProjectCount(g) >= CIRCUIT_WIDE_PROJECTS;
  const zoomed = viewZoomedIn();
  const scheduledFilter = replayCut() === null && networkFilter().has('scheduled');
  for (const p of pending) {
    const n = g.nodes.get(p.key);
    if (!n) continue;
    const picked = p.key === hover || p.key === chosen || (g.sheetSession != null && n.sess?.session_id === g.sheetSession);
    const near = !!g.nbrs?.has(p.key);
    const isThread = !p.hum && !n.sess;
    const threadKind = /** @type {'human'|'thread'} */ (g.cityGoldIds?.has(p.key) ? 'human' : 'thread');
    const armed = isThread && p.el.dataset.wake === '1';
    const compact = isThread ? circuitThreadCompact({
      kind: threadKind, picked: picked || (near && !!chosen), armed, wide, zoomed, scheduledFilter,
    }) : false;
    const hovered = p.key === hover;
    const wasHovered = p.el.classList.contains('hovered');
    p.el.classList.toggle('hovered', hovered);
    if (hovered && !wasHovered && n?.sess && p.el.dataset.sig) sessionTag(p.el, n.sess);
    p.el.classList.toggle('compact', compact);
    delete p.el.dataset.tie;
    p.el.style.overflow = 'hidden';
  }
  const sizes = new Map(pending.map((p) => [p.key, sizeOf(p.el)]));
  const towers = roofs(g, { width, height, top }, (key) => sizes.get(key)?.h || 16);
  const cam = g.G.camera(), tan = Math.tan(cam.fov * Math.PI / 360), at = new g.V.THREE.Vector3();
  const names = [], humans = [];
  for (const p of pending) {
    const n = g.nodes.get(p.key), { w, h } = /** @type {{w: number, h: number}} */ (sizes.get(p.key));
    if (!n) continue;
    const tower = towers.get(p.key);
    const picked = p.key === hover || p.key === chosen || (g.sheetSession != null && n.sess?.session_id === g.sheetSession);
    const near = !!g.nbrs?.has(p.key);
    let x = p.nx, y = p.ny - THREAD_UP, kind, radius, armed = false;
    const isMe = !!p.hum && (meId ? p.key === meId : !n.invite && !n.teammate);
    const humanPolicy = p.hum ? circuitHumanPolicy({
      isMe, invite: !!n.invite, teammate: !!n.teammate, online: isHumanOnline(n.presence),
      picked: p.key === hover || p.key === chosen, near, shown: !!p.el.__on, width,
    }) : null;
    if (p.hum) { kind = 'human'; y = p.y; radius = 0; }
    else if (tower) {
      ({ x, y, radius } = tower);
      kind = tower.state === 'working' ? 'working' : n.__head && n.__rank > 0 ? 'lead' : tower.state;
      sayState(p.el, n);
    } else {
      const dist = Math.max(1, at.set(n.x, n.y, n.z).distanceTo(cam.position));
      radius = THREAD_HEAD * (height / 2) / (dist * tan);
      y = p.ny - threadClearancePx(CIRCUIT_VIA.out, dist, tan, height, THREAD_UP, 6);
      kind = g.cityGoldIds?.has(p.key) ? 'human' : 'thread';
      armed = p.el.dataset.wake === '1';
    }
    p.el.dataset.circuit = humanPolicy ? humanPolicy.datasetCircuit : kind;
    const drawn = p.hum || !!tower || !!g.circuitRinged?.has(p.key) || !!g.cityRings?.has(p.key);
    const gone = !!p.hum && !circuitOnImage(at.set(n.x, n.y, n.z).project(cam));
    const named = humanPolicy ? humanPolicy.named
      : circuitNamed({ kind, radius, picked: picked || (near && !!chosen), unrelated: !!chosen && !near, drawn, armed, wide, scheduledFilter });
    const left = Math.min(Math.max(x - w / 2, MARGIN), width - w - MARGIN);
    const forced = humanPolicy ? humanPolicy.forced : (p.key === hover || p.key === chosen);
    const out = gone || y > height - zone.bas || (!forced && (x < 0 || x > width)) || (!forced && (y - h < top - 1 || (tower && !tower.ahead)));
    if (isMe && named && !out) humans.push(p);
    names.push({ id: p.key, el: p.el, forced, on: named && !out, box: { x: left, y: forced ? Math.max(top, y - h) : y - h, w, h },
      rank: humanPolicy ? humanPolicy.rank : circuitNameRank({ kind, picked, near, level: n.__rank || 0, threads: n.__width || 0, shown: !!p.el.__on, wide, armed }) });
  }
  names.sort((a, b) => b.rank - a.rank);
  const ground = humans.flatMap((p) => {
    const n = g.nodes.get(p.key);
    if (!n) return [];
    const world = Math.max(g.hviz?.get(p.key)?.sph?.scale?.x || 0, CIRCUIT_HUMAN * 1.8);
    return [humanGround(p.nx, p.ny, world, Math.max(1, at.set(n.x, n.y, n.z).distanceTo(cam.position)), tan, height)];
  });
  const taken = [...plates.map((q) => ({ x: q.g, y: q.h2, w: q.d - q.g, h: q.b - q.h2 })), ...ground, ...names.filter((n) => n.forced && n.on).map((n) => n.box)];
  const free = names.filter((n) => n.on && !n.forced && !taken.some((box) => boxesOverlap(box, n.box, NAME_GAP_PX)));
  const asked = `${hover}|${chosen}|${pending.length}|${wide ? 1 : 0}|${zoomed ? 1 : 0}|${scheduledFilter ? 1 : 0}`;
  const choose = asked !== g.circuitAsked || now - g.circuitChoseAt >= CHOOSE_MS;
  if (choose) { g.circuitAsked = asked; g.circuitChoseAt = now; }
  const placed = new Set(choose ? placeNames(free, leftAt, now) : names.filter((n) => n.on && !n.forced && n.el.__on).map((n) => n.id));
  for (const name of names) {
    const on = name.forced ? name.on : placed.has(name.id);
    const { el, box } = name;
    if (el.__on && !on && nameMayReturn(leftAt[name.id], now)) leftAt[name.id] = now;
    el.__on = on;
    el.style.transition = on ? 'opacity .12s' : 'none';
    el.style.opacity = on ? '' : '0';
    if (on) el.style.transform = `translate(${Math.round(box.x + box.w / 2)}px, ${Math.round(box.y + box.h)}px) translate(-50%, -100%)`;
  }
}
