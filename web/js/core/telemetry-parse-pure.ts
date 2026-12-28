export const LOOP_STEP_MS = 250;
export const LOOP_FREEZE_THRESHOLD_MS = 120;
const SLEEP_CAP_MS = 30000;
export const JS_ERROR_MAX_MESSAGE_LEN = 500;

const RE_SEG_ID = /^(?:\d+|[td]\d+)$/;
const RE_URL_QUERY = /(https?:\/\/[^\s?#]+)\?[^\s#]*/gi;
const RE_BEARER = /\b(Bearer)\s+[A-Za-z0-9._~+/=-]+/gi;
const RE_SECRET_KV = /\b(token|secret|password|passwd|api[_-]?key|authorization|cookie)\s*([:=])\s*([^\s,;'"&]+)/gi;
const RE_URL_CREDS = /(https?:\/\/)[^@\s/]+@/gi;

export interface ServerTiming {
  totalMs: number | null;
  dbWaitMs: number | null;
  dbExecMs: number | null;
}

export interface FrameScript {
  duration: number;
  forcedStyleAndLayoutDuration?: number;
  sourceURL?: string;
  sourceFunctionName?: string;
  invoker?: string;
}

export interface FrameEntry {
  startTime: number;
  duration: number;
  styleAndLayoutStart?: number;
  scripts?: FrameScript[];
}

export function sanitizeErrorText(raw: unknown, maxLen = JS_ERROR_MAX_MESSAGE_LEN): string {
  let text = String(raw == null ? '' : raw)
    .replace(/[\r\n\t]+/g, ' ')
    .replace(/\s+/g, ' ')
    .trim();
  if (!text) return '';
  text = text.replace(RE_URL_CREDS, '$1');
  text = text.replace(RE_URL_QUERY, '$1');
  text = text.replace(RE_BEARER, '$1 [redacted]');
  text = text.replace(RE_SECRET_KV, '$1$2[redacted]');
  const limit = Number.isFinite(maxLen) && maxLen > 0 ? Math.floor(maxLen) : JS_ERROR_MAX_MESSAGE_LEN;
  if (text.length > limit) {
    text = text.slice(0, limit);
  }
  return text;
}

export function sanitizeErrorFilename(raw: unknown): string {
  const s = String(raw || '').trim();
  if (!s) return '';
  let out = s.split('#')[0].split('?')[0];
  out = out.replace(RE_URL_CREDS, '$1');
  try {
    if (/^https?:\/\//i.test(out)) {
      out = new URL(out).pathname || out;
    }
  } catch (e) {
  }
  return out.slice(0, 200);
}

export function extractRejectionMessage(reason: unknown): string {
  if (reason == null) return 'Unhandled promise rejection';
  if (typeof reason === 'string') return sanitizeErrorText(reason) || 'Unhandled promise rejection';
  if (typeof reason === 'object') {
    const like = (reason as { name?: unknown; message?: unknown });
    const name = typeof like.name === 'string' ? like.name.trim() : '';
    const msg = typeof like.message === 'string' ? like.message.trim() : '';
    if (name && msg) return sanitizeErrorText(`${name}: ${msg}`);
    if (msg) return sanitizeErrorText(msg);
    if (name) return sanitizeErrorText(name);
  }
  return sanitizeErrorText(String(reason)) || 'Unhandled promise rejection';
}

export function formatSelectAction(label: string | null | undefined, optionText: string | null | undefined): string {
  const cleanLabel = String(label || '').trim().replace(/\s+/g, ' ').slice(0, 28);
  const cleanOpt = String(optionText || '').trim().replace(/\s+/g, ' ').slice(0, 32);
  if (cleanLabel && cleanOpt) return `select « ${cleanLabel}: ${cleanOpt} »`;
  if (cleanLabel) return `select « ${cleanLabel} »`;
  if (cleanOpt) return `select « ${cleanOpt} »`;
  return '';
}

export function isTelemetryRoute(path: unknown): boolean {
  const p = String(path || '').split('?')[0];
  return p.endsWith('/ui/telemetry') || p.endsWith('/ui/telemetry/reset');
}

export function normalizeFrontRoute(path: unknown): string {
  const raw = String(path || '/').split('?')[0].trim() || '/';
  const segs = raw.split('/');
  const out: string[] = [];
  let previous = '';
  for (const s of segs) {
    if (!s) { out.push(''); continue; }
    if (RE_SEG_ID.test(s)) out.push('{id}');
    else if ((previous === 'enrollments' || previous === 'machines') && s !== 'approve' && s !== 'deny' && s !== 'revoke') {
      out.push('{cible}');
    } else out.push(s);
    previous = s;
  }
  const norm = out.join('/');
  return norm.startsWith('/') ? norm : '/' + norm;
}

export function readServerTiming(header: unknown): ServerTiming | null {
  if (!header || typeof header !== 'string') return null;
  const out: ServerTiming = { totalMs: null, dbWaitMs: null, dbExecMs: null };
  let seen = false;
  for (const part of header.split(',')) {
    const chunkList = part.trim().split(';').map((x) => x.trim());
    const name = chunkList[0];
    if (!name) continue;
    let hard = null;
    for (let i = 1; i < chunkList.length; i++) {
      if (chunkList[i].startsWith('dur=')) {
        const v = Number(chunkList[i].slice(4));
        if (Number.isFinite(v) && v >= 0) hard = v;
      }
    }
    if (hard === null) continue;
    if (name === 'total') { out.totalMs = hard; seen = true; }
    else if (name === 'db_wait') { out.dbWaitMs = hard; seen = true; }
    else if (name === 'db_exec') { out.dbExecMs = hard; seen = true; }
  }
  return seen ? out : null;
}

export function imageSummary(entryList: FrameEntry[] | null | undefined, startMs: number, endMs: number): string {
  const within = (entryList || []).filter((e) => e.startTime < endMs && e.startTime + e.duration > startMs);
  if (!within.length) return 'aucune image longue';
  let total = 0; let page = 0;
  let worst: FrameScript | null = null;
  for (const e of within) {
    total += e.duration;
    if (e.styleAndLayoutStart) page += e.startTime + e.duration - e.styleAndLayoutStart;
    for (const s of e.scripts || []) {
      page += s.forcedStyleAndLayoutDuration || 0;
      if (!worst || s.duration > worst.duration) worst = s;
    }
  }
  let said = `images ${Math.round(total)} ms, mise en page ${Math.round(page)}`;
  if (worst) {
    const file = String(worst.sourceURL || '').split('?')[0].split('/').pop();
    const name = worst.sourceFunctionName || worst.invoker || '';
    said += ` · ${[file, name].filter(Boolean).join(':').slice(0, 48)} ${Math.round(worst.duration)}`;
  }
  return said;
}

export function evaluateLoopDrift({
  attenduMs: expectedMs = LOOP_STEP_MS,
  reelMs: actualMs = 0,
  documentCache = false,
  lastLongtaskMs = -Infinity,
  maintenantMs: nowMs = 0,
} = {}) {
  if (documentCache) return 0;
  if (!Number.isFinite(actualMs) || actualMs >= SLEEP_CAP_MS) return 0;
  const excess = actualMs - expectedMs;
  if (excess < LOOP_FREEZE_THRESHOLD_MS) return 0;
  if (Number.isFinite(lastLongtaskMs) && (nowMs - lastLongtaskMs) <= actualMs + 80) {
    return 0;
  }
  return Math.round(excess * 10) / 10;
}
