import { tp } from '../i18n/i18n-pure.js';
import { instanceDayKey, formatDayMonth, formatHourMinute, formatHourMinuteSecond } from './formats-pure.ts';
import { instanceDateTime, now, recordServerClock } from './core-pure.ts';

export { now, recordServerClock };

// Returns any to avoid raising typecheck ceilings across 280+ callers in other folders.
export const $ = (sel: string, root?: ParentNode): any => (root || document).querySelector(sel);
// Returns any[] for the same reason as $.
export const $$ = (sel: string, root?: ParentNode): any[] => Array.from((root || document).querySelectorAll(sel));

export interface SessionPulse {
  waiting_until?: string | null;
  last_pulse_at?: string | null;
  last_seen_at?: string | null;
  state?: string | null;
}
export type HAttrs = Record<string, unknown>;

// Returns any for the same reason as $.
export function h(tag: string, attrs?: HAttrs | null, ...children: unknown[]): any {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v === null || v === undefined || v === false) continue;
    if (k === 'class') el.className = String(v);
    else if (k === 'text') el.textContent = String(v);
    else if (k.startsWith('on')) el.addEventListener(k.slice(2), (v as EventListener));
    else if (k === 'dataset') Object.assign(el.dataset, v);
    else if (k === 'style') {
      // CSP style-src 'self' blocks style attributes; CSSOM setProperty bypasses it.
      for (const decl of String(v).split(';')) {
        const i = decl.indexOf(':');
        if (i > 0) el.style.setProperty(decl.slice(0, i).trim(), decl.slice(i + 1).trim());
      }
    }
    else if (v === true) el.setAttribute(k, '');
    else el.setAttribute(k, String(v));
  }
  appendAll(el, children);
  return el;
}

export async function copyText(text: string): Promise<boolean> {
  try {
    if (navigator.clipboard && navigator.clipboard.writeText && window.isSecureContext !== false) {
      await navigator.clipboard.writeText(text);
      return true;
    }
  } catch (e) {}
  const ta = h('textarea', { class: 'copy-fold', readonly: true, 'aria-hidden': 'true', tabindex: '-1' });
  ta.value = text;
  document.body.appendChild(ta);
  let ok = false;
  try {
    ta.select();
    ta.setSelectionRange(0, text.length);
    ok = document.execCommand('copy');
  } catch (e) { ok = false; }
  ta.remove();
  return ok;
}

export function copyButton(text: () => string, tagLabel?: string): HTMLButtonElement {
  const b = h('button', { class: 'copy-b', type: 'button', text: tp('common.copy'), title: tagLabel || tp('common.copy'),
    'aria-label': tagLabel || tp('common.copy') });
  let timer: ReturnType<typeof setTimeout> | undefined;
  b.addEventListener('pointerdown', (ev: Event) => ev.stopPropagation());
  b.addEventListener('click', async (ev: Event) => {
    ev.stopPropagation();
    ev.preventDefault();
    const ok = await copyText(text());
    clearTimeout(timer);
    b.textContent = ok ? tp('common.copied') : tp('common.copy_denied');
    b.classList.toggle('ok', ok);
    b.classList.toggle('refus', !ok);
    if (!ok) b.title = tp('common.copy_denied_full');
    timer = setTimeout(() => {
      b.textContent = tp('common.copy');
      b.classList.remove('ok', 'refus');
      b.title = tagLabel || tp('common.copy');
    }, ok ? 1500 : 3000);
  });
  return b;
}

export function copyNotice(ok: boolean) {
  textNotice(ok ? tp('common.text_copied') : tp('common.copy_denied_full'), !ok);
}

export function textNotice(text: string, refused = false) {
  for (const x of document.querySelectorAll('.copy-notice')) x.remove();
  const a = h('div', { class: 'copy-notice' + (refused ? ' refus' : ''), role: 'status', text });
  document.body.appendChild(a);
  setTimeout(() => a.remove(), refused ? 3500 : 1600);
}

const SVG_NS = 'http://www.w3.org/2000/svg';

export function svgIcon(paths: string | string[], opts: {
  viewBox?: string;
  size?: number | string | null;
  className?: string;
  strokeWidth?: number | string | null;
} = {}): SVGSVGElement {
  const svg = document.createElementNS(SVG_NS, 'svg');
  svg.setAttribute('viewBox', opts.viewBox || '0 0 16 16');
  if (opts.size !== undefined && opts.size !== null) {
    svg.setAttribute('width', String(opts.size));
    svg.setAttribute('height', String(opts.size));
  }
  svg.setAttribute('aria-hidden', 'true');
  if (opts.className) svg.setAttribute('class', opts.className);
  const list = Array.isArray(paths) ? paths : [paths];
  for (const d of list) {
    const p = document.createElementNS(SVG_NS, 'path');
    p.setAttribute('d', d);
    if (opts.strokeWidth !== undefined && opts.strokeWidth !== null) {
      p.setAttribute('fill', 'none');
      p.setAttribute('stroke', 'currentColor');
      p.setAttribute('stroke-width', String(opts.strokeWidth));
      p.setAttribute('stroke-linejoin', 'round');
      p.setAttribute('stroke-linecap', 'round');
    }
    svg.appendChild(p);
  }
  return svg;
}

export function appendAll(el: Node, children: unknown[]) {
  for (const c of children) {
    if (c === null || c === undefined || c === false) continue;
    if (Array.isArray(c)) appendAll(el, c);
    else if (typeof c === 'string' || typeof c === 'number') el.appendChild(document.createTextNode(String(c)));
    else if (c instanceof Node) el.appendChild(c);
    else el.appendChild(document.createTextNode(String(c)));
  }
}

export function clear<N extends Node>(el: N): N { while (el.firstChild) el.removeChild(el.firstChild); return el; }

export function ifText(el: Element | null | undefined, text: string) { if (el && el.textContent !== text) el.textContent = text; }

export function plural(n: number, one: string, many?: string): string { return `${n} ${n > 1 ? (many || one + 's') : one}`; }

export const fmtHM = { format: (d: Date) => formatHourMinute(d) };
export const fmtHMS = { format: (d: Date) => formatHourMinuteSecond(d) };

export function parse(iso: string | null | undefined): Date | null {
  if (!iso) return null;
  // Server returns microseconds; some browsers only parse 3 fractional digits.
  const d = new Date(String(iso).replace(/(\.\d{3})\d+/, '$1'));
  return isNaN(d.getTime()) ? null : d;
}

export function when(iso: string | null | undefined): string {
  const d = parse(iso);
  if (!d) return '—';
  const same = instanceDayKey(d) === instanceDayKey(new Date());
  return same ? formatHourMinute(d) : `${formatDayMonth(d)} ${formatHourMinute(d)}`;
}

export const timeDateWhen = instanceDateTime;

export function span(seconds: number): string {
  const s = Math.max(0, Math.round(seconds));
  if (s < 60) return `${s} s`;
  const m = Math.floor(s / 60);
  if (m < 120) return `${m} min`;
  const hrs = Math.floor(m / 60);
  if (hrs < 48) return `${hrs} h`;
  return `${Math.floor(hrs / 24)} ${tp('time.days_suffix')}`;
}

export function ageS(iso: string | null | undefined): number | null {
  const d = parse(iso);
  return d ? Math.max(0, (now() - d.getTime()) / 1000) : null;
}

export function lifeAgeS(s: SessionPulse): number {
  const until = parse(s.waiting_until);
  if (until && until.getTime() > now()) return 0;
  const v = ([ageS(s.last_pulse_at), ageS(s.last_seen_at)].filter((x) => x !== null) as number[]);
  return v.length ? Math.min(...v) : Infinity;
}

export function viewText(s: SessionPulse): string {
  const age = lifeAgeS(s);
  return age === Infinity ? tp('core.no_pulse') : age < 45 ? tp('core.pulse_now') : tp('core.pulse_ago', { span: span(age) });
}

export function agoView(s: SessionPulse): string | null {
  if (s.state === 'listening' || s.state === 'busy') return null;
  return viewText(s);
}

export function ago(iso: string | null | undefined): string {
  const d = parse(iso);
  if (!d) return tp('time.never');
  // Use server clock offset since client clocks can drift.
  const s = (now() - d.getTime()) / 1000;
  return s < 45 ? tp('time.just_now') : tp('time.ago', { span: span(s) });
}
