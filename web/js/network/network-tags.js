
import { replayCut } from './network-timeline.js';
import { TIE_PX, airOf, boxesMeet, cityNamed, citySlot, shiftInside, stemBox, stepAside, tieOf } from './network-labels-pure.js';
import { viewZoomedIn } from './network-city-heads.js';
import { towerBoxes } from './network-city-pick.js';
import { rendered } from './network-renders.js';
import { $, appendAll, clear, doSessionName, h, sessionState } from '../core/core.js';
import { DAY_CURVE, accountOf, armedWakeup, labelRankG5, lastActivity, machineOf } from './network-pure.js';
import { GAUGE_THRESHOLD, measureAge } from '../participants/participants.js';
import { activitySession } from '../activity/activity.js';
import { sessionWorks, backgroundJob } from './network-session-state.js';
import { contextText, measureState } from '../sessions/sessions-pure.js';
import { currentZone } from './network-zone.js';
import { detailSig, readCurves, readCurvesDay, tokensCurve } from './network-curves.js';
import { detailsSession } from './network-tips.js';
import { duration, kTokens, knownState, tokensPerHourText } from '../activity/activity-pure.js';
import { graph as sharedGraph } from './network-graph.js';
import { liveContextMetrics, showsHibernatedBadge } from '../sessions/warm-hibernate-pure.js';
import { modelPill } from '../participants/model-pure.js';
import { paletteScene } from './network-palette.js';
import { passes } from './network-sieve.js';
import { repoG5 } from './network-g5-facts.js';
import { tp } from '../i18n/i18n-pure.js';
import { withSomeoneElse } from './network-g5-pure.js';

/** @typedef {import('./network-style-3d.js').Lib3d} Lib3d */
/** @import {NodeSession, SceneNode} from '../../../tests/front/types/network-scene.js' */
/**
 * @typedef {HTMLElement & {__w?: number, __h?: number, __slot?: number, __on?: boolean, __off?: boolean, __look?: string,
 *   __tie?: string, __at?: {x: number, b: number, box: Box}|null}} TagElement
 */
/**
 * @typedef {{el: TagElement, key: string, x: number, y: number, dCam: number, hum: boolean,
 *   armed: boolean, nx: number, ny: number, r: number,
 *   w: number, h: number, sess: boolean, thread: boolean, level: number,
 *   leads: boolean, first: boolean, repo: string|null, guard: boolean, working: boolean, active: boolean}} PendingTag
 */
/**
 * @typedef {{permanentes: Set<string>|null, nbrs?: Set<string>|null, hoverNode: SceneNode|null,
 *   nodes: Map<string, SceneNode>, labels: Map<string, TagElement>, cityTalking?: Set<string>, cityRings?: Map<string, unknown>, cityGoldIds?: Set<string>|null, cityShown?: Set<string>,
 *   courbes?: Map<number, number[]>|null,
 *   courbesJour?: {series: Map<number, number[]>, debutMs: number}|null}} TagsGraph
 */

const graph = /** @type {TagsGraph} */ (/** @type {unknown} */ (sharedGraph));

/**
 * @param {string} id @param {string|null|undefined} hover
 */
export function viewTag(id, hover) {
  return !graph.permanentes || graph.permanentes.has(id) || id === hover
    || !!(graph.nbrs && graph.nbrs.has(id));
}

/**
 * @param {string} key @param {TagElement} el @param {number} radius
 */
function namedInView(key, el, radius) {
  const g = graph, n = g.nodes.get(key);
  if (!n) return true;
  const rank = n.__rank || 0;
  const lead = rank > 0 && replayCut() === null, afar = !!rendered().circuit || (!viewZoomedIn() && !rendered().forest);
  const golden = !rendered().forest && !!(g.cityRings?.has(key) || g.cityGoldIds?.has(key)), look = `${lead}|${afar}|${golden}`;
  // Touch classes only on state change across hundreds of labels per frame.
  if (el.__look !== look) {
    el.__look = look;
    el.classList.toggle('lead', lead);
    el.classList.toggle('afar', afar);
    el.classList.toggle('golden', golden);
  }
  if (rendered().circuit) return true;
  // Initial framing never counts as zoomed-in so a small day does not label everything.
  return cityNamed({ radius: viewZoomedIn() ? radius : 0, thread: !!n.fil, working: !!n.sess && sessionWorks(n.sess), leads: rendered().forest ? rank > 0 : !!n.__head && rank > 0, busy: rank > 0 || !!n.__busy,
    talking: !!g.cityTalking?.has(key),
    picked: (g.hoverNode && g.hoverNode.id === key) || !!(g.nbrs && g.nbrs.has(key)) });
}

/**
 * @param {string} key @param {Lib3d} pv @param {Lib3d} cam @param {Lib3d} camDir
 * @param {number} pxRadius @param {number} hPx @param {number} wL @param {boolean} seen
 * @param {number} [dCam] @param {PendingTag[]|null} [pending] @param {boolean} [hum]
 */
export function labelSet(key, pv, cam, camDir, pxRadius, hPx, wL, seen, dCam, pending, hum) {
  const el = graph.labels.get(key);
  if (!el) return;
  const at = cam.position;
  const front = (pv.x - at.x) * camDir.x + (pv.y - at.y) * camDir.y + (pv.z - at.z) * camDir.z > 0;
  if (!front || !seen || !passes(key) || (!hum && !namedInView(key, el, pxRadius))) {
    if (!el.__off) { el.__off = true; el.classList.add('off'); }
    return;
  }
  pv.project(cam);
  const x = ((pv.x + 1) / 2) * wL;
  const y = ((1 - pv.y) / 2) * (hPx * 2) - pxRadius - 6;
  if (el.__off) { el.__off = false; el.classList.remove('off'); }
  const nd = hum ? null : graph.nodes.get(key);
  const armed = !!(nd && nd.fil && armedWakeup(nd.fil));
  if (pending) pending.push(/** @type {PendingTag} */ ({ el, key, x, y, dCam: dCam || 1, hum: !!hum, armed, nx: x, ny: y + pxRadius + 6, r: pxRadius }));
  else el.style.transform = `translate(${Math.round(x)}px, ${Math.round(y)}px) translate(-50%, -100%)`;
}

/**
 * @param {PendingTag[]} pending @param {number} wL @param {number} hTotal
 * @param {string|null|undefined} hover
 */
export function resolveTags(pending, wL, hTotal, hover) {
  const margin = 4;
  const capW = Math.max(40, wL - margin * 2 - 14);
  const capWStr = `${capW}px`;
  for (const p of pending) {
    // Open hovered card before measuring so bounds reflect expanded height.
    if (p.el.classList.contains('carte')) {
      const shouldHover = p.key === hover;
      if (p.el.classList.contains('hovered') !== shouldHover) p.el.classList.toggle('hovered', shouldHover);
    }
    // Apply maxWidth before offsetWidth so ellipsis truncation fits inside frame bounds.
    if (p.el.style.maxWidth !== capWStr) p.el.style.maxWidth = capWStr;
  }
  for (const p of pending) {
    const w = p.el.offsetWidth || 60;
    const h = p.el.offsetHeight || 16;
    p.w = w; p.h = h;
    p.el.__w = w; p.el.__h = h;
    const halfW = w / 2;
    if (halfW * 2 + margin * 2 > wL) p.x = wL / 2;
    else p.x = Math.min(Math.max(p.x, halfW + margin), wL - halfW - margin);
    p.y = Math.min(Math.max(p.y, h + margin), hTotal - margin);
  }
  const order = pending.slice().sort((a, b) => {
    const ga = a.hum || a.key === hover, gb = b.hum || b.key === hover;
    if (ga !== gb) return ga ? -1 : 1;
    // Armed wake-ups rank ahead of camera distance so their clock stays legible.
    if (!!a.armed !== !!b.armed) return a.armed ? -1 : 1;
    return a.dCam - b.dCam;
  });
  /** @type {Box[]} */
  const placed = [];
  const overlaps = (/** @type {Box} */ bx) => placed.some(q => !(bx.d < q.g || bx.g > q.d || bx.b < q.h2 || bx.h2 > q.b));
  /** @type {Array<{ el: TagElement, opacity: string, transform: string }>} */
  const writes = [];
  for (const p of order) {
    let box = { g: p.x - p.w / 2, d: p.x + p.w / 2, h2: p.y - p.h, b: p.y };
    if (p.el.classList.contains('carte') && overlaps(box)) {
      for (const dy of [p.h + 6, -(p.h + 6), 2 * (p.h + 6), -2 * (p.h + 6)]) {
        const y = Math.min(Math.max(p.y + dy, p.h + margin), hTotal - margin);
        const attempt = { g: box.g, d: box.d, h2: y - p.h, b: y };
        if (!overlaps(attempt)) { p.y = y; box = attempt; break; }
      }
    }
    const keyStroke = overlaps(box);
    const guard = p.hum || p.key === hover;
    if (!keyStroke || guard) placed.push(box);
    writes.push({
      el: p.el,
      opacity: (keyStroke && !guard) ? '0' : '',
      transform: `translate(${Math.round(p.x)}px, ${Math.round(p.y)}px) translate(-50%, -100%)`,
    });
  }
  for (const w of writes) {
    if (w.el.style.opacity !== w.opacity) w.el.style.opacity = w.opacity;
    if (w.el.style.transform !== w.transform) w.el.style.transform = w.transform;
  }
}

/**
 * @typedef {{g: number, d: number, h2: number, b: number, owner?: string}} Box
 * @typedef {{obstacles: Box[], ellipses: Parameters<typeof withSomeoneElse>[1]}} Islands
 * @param {PendingTag} p @param {Box[]} cands @param {(q: Box) => boolean} free
 * @param {(q: Box) => boolean} within @param {Box[]} placed
 * @param {Box[]|null} towers
 * @param {Islands} islands
 */
function placeInCity(p, cands, free, within, placed, towers, islands) {
  const { first } = p, air = airOf({ first, shown: !!p.el.__on });
  const own = (/** @type {number} */ i) => {
    const q = cands[i];
    if (!free(q)) return false;
    if (!towers) return true;
    if (towers.some((o) => o.owner !== p.key && boxesMeet(q, o))) return false;
    // Corner/higher-row stems cross columns; only priority labels may use slots > 3.
    if (p.sess && i > 3 && !first) return false;
    const stem = p.sess ? stemBox(q, tieOf(i, p.h, p.r)) : null;
    // Plates sit first in placed; labels may abut plates without air padding.
    const plates = islands.obstacles.length;
    return !placed.some((o, k) => !o.owner
      && (boxesMeet(q, o, k < plates ? undefined : air) || (stem && boxesMeet(stem, o))));
  };
  const rules = [own];
  if (first) rules.push((i) => free(cands[i]));
  if (p.leads) {
    const clear = (/** @type {Box} */ q) => within(q) && !placed.some((o) => !o.owner && boxesMeet(q, o));
    rules.push((i) => clear(cands[i]) && !withSomeoneElse(cands[i], islands.ellipses, p.repo), (i) => clear(cands[i]));
  }
  const i = citySlot(cands.length, p.el.__slot, rules);
  p.el.__slot = i;
  return i < 0 ? null : cands[i];
}

/**
 * @typedef {{ el: TagElement, tieSide: string | null, tiePx: string | null,
 *   overflow: string, transition: string, opacity: string, transform: string | null }} G5TagWrite
 */

/** @param {G5TagWrite[]} writes */
function applyTagWritesG5(writes) {
  for (const w of writes) {
    const el = w.el;
    if (w.tieSide && w.tiePx) {
      if (el.dataset.tie !== w.tieSide) el.dataset.tie = w.tieSide;
      if (el.__tie !== w.tiePx) {
        el.__tie = w.tiePx;
        el.style.setProperty('--tie', w.tiePx);
      }
    } else if (el.dataset.tie !== undefined) {
      delete el.dataset.tie;
    }
    if (el.style.overflow !== w.overflow) el.style.overflow = w.overflow;
    if (el.style.transition !== w.transition) el.style.transition = w.transition;
    if (el.style.opacity !== w.opacity) el.style.opacity = w.opacity;
    if (w.transform !== null && el.style.transform !== w.transform) el.style.transform = w.transform;
  }
}

/**
 * @param {PendingTag[]} pending @param {number} wL @param {number} hTotal
 * @param {string|null|undefined} hover @param {Islands} islands
 */
export function resolveTagsG5(pending, wL, hTotal, hover, islands) {
  const margin = 4;
  const zone = currentZone(wL, hTotal);
  const capW = Math.max(40, wL - margin * 2 - 14);
  const capWStr = `${capW}px`;
  const rank = (/** @type {PendingTag} */ p) => labelRankG5({ guard: p.guard, leads: p.leads && (replayCut() === null || p.working), working: p.working, active: p.active,
    armed: p.armed, thread: p.thread });
  for (const p of pending) {
    if (p.el.classList.contains('carte')) {
      const shouldHover = p.key === hover;
      if (p.el.classList.contains('hovered') !== shouldHover) p.el.classList.toggle('hovered', shouldHover);
    }
    if (p.el.style.maxWidth !== capWStr) p.el.style.maxWidth = capWStr;
  }
  for (const p of pending) {
    const w = p.el.offsetWidth || 60, hh = p.el.offsetHeight || 16;
    p.h = hh;
    p.w = w;
    p.el.__w = p.w; p.el.__h = p.h;
    const n = graph.nodes.get(p.key);
    p.sess = !!(n && n.sess); p.thread = !!(n && n.fil);
    p.level = p.sess ? n?.__rank || 0 : 0;
    p.leads = p.level > 0 || (!rendered().forest && !!(graph.cityRings?.has(p.key) || graph.cityGoldIds?.has(p.key)));
    p.repo = p.sess ? repoG5(n) : null;
    p.guard = p.hum || p.key === hover;
    const works = p.sess && !p.el.classList.contains('repos');
    p.working = works;
    p.first = p.leads || works;
    p.active = p.thread && p.el.classList.contains('fil-actif');
  }
  const shown = (/** @type {PendingTag} */ p) => (p.el.__on ? 1 : 0);
  // Keep visible labels anchored while hovering so the opened card never shifts neighbors.
  const held = (/** @type {PendingTag} */ p) => (hover ? shown(p) : 0);
  const order = pending.slice().sort((a, b) => held(b) - held(a) || rank(a) - rank(b) || (b.level || 0) - (a.level || 0)
    || shown(b) - shown(a) || a.dCam - b.dCam);
  const placed = islands.obstacles.slice();
  for (const p of pending) if (p.sess && p.working) placed.push({ g: p.nx - p.r, d: p.nx + p.r, h2: p.ny - p.r, b: p.ny + p.r, owner: p.key });
  const towers = rendered().forest ? null : towerBoxes(wL, hTotal);
  const keyStroke = (/** @type {Box} */ bx, /** @type {string} */ self) => placed.some((q) => q.owner !== self && boxesMeet(bx, q));
  const within = (/** @type {Box} */ bx) => bx.g >= margin && bx.d <= wL - margin && bx.h2 >= zone.haut + margin && bx.b <= hTotal - zone.bas - margin;
  const box = (/** @type {number} */ x, /** @type {number} */ y, /** @type {number} */ w, /** @type {number} */ hh) => ({ g: x - w / 2, d: x + w / 2, h2: y - hh, b: y });
  const positioned = (/** @type {PendingTag} */ p, /** @type {number} */ w) => {
    const { nx, ny, r } = p, hh = p.h, e = r + (p.sess ? TIE_PX : 6);
    const above = box(nx, ny - e, w, hh), right = box(nx + e + w / 2, ny + hh / 2, w, hh),
      left = box(nx - e - w / 2, ny + hh / 2, w, hh), below = box(nx, ny + e + hh, w, hh);
    if (p.thread) return [right, left, above, below];
    return [above, right, left, below, box(nx + e + w / 2, ny - r / 2, w, hh), box(nx - e - w / 2, ny - r / 2, w, hh),
      box(nx, ny - e - hh - 2, w, hh)];
  };
  /** @type {G5TagWrite[]} */
  const writes = [];
  for (const p of order) {
    const free = (/** @type {Box} */ bx, /** @type {boolean} */ island) => within(bx) && !keyStroke(bx, p.key) && !(island && p.sess && withSomeoneElse(bx, islands.ellipses, p.repo));
    let bx = null;
    const read = p.key === hover && !p.hum ? p.el.__at : null;
    if (p.guard) {
      bx = read ? box(read.x, read.b, p.w, p.h) : positioned(p, p.w).find((q) => free(q, false)) || box(p.x, p.y, p.w, p.h);
      const { dx, dy } = shiftInside(bx, margin, wL - margin, zone.haut + margin, hTotal - zone.bas - margin);
      bx = { g: bx.g + dx, d: bx.d + dx, h2: bx.h2 + dy, b: bx.b + dy };
      if (p.hum) bx = stepAside(bx, (/** @type {Box} */ q) => free(q, false));
    } else {
      bx = placeInCity(p, positioned(p, p.w), (/** @type {Box} */ q) => free(q, true), within, placed, towers, islands);
    }
    if (!read) p.el.__on = !!bx;
    if (p.key !== hover) p.el.__at = bx && { x: (bx.g + bx.d) / 2, b: bx.b, box: bx };
    let tieSide = null, tiePx = null;
    if (bx && p.sess && !p.guard) {
      const tie = tieOf(/** @type {number} */ (p.el.__slot), p.h, p.r);
      tieSide = tie.side;
      tiePx = `${tie.length}px`;
      if (towers) placed.push({ owner: p.key, ...stemBox(bx, tie) });
    }
    // Stems extend outside the label box; hide exits instantly so fading text never overlaps arrivals.
    const overflow = tieSide ? 'visible' : 'hidden';
    const transition = bx ? 'opacity .12s' : 'none';
    if (!bx) {
      writes.push({ el: p.el, tieSide, tiePx, overflow, transition, opacity: '0', transform: null });
      continue;
    }
    if (p.key !== hover || p.hum) placed.push(bx);
    else if (read) placed.push(read.box);
    writes.push({
      el: p.el,
      tieSide,
      tiePx,
      overflow,
      transition,
      opacity: '',
      transform: `translate(${Math.round((bx.g + bx.d) / 2)}px, ${Math.round(bx.b)}px) translate(-50%, -100%)`,
    });
  }
  applyTagWritesG5(writes);
}

/**
 * @param {HTMLElement} el @param {NodeSession} s
 */
export function sessionTag(el, s) {
  const state = showsHibernatedBadge(s) || s.state === 'hibernated' ? 'hibernated' : sessionState(s);
  const m = s.metrics;
  const cm = liveContextMetrics(s), pct = cm && cm.percent != null ? cm.percent : null;
  const em = measureState(cm);
  const age = measureAge(cm);
  const act = s.session_id != null ? activitySession(s.session_id) : null;
  const working = s.__then && replayCut() !== null ? s.__then.works
    : !!act && knownState(act.activity) === 'working';
  const sinceJob = working ? null : backgroundJob(s);
  const job = sinceJob === null ? null : sinceJob ? duration(Math.max(0, (Date.now() - Date.parse(sinceJob)) / 1000)) : '';
  const pm = modelPill(s.model || (m && m.model), s.effort, s);
  const model = pm ? pm.texte : '';
  const machineName = machineOf(s.agent_handle);
  const account = accountOf(s.agent_type, s.model || (m && m.model));
  readCurves();
  const serieH = graph.courbes ? graph.courbes.get(s.session_id) : null;
  const emptyTime = !serieH || !serieH.some((v) => v > 0);
  let seriesEntry = serieH, tokens = working || !emptyTime ? tokensPerHourText(act) : '';
  let curveTitle = tp('net.curve_1h');
  if (!working && emptyTime) {
    readCurvesDay();
    const j = graph.courbesJour;
    const sj = j && j.series.get(s.session_id);
    const last = sj ? lastActivity(sj, j.debutMs, DAY_CURVE.pas, Date.now()) : null;
    if (last) {
      seriesEntry = sj;
      curveTitle = tp('net.curve_24h');
      tokens = tp('net.tokens_last_act', { total: kTokens(last.total), d: duration(last.ageMin * 60) });
    } else if (j) tokens = tp('net.no_act_24h');
  } else if (!working && !emptyTime) {
    tokens = tokensPerHourText(act);
  }
  const circuitSig = `${state}|${doSessionName(s)}|${working}|${em}|${model}|${pm ? pm.titre : ''}|${machineName}|${account}`;
  const sig = `${circuitSig}|${pct}|${age}|${tokens}|${seriesEntry ? seriesEntry.join(',') : ''}|${job}|${detailSig(s)}`;
  if (el.dataset.sig === sig) return;
  const applyBase = () => {
    el.classList.add('carte');
    el.classList.toggle('repos', !working);
    if (pct != null) el.dataset.pct = String(pct); else delete el.dataset.pct;
    el.style.setProperty('--compte', paletteScene().comptes[account] || paletteScene().comptes.autre);
  };
  if (rendered().circuit && !el.classList.contains('hovered') && el.dataset.sig && el.dataset.circuitSig === circuitSig) {
    applyBase();
    return;
  }
  el.dataset.sig = sig;
  el.dataset.circuitSig = circuitSig;
  const tier = pct == null ? '' : pct >= GAUGE_THRESHOLD.haut ? ' haut'
    : pct >= GAUGE_THRESHOLD.moyen ? ' moyen' : '';
  applyBase();
  appendAll(clear(el), [
    h('span', { class: 'gl-l1' },
      h('span', { class: `gl-st ${state}`, 'aria-hidden': 'true' }),
      h('span', { class: 'gl-name', text: doSessionName(s) }),
      pct != null ? h('span', { class: 'gl-pct', text: `${pct} %`, title: tp('net.ctx_used_tip') }) : null,
      tokensCurve(seriesEntry, curveTitle),
      job !== null ? h('span', { class: 'gl-job', text: job ? `⋯ ${job}` : '⋯',
        title: `${tp('act.thread_bg_job_agents', { agents: doSessionName(s) })} — ${tp('net.bg_job_tip')}` }) : null),
    h('span', { class: 'gl-l2', title: pm ? pm.titre : null, text: [machineName, model].filter(Boolean).join(' · ') }),
    h('span', { class: 'gl-l3' },
      h('span', { class: 'gl-tk', text: tokens === '—' ? '' : tokens }),
      pct != null ? h('span', { class: 'gl-gauge' + (cm && cm.stale ? ' perimee' : tier),
        title: age ? `${tp('ss.ctx_pct', { p: pct })} · ${age}` : tp('ss.ctx_pct', { p: pct }) },
        h('i', { style: `width:${Math.max(3, Math.min(100, pct))}%` }))
        // Cumulative token totals cannot yield %; show unmeasurable or error state instead.
        : em === 'echec' || em === 'cumul'
          ? h('span', { class: `gl-jg ${em}`, title: contextText(cm),
            text: em === 'cumul' ? tp('ss.ctx_unmeasurable') : contextText(cm) }) : null,
      pct != null && age ? h('span', { class: 'gl-age', text: `${pct} % · ${age}` }) : null),
    h('span', { class: 'gl-more' }, detailsSession(s))]);
}
