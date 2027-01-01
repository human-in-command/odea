
export type WakeupLine = {
  number?: number;
  body?: string;
  next_label?: string|null;
  cadence?: string|null;
  times?: number|null;
  set_by?: string|null;
  set_by_session?: number|string|null;
  end_label?: string|null;
  finished_label?: string|null;
};

export type Preset = {
  id: number|string;
  title: string;
  content: string;
};

export type PreviewReply = {
  summary?: string;
  count?: number;
  first?: string;
};

export type PanelState = {
  tab?: string;
  notch?: number;
  repeat?: boolean;
  day?: string;
  time?: string;
  nextRound?: string;
  recurringDays?: string[];
  recurringTime?: string;
  boundMode?: string;
  occurrences?: number|string|null;
  untilDate?: string;
};

export type ScheduleResult = {
  payload?: Record<string, unknown>;
  error?: string;
  field?: string;
};

export type DurationNotch = {
  code: string;
  minutes: number;
  label?: string;
  key?: string;
  milestone?: string;
};

import { tn, tp } from '../i18n/i18n-pure.ts';
import { LIMITS } from '../core/limits-pure.ts';
import { instanceParts } from '../core/formats-pure.ts';

export function wakeupLine(r: WakeupLine): string {
  const chunkList = [];
  if (r.next_label) chunkList.push(tp('rev.next_x', { quand: r.next_label }));
  if (r.cadence) chunkList.push(r.cadence);
  if (r.times) chunkList.push(tp('rev.n_times', { n: r.times }));
  return chunkList.join(' · ');
}

export function setBy(r: WakeupLine): string {
  if (!r.set_by) return '';
  return tp('rev.set_by', { qui: r.set_by_session ? `${r.set_by} #${r.set_by_session}` : r.set_by });
}

export function cardSummary(activeOnes: WakeupLine[]|null|undefined, terminatedOnes: WakeupLine[]|null|undefined): string {
  const a = (activeOnes || []).length;
  const t = (terminatedOnes || []).length;
  if (!a && !t) return tp('rev.none');
  const nA = a ? tn('rev.n_active', a) : tp('rev.none_active');
  return t ? `${nA} · ${tn('rev.n_done', t)}` : nA;
}

export const DAYS = [
  { id: 'lun', key: 'rev.weekday_mon' }, { id: 'mar', key: 'rev.weekday_tue' }, { id: 'mer', key: 'rev.weekday_wed' },
  { id: 'jeu', key: 'rev.weekday_thu' }, { id: 'ven', key: 'rev.weekday_fri' }, { id: 'sam', key: 'rev.weekday_sat' },
  { id: 'dim', key: 'rev.weekday_sun' },
];

export function daysCsv(days: string[]|null|undefined): string {
  const wantedList = new Set(days || []);
  return DAYS.filter((j) => wantedList.has(j.id)).map((j) => j.id).join(',');
}

// The server's wake-up bounds, read from the generated limits module.
export const TEXT_MAX = LIMITS.wakeupBodyMaxLen;
export const TIMES_MAX = LIMITS.wakeupTimesMax;

export function stepCount(value: unknown, delta: number): number {
  const t = String(value == null ? '' : value).trim();
  const v = /^\d+$/.test(t) ? Number(t) : 0;
  return Math.min(TIMES_MAX, Math.max(1, v + delta));
}

// Uses Intl instance time zone so DST transitions resolve accurately regardless of browser TZ.
export function instanceTimeOf(moment?: Date|null|undefined): {date: string, time: string, weekday: number} {
  const p = instanceParts(moment || new Date());
  const date = `${p.year}-${p.month}-${p.day}`;
  const dow = new Date(`${date}T00:00:00Z`).getUTCDay();
  return { date, time: `${p.hour}:${p.minute}`, weekday: dow === 0 ? 7 : dow };
}

export function today(moment?: Date|null|undefined): string {
  return instanceTimeOf(moment).date;
}

// Calendar-day shift in UTC to avoid DST hour-offset drift.
export function addDays(date: string, k: number): string {
  const d = new Date(`${date}T00:00:00Z`);
  d.setUTCDate(d.getUTCDate() + k);
  return d.toISOString().slice(0, 10);
}

const TIME_OK = /^([01]\d|2[0-3]):[0-5]\d$/;
function dateOk(d: unknown): d is string {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(String(d || ''));
  return !!m && Number(m[2]) >= 1 && Number(m[2]) <= 12 && addDays(String(d), 0) === d;
}

export function previewSummary(rep: PreviewReply|null|undefined): string {
  if (!rep || !rep.summary) return '';
  if (!rep.count || rep.count <= 1 || !rep.first) return rep.summary;
  return tp('rev.first_due', { resume: rep.summary, premier: rep.first });
}

export function presetOptions(presets: Preset[]|null|undefined): {value: string, label: string}[] {
  return (presets || []).map((p) => ({ value: String(p.id), label: p.title }));
}

export function presetText(presets: Preset[]|null|undefined, id: unknown): string {
  const p = (presets || []).find((x) => String(x.id) === String(id));
  return p ? p.content : '';
}

export function terminatedLine(r: WakeupLine): string {
  const head = [r.end_label, r.finished_label].filter(Boolean).join(' ');
  return [head, r.times ? tp('rev.n_times', { n: r.times }) : ''].filter(Boolean).join(' · ');
}

export function wakeupsSig(list: WakeupLine[]|null|undefined, terminatedOnes?: WakeupLine[]|null|undefined): string {
  const line = (r: WakeupLine) => [r.number, r.body, r.next_label, r.cadence, r.times, r.set_by,
    r.set_by_session, r.end_label, r.finished_label, 'structure_origin' in r];
  return JSON.stringify([(list || []).map(line), (terminatedOnes || []).map(line)]);
}

// Technical horizon for unbounded recurring wake-ups; stops on thread close and remains renewable.
const DEFAULT_OPEN_END = '1an';

// Each code matches server/internal/domain/messaging_wakeup_parse.go::parseFlexibleDuration.
export const DURATION_NOTCHES: DurationNotch[] = [
  { code: '5m', minutes: 5, label: '5 min', milestone: '5m' },
  { code: '10m', minutes: 10, label: '10 min' },
  { code: '15m', minutes: 15, label: '15 min', milestone: '15m' },
  { code: '20m', minutes: 20, label: '20 min' },
  { code: '30m', minutes: 30, label: '30 min', milestone: '30m' },
  { code: '45m', minutes: 45, label: '45 min' },
  { code: '1h', minutes: 60, label: '1 h' },
  { code: '1h30', minutes: 90, label: '1 h 30', milestone: '1h30' },
  { code: '2h', minutes: 120, label: '2 h' },
  { code: '3h', minutes: 180, label: '3 h' },
  { code: '4h', minutes: 240, label: '4 h', milestone: '4h' },
  { code: '6h', minutes: 360, label: '6 h' },
  { code: '8h', minutes: 480, label: '8 h' },
  { code: '12h', minutes: 720, label: '12 h' },
  { code: '1j', minutes: 1440, key: 'rev.in_1d', milestone: '1j' },
  { code: '2j', minutes: 2880, key: 'rev.in_2d' },
  { code: '3j', minutes: 4320, key: 'rev.in_3d', milestone: '3j' },
  { code: '7j', minutes: 10080, key: 'rev.in_1w', milestone: '1sem' },
];

export const notchLabel = (notch: DurationNotch): string => (notch.key ? tp(notch.key) : notch.label || '');

// Function (not constant) so labels track live language switches.
export const shortDays = () => [tp('rev.day_short_mon'), tp('rev.day_short_tue'), tp('rev.day_short_wed'),
  tp('rev.day_short_thu'), tp('rev.day_short_fri'), tp('rev.day_short_sat'), tp('rev.day_short_sun')];

export function notchOfDurationCode(code: string): number {
  const idx = DURATION_NOTCHES.findIndex((c) => c.code === code);
  return idx >= 0 ? idx : 4;
}

export function cursorPercent(val: number|string, min: number|string, max: number|string): number {
  const span = Number(max) - Number(min);
  if (!(span > 0)) return 0;
  const p = ((Number(val) - Number(min)) / span) * 100;
  return Math.max(0, Math.min(100, Math.round(p * 10) / 10));
}

function minutesOfTime(hhmm: unknown): number {
  const s = String(hhmm || '').trim();
  if (!TIME_OK.test(s)) return 9 * 60;
  return Number(s.slice(0, 2)) * 60 + Number(s.slice(3, 5));
}

function timeOfMinutes(total: unknown): string {
  const m = ((Math.round(Number(total) || 0) % 1440) + 1440) % 1440;
  const h = Math.floor(m / 60);
  const mi = m % 60;
  return `${String(h).padStart(2, '0')}:${String(mi).padStart(2, '0')}`;
}

export function notchOfTime(hhmm: unknown): number {
  return Math.min(95, Math.max(0, Math.round(minutesOfTime(hhmm) / 15) % 96));
}
export function timeOfNotch(notch: unknown): string {
  const c = Math.min(95, Math.max(0, Math.round(Number(notch) || 0)));
  return timeOfMinutes(c * 15);
}

export function shiftTime(hhmm: unknown, deltaMinutes: unknown): string {
  return timeOfMinutes(minutesOfTime(hhmm) + Number(deltaMinutes || 0));
}

export function chosenDateLabel(dateIso: string|null|undefined, now: Date|null|undefined): string {
  if (!dateOk(dateIso)) return tp('rev.date');
  const todayKey = instanceTimeOf(now).date;
  if (dateIso === todayKey) return tp('rev.today');
  if (dateIso === addDays(todayKey, 1)) return tp('rev.tomorrow');
  const d = new Date(`${dateIso}T00:00:00Z`);
  const dow = d.getUTCDay() === 0 ? 7 : d.getUTCDay();
  return `${shortDays()[dow - 1]} ${dateIso.slice(8, 10)}/${dateIso.slice(5, 7)}`;
}

export function dueIn(now: Date|null|undefined, minuteCount: unknown): string {
  const base = now instanceof Date ? now : new Date();
  const target = new Date(base.getTime() + Number(minuteCount || 0) * 60000);
  const todayKey = instanceTimeOf(base).date;
  const p = instanceTimeOf(target);
  if (p.date === todayKey) return tp('rev.due_today', { heure: p.time });
  if (p.date === addDays(todayKey, 1)) return tp('rev.due_tomorrow', { heure: p.time });
  return `→ ${shortDays()[p.weekday - 1]} ${p.date.slice(8, 10)}/${p.date.slice(5, 7)} · ${p.time}`;
}

export function upcomingDays(now: Date|null|undefined): {date: string, label: string}[] {
  const todayKey = instanceTimeOf(now).date;
  const out = [
    { date: todayKey, label: tp('rev.today_short') },
    { date: addDays(todayKey, 1), label: tp('rev.tomorrow') },
  ];
  for (let k = 2; k <= 4; k += 1) {
    const dt = addDays(todayKey, k);
    const d = new Date(`${dt}T00:00:00Z`);
    const dow = d.getUTCDay() === 0 ? 7 : d.getUTCDay();
    out.push({ date: dt, label: `${shortDays()[dow - 1]} ${dt.slice(8, 10)}` });
  }
  return out;
}

export function initialStateOptionA(now: Date|null|undefined): Required<Omit<PanelState, 'boundMode' | 'occurrences'>> & {boundMode: string, occurrences: number} {
  const { date, time } = instanceTimeOf(now);
  const nextRound = `${String((Number(time.slice(0, 2)) + 1) % 24).padStart(2, '0')}:00`;
  return {
    tab: 'in',
    notch: 4,
    repeat: false,
    day: addDays(date, 1),
    time: '09:00',
    nextRound: nextRound,
    recurringDays: ['lun', 'mar', 'mer', 'jeu', 'ven'],
    recurringTime: '09:00',
    boundMode: 'open',
    occurrences: 5,
    untilDate: addDays(date, 14),
  };
}

function boundedBody(state: PanelState): ScheduleResult {
  const mode = state.boundMode || 'open';
  if (mode === 'open') return { payload: { until: DEFAULT_OPEN_END } };
  if (mode === 'occurrences') {
    const t = String(state.occurrences == null ? '' : state.occurrences).trim();
    const count = /^\d+$/.test(t) ? Number(t) : NaN;
    if (!(count >= 1 && count <= TIMES_MAX)) {
      return { error: tp('rev.err_times', { max: TIMES_MAX }), field: 'occurrences' };
    }
    return { payload: { times: count } };
  }
  const d = String(state.untilDate || '').trim();
  if (!dateOk(d)) return { error: tp('rev.err_end_date'), field: 'until' };
  return { payload: { until: d } };
}

export function scheduleBodyOptionA(state: PanelState, now: Date|null|undefined): ScheduleResult {
  const tab = state && state.tab;
  if (tab === 'recurring') {
    const days = daysCsv(state.recurringDays);
    if (!days) return { error: tp('rev.err_weekdays'), field: 'days' };
    const h = String(state.recurringTime || '').trim();
    if (!TIME_OK.test(h)) return { error: tp('rev.err_time'), field: 'value' };
    const b = boundedBody(state);
    if (b.error) return b;
    return { payload: { to: h, every: days, ...b.payload } };
  }
  if (tab === 'date') {
    const d = String(state.day || '').trim();
    const h = String(state.time || '').trim();
    if (!dateOk(d) || !TIME_OK.test(h)) {
      return { error: tp('rev.err_date_time'), field: 'value' };
    }
    const p = instanceTimeOf(now);
    // Sending 'to' avoids a 422 past-deadline error if today's time already passed or crossed midnight.
    if (d <= p.date) return { payload: { to: h } };
    return { payload: { at: `${d} ${h}` } };
  }
  const idx = Number(state && state.notch);
  const notch = Number.isInteger(idx) && idx >= 0 && idx < DURATION_NOTCHES.length ? DURATION_NOTCHES[idx] : null;
  if (!notch) return { error: tp('rev.err_in'), field: 'value' };
  if (!state.repeat) return { payload: { in: notch.code } };
  const b = boundedBody(state);
  if (b.error) return b;
  return { payload: { in: notch.code, every_interval: notch.code, ...b.payload } };
}

export function creationBodyOptionA(rawText: unknown, state: PanelState, now: Date|null|undefined): ScheduleResult {
  const text = String(rawText == null ? '' : rawText);
  const trimmed = text.trim();
  if (!trimmed) return { error: tp('rev.err_text'), field: 'text' };
  if (trimmed.length > TEXT_MAX) {
    return { error: tp('rev.err_text_long', { n: trimmed.length, max: TEXT_MAX }), field: 'text' };
  }
  const r = scheduleBodyOptionA(state, now);
  if (r.error) return r;
  return { payload: { body: text, ...r.payload } };
}

// Strip technical 1-year cap from preview summary when recurring bound is open-ended.
export function summaryOptionA(rep: PreviewReply|null|undefined, state: PanelState|null|undefined): string {
  if (!rep || !rep.summary) return '';
  if (!rep.count || rep.count <= 1) return rep.summary;
  const unbounded = !state || !state.boundMode || state.boundMode === 'open';
  if (unbounded) {
    const head = String(rep.summary).split(', de ')[0];
    return rep.first ? tp('rev.from_first', { tete: head, premier: rep.first }) : head;
  }
  return previewSummary(rep);
}
