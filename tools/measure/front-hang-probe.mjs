const DELAY_MS = Number(process.env.FRONT_HANG_PROBE_MS) || 60000;
const live = new Map();
const realSetTimeout = globalThis.setTimeout;
const realSetInterval = globalThis.setInterval;
const realClearTimeout = globalThis.clearTimeout;
const realClearInterval = globalThis.clearInterval;

function where() {
  return (new Error().stack || '').split('\n').slice(3, 9).map((l) => l.trim()).join('\n    ');
}

function track(kind, real) {
  return function tracked(fn, ms, ...args) {
    if (typeof fn !== 'function') return real(fn, ms, ...args);
    const info = { kind, ms, stack: where() };
    let handle;
    const callback = kind === 'timeout'
      ? (...a) => { live.delete(handle); return fn(...a); }
      : (...a) => fn(...a);
    handle = real(callback, ms, ...args);
    live.set(handle, info);
    return handle;
  };
}

globalThis.setTimeout = track('timeout', realSetTimeout);
globalThis.setInterval = track('interval', realSetInterval);
globalThis.clearTimeout = (h) => { live.delete(h); return realClearTimeout(h); };
globalThis.clearInterval = (h) => { live.delete(h); return realClearInterval(h); };

const probe = realSetTimeout(() => {
  console.error(`[front-hang-probe] the process is still alive ${DELAY_MS} ms after start`);
  console.error(`[front-hang-probe] active resources: ${JSON.stringify(process.getActiveResourcesInfo())}`);
  for (const info of live.values()) {
    console.error(`[front-hang-probe] live ${info.kind} ${info.ms} ms, created at:\n    ${info.stack}`);
  }
  process.exit(1);
}, DELAY_MS);
probe.unref();
