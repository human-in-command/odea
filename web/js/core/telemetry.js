
import { current, threadId } from '../shell/state.js';
import {
  LOOP_STEP_MS,
  LONGTASK_THRESHOLD_MS,
  createFrontCollector,
  isTelemetryRoute,
  evaluateLoopDrift,
  readServerTiming,
  imageSummary,
  extractRejectionMessage,
  formatSelectAction,
} from './telemetry-pure.js';

/** @typedef {import('./telemetry-pure.js').FrameEntry} FrameEntry */
/**
 * @typedef {object} CallInfo
 * @property {string} method
 * @property {string} path
 * @property {number} status
 * @property {number} durationMs
 * @property {boolean} [cache304]
 * @property {boolean} [pollTimeout]
 * @property {unknown} [rawServerTiming]
 */

const collector = createFrontCollector();
let started = false;
/** @type {unknown} */
let loopTimer = null;
/** @type {unknown} */
let sendTimer = null;
let perfLongtaskLast = -Infinity;
let actionLast = '';
/** @type {FrameEntry[]|null} */
let images = null;

function perfNow() {
  return (typeof performance !== 'undefined' && performance.now) ? performance.now() : Date.now();
}

function currentScreen() {
  if (!current) return 'demarrage';
  if (current === 'threads' && threadId != null) return `fils/${threadId}`;
  return current;
}

/**
 * @param {Record<string, unknown>|null|undefined} record
 */
export function recordCallFront(record) {
  if (!record || isTelemetryRoute(record.path)) return;
  const info = /** @type {CallInfo} */ (record);
  collector.noteCall({
    method: info.method,
    path: info.path,
    status: info.status,
    durationMs: info.durationMs,
    cache304: !!info.cache304,
    pollDelay: !!info.pollTimeout,
    serverTiming: readServerTiming(info.rawServerTiming),
    view: currentScreen(),
  });
}

/**
 * @param {{ kind: string, step?: string, durationMs?: number, detail?: string }} sample
 */
export function recordNetworkTelemetry(sample) {
  const ev = collector.recordNetworkEvent(sample);
  if (sample.kind === 'network_open_stalled' || sample.kind === 'webgl_context_lost') {
    void pushBatchServer();
  }
  return ev;
}

/**
 * @template T
 * @param {string} view
 * @param {string} detail
 * @param {() => T} launch
 * @returns {T}
 */
export function measureRenderedInteraction(view, detail, launch) {
  const t0 = perfNow();
  /** @type {T} */
  let res;
  try {
    res = launch();
  } catch (e) {
    collector.noteRender(view, perfNow() - t0, undefined, detail);
    throw e;
  }
  const finish = () => {
    const isHidden = typeof document !== 'undefined' && document.hidden;
    if (typeof requestAnimationFrame === 'function' && !isHidden) {
      requestAnimationFrame(() => collector.noteRender(view, perfNow() - t0, undefined, detail));
    } else {
      collector.noteRender(view, perfNow() - t0, undefined, detail);
    }
  };
  if (res && typeof (/** @type {{ then?: unknown }} */ (res)).then === 'function') {
    /** @type {Promise<unknown>} */ (/** @type {unknown} */ (res)).then(finish, finish);
  } else {
    finish();
  }
  return res;
}

/**
 * @template T
 * @param {string} view
 * @param {() => T} launch
 * @returns {T}
 */
export function measureRenderedView(view, launch) {
  const t0 = perfNow();
  /** @type {T} */
  let res;
  try {
    res = launch();
  } catch (e) {
    collector.noteRender(view, perfNow() - t0);
    throw e;
  }
  const finish = () => {
    if (typeof requestAnimationFrame === 'function' && !document.hidden) {
      requestAnimationFrame(() => collector.noteRender(view, perfNow() - t0));
    } else {
      collector.noteRender(view, perfNow() - t0);
    }
  };
  if (res && typeof (/** @type {{ then?: unknown }} */ (res)).then === 'function') {
    /** @type {Promise<unknown>} */ (/** @type {unknown} */ (res)).then(finish, finish);
  } else {
    finish();
  }
  return res;
}

async function pushBatchServer() {
  if (document.hidden) return;
  const batch = collector.takeBatch(25);
  if (!batch.length) return;
  try {
    await fetch('/api/v3/ui/telemetry', {
      method: 'POST',
      credentials: 'same-origin',
      cache: 'no-store',
      headers: {
        'X-Odea-Interface': '1',
        'Content-Type': 'application/json',
      },
      body: JSON.stringify({ events: batch }),
    });
  } catch (e) {
  }
}

// Wait 200ms so long-animation-frame observer entries arrive after the loop probe step.
/** @param {number} freeze @param {number} end */
function recordFreeze(freeze, end) {
  const screen = currentScreen();
  const action = actionLast;
  const ts = new Date().toISOString();
  if (!images) {
    collector.noterFreeze('freeze_boucle', freeze, screen, action, ts);
    return;
  }
  setTimeout(() => {
    const cause = imageSummary(images, end - freeze - LOOP_STEP_MS, end);
    collector.noterFreeze('freeze_boucle', freeze, screen, [action, cause].filter(Boolean).join(' · '), ts);
  }, 200);
}

function armLoop() {
  clearInterval(loopTimer);
  let expected = perfNow() + LOOP_STEP_MS;
  loopTimer = setInterval(() => {
    const now = perfNow();
    const actualMs = now - (expected - LOOP_STEP_MS);
    expected = now + LOOP_STEP_MS;
    const freeze = evaluateLoopDrift({
      attenduMs: LOOP_STEP_MS,
      reelMs: actualMs,
      documentCache: document.hidden,
      lastLongtaskMs: perfLongtaskLast,
      maintenantMs: now,
    });
    if (freeze > 0) recordFreeze(freeze, now);
  }, LOOP_STEP_MS);
}

export function startTelemetry() {
  if (started) return;
  started = true;

  document.addEventListener('click', (ev) => {
    const target = /** @type {Element|null} */ (ev.target);
    const t = target && target.closest && target.closest('button, a, [role="button"]');
    if (!t) return;
    const txt = (t.getAttribute('aria-label') || t.textContent || '').trim().replace(/\s+/g, ' ').slice(0, 48);
    if (txt) actionLast = `clic « ${txt} »`;
  }, { capture: true, passive: true });

  document.addEventListener('change', (ev) => {
    const target = /** @type {Element|null} */ (ev.target);
    if (!target || target.tagName !== 'SELECT') return;
    const sel = /** @type {HTMLSelectElement} */ (target);
    const opt = sel.selectedOptions && sel.selectedOptions[0]
      ? sel.selectedOptions[0].textContent
      : (sel.options && sel.selectedIndex >= 0 && sel.options[sel.selectedIndex]
        ? sel.options[sel.selectedIndex].textContent
        : sel.value);
    const lbl = sel.getAttribute('aria-label') || sel.getAttribute('name') || '';
    const formatted = formatSelectAction(lbl, opt);
    if (formatted) actionLast = formatted;
  }, { capture: true, passive: true });

  window.addEventListener('error', (ev) => {
    try {
      const msg = (ev && ev.message) || (ev && ev.error && ev.error.message) || 'Script error';
      collector.recordJSError({
        kind: 'js_error',
        message: msg,
        filename: (ev && ev.filename) || '',
        lineno: (ev && ev.lineno) || 0,
        colno: (ev && ev.colno) || 0,
        view: currentScreen(),
      });
    } catch (e) {}
  });

  window.addEventListener('unhandledrejection', (ev) => {
    try {
      collector.recordJSError({
        kind: 'js_unhandled_rejection',
        message: extractRejectionMessage(ev ? ev.reason : null),
        filename: '',
        lineno: 0,
        colno: 0,
        view: currentScreen(),
      });
    } catch (e) {}
  });

  if (typeof PerformanceObserver === 'function') {
    try {
      const types = PerformanceObserver.supportedEntryTypes || [];
      if (types.includes('longtask')) {
        const obs = new PerformanceObserver((list) => {
          if (document.hidden) return;
          for (const entry of list.getEntries()) {
            if (entry.duration >= LONGTASK_THRESHOLD_MS) {
              perfLongtaskLast = perfNow();
              collector.noterFreeze('freeze_longtask', entry.duration, currentScreen(), actionLast);
            }
          }
        });
        obs.observe({ type: 'longtask', buffered: true });
      }
    } catch (e) {}
  }

  if (typeof PerformanceObserver === 'function'
      && (PerformanceObserver.supportedEntryTypes || []).includes('long-animation-frame')) {
    try {
      /** @type {FrameEntry[]} */
      const frames = [];
      images = frames;
      new PerformanceObserver((list) => {
        frames.push(...list.getEntries());
        frames.splice(0, frames.length - 20);
      }).observe({ type: 'long-animation-frame' });
    } catch (e) { images = null; }
  }

  armLoop();
  document.addEventListener('visibilitychange', () => {
    if (document.hidden) {
      pushBatchServer();
      clearInterval(loopTimer);
    } else {
      armLoop();
    }
  });

  clearInterval(sendTimer);
  sendTimer = setInterval(pushBatchServer, 10000);
}
