// @ts-check
/*
 * Odea v2 — the user's interface, wakeups-pure.js:
 * the scheduled wake-ups of a thread (the user wanted to see wake-ups, including those that
 * woke nobody). The "Wake-ups" card of the thread sheet and the line of an occurrence in the
 * thread.
 *
 * Pure logic (neither DOM nor network; imports only the translation, `tp` / `tn` of
 * i18n-pure.js): unit tests in tests/front/wakeups/wakeup-delivery-and-card.test.mjs. Times arrive already readable
 * from the server (`prochain`, `cadence`: Paris time).
 */

/**
 * What the server tells of a wake-up occurrence's delivery (the message's `wakeup` field).
 * @typedef {object} DeliveryInfo
 * @property {number|null} [livre_a] sessions it was delivered to
 * @property {number|null} [recu_par] sessions that received it since
 */

/**
 * A wake-up line as the thread lists it (active or finished), the fields the sheet shows.
 * @typedef {object} WakeupLine
 * @property {number} [number]
 * @property {string} [body]
 * @property {string|null} [next_label]
 * @property {string|null} [cadence]
 * @property {number|null} [times]
 * @property {string|null} [set_by]
 * @property {number|string|null} [set_by_session]
 * @property {string|null} [end_label]
 * @property {string|null} [finished_label]
 */

/**
 * A saved preset of the user, as the wake-up form lists it.
 * @typedef {object} Preset
 * @property {number|string} id
 * @property {string} title
 * @property {string} content
 */

/**
 * The preview of a schedule from `POST …/reveils/apercu`.
 * @typedef {object} PreviewReply
 * @property {string} [summary]
 * @property {number} [count]
 * @property {string} [first]
 */

/**
 * The panel state of the "when" form (option A): the tab, the notch, the bounds.
 * @typedef {object} PanelState
 * @property {string} [tab]
 * @property {number} [notch]
 * @property {boolean} [repeat]
 * @property {string} [day]
 * @property {string} [time]
 * @property {string} [nextRound]
 * @property {string[]} [recurringDays]
 * @property {string} [recurringTime]
 * @property {string} [boundMode]
 * @property {number|string|null} [occurrences]
 * @property {string} [untilDate]
 */

/**
 * A result of the body builders: the server body, or the field in error and its message.
 * @typedef {object} ScheduleResult
 * @property {Record<string, unknown>} [payload]
 * @property {string} [error]
 * @property {string} [field]
 */

/**
 * A notch of the duration slider.
 * @typedef {object} DurationNotch
 * @property {string} code
 * @property {number} minutes
 * @property {string} [label]
 * @property {string} [key]
 * @property {string} [milestone]
 */

import { tn, tp } from '../i18n/i18n-pure.js';
import { parisParts } from '../core/formats-pure.js';

/**
 * "delivered to 2 sessions · received by 1" / "nobody listening": whom an occurrence was
 * delivered to (put in inboxes, at the deadline) and, if the server knows, how many sessions
 * have received it since. null: not a wake-up occurrence.
 */
/** @param {{wakeup?: DeliveryInfo|null}|null|undefined} m @returns {string|null} */
export function delivery(m) {
  const r = m && m.wakeup;
  if (!r || r.livre_a == null) return null;
  const n = Number(r.livre_a);
  const delivered = n > 0 ? tp('rev.delivered_to', { sessions: tn('rev.n_sessions', n) }) : tp('rev.nobody_listening');
  if (r.recu_par == null || n === 0) return delivered;
  return tp('rev.delivered_received', { livre: delivered, n: Number(r.recu_par) });
}

/**
 * What the thread line adds to its text (which already says "delivered to N sessions"):
 * "received by K", the sessions that received it since. null: not an occurrence, nobody it
 * was delivered to, or nothing known.
 */
/** @param {{wakeup?: DeliveryInfo|null}|null|undefined} m @returns {string|null} */
export function receivedBy(m) {
  const r = m && m.wakeup;
  if (!r || !r.livre_a || r.recu_par == null) return null;
  return tp('rev.received_by', { n: Number(r.recu_par) });
}

/**
 * The line of an active wake-up in the sheet: "next 20:40 · every 20 min, from 20:20 to
 * 23:00 (9 occurrences at most) · 2 times".
 */
/** @param {WakeupLine} r @returns {string} */
export function wakeupLine(r) {
  const chunkList = [];
  if (r.next_label) chunkList.push(tp('rev.next_x', { quand: r.next_label }));
  if (r.cadence) chunkList.push(r.cadence);
  if (r.times) chunkList.push(tp('rev.n_times', { n: r.times }));
  return chunkList.join(' · ');
}

/**
 * Who set it, for the sheet: "set by x « role »" (the session code failing a role known
 * server side).
 */
/** @param {WakeupLine} r @returns {string} */
export function setBy(r) {
  if (!r.set_by) return '';
  return tp('rev.set_by', { qui: r.set_by_session ? `${r.set_by} #${r.set_by_session}` : r.set_by });
}

/**
 * The card title: "No wake-up" when there is nothing (one line), otherwise the counts: "2
 * active · 1 finished (24 h)".
 */
/** @param {WakeupLine[]|null|undefined} activeOnes @param {WakeupLine[]|null|undefined} terminatedOnes @returns {string} */
export function cardSummary(activeOnes, terminatedOnes) {
  const a = (activeOnes || []).length;
  const t = (terminatedOnes || []).length;
  if (!a && !t) return tp('rev.none');
  const nA = a ? tn('rev.n_active', a) : tp('rev.none_active');
  return t ? `${nA} · ${tn('rev.n_done', t)}` : nA;
}

/**
 * The weekdays of an "every" (the words the server reads), in week order.
 */
export const DAYS = [
  { id: 'lun', key: 'rev.weekday_mon' }, { id: 'mar', key: 'rev.weekday_tue' }, { id: 'mer', key: 'rev.weekday_wed' },
  { id: 'jeu', key: 'rev.weekday_thu' }, { id: 'ven', key: 'rev.weekday_fri' }, { id: 'sam', key: 'rev.weekday_sat' },
  { id: 'dim', key: 'rev.weekday_sun' },
];

/**
 * The checked days, in week order, comma-separated: "lun,jeu". An unknown word is ignored.
 */
/** @param {string[]|null|undefined} days @returns {string} */
export function daysCsv(days) {
  const wantedList = new Set(days || []);
  return DAYS.filter((j) => wantedList.has(j.id)).map((j) => j.id).join(',');
}

/**
 * The cap of a wake-up body, matching `maxWakeupBodyLen` in
 * `server/internal/domain/messaging.go`; the server remains the judge.
 */
export const TEXT_MAX = 200000;
export const TIMES_MAX = 10000;

/**
 * The text of a wake-up: blanks of a line reduced, line breaks of a preset kept (no more
 * than one empty line in a row): the server rule (`domain/reveils.valider_texte`).
 */
/** @param {unknown} v @returns {string} */
function cleanText(v) {
  const lines = String(v || '').replace(/\r\n?/g, '\n').split('\n')
    .map((l) => l.replace(/[ \t\f\v]+/g, ' ').trim());
  return lines.join('\n').replace(/\n{3,}/g, '\n\n').trim();
}

/**
 * The −/+ stepper of the number of times: bounded from 1 to TIMES_MAX; an unreadable input
 * counts as 0 (the first "+" gives 1).
 */
/** @param {unknown} value @param {number} delta @returns {number} */
export function stepCount(value, delta) {
  const t = String(value == null ? '' : value).trim();
  const v = /^\d+$/.test(t) ? Number(t) : 0;
  return Math.min(TIMES_MAX, Math.max(1, v + delta));
}

/**
 * The day (YYYY-MM-DD), time (HH:MM) and weekday (1 = Monday … 7 = Sunday) of Paris at that
 * instant, whatever the browser's time zone: Intl follows the change to winter time (02:30
 * of the last Sunday of October exists twice, on the same day).
 */
/** @param {Date|null|undefined} [moment] @returns {{date: string, time: string, weekday: number}} */
export function parisOf(moment) {
  const p = parisParts(moment || new Date());
  const date = `${p.year}-${p.month}-${p.day}`;
  const dow = new Date(`${date}T00:00:00Z`).getUTCDay();
  return { date, time: `${p.hour}:${p.minute}`, weekday: dow === 0 ? 7 : dow };
}

/** Today in Paris (YYYY-MM-DD): the lower bound of date pickers. */
/** @param {Date|null|undefined} [moment] @returns {string} */
export function today(moment) {
  return parisOf(moment).date;
}

/**
 * A YYYY-MM-DD date shifted by `k` days (calendar, never hours: nothing to do with the time
 * change).
 */
/** @param {string} date @param {number} k @returns {string} */
export function addDays(date, k) {
  const d = new Date(`${date}T00:00:00Z`);
  d.setUTCDate(d.getUTCDate() + k);
  return d.toISOString().slice(0, 10);
}

const TIME_OK = /^([01]\d|2[0-3]):[0-5]\d$/;
/** @param {unknown} d @returns {d is string} */
function dateOk(d) {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(String(d || ''));
  return !!m && Number(m[2]) >= 1 && Number(m[2]) <= 12 && addDays(String(d), 0) === d;
}

/**
 * The plain-language summary the form shows before validating, from the response of `POST
 * …/reveils/apercu`: "every Monday at 09:00, from … to … (8 times at most) · first deadline
 * 12/10 09:00". '': nothing to say.
 */
/** @param {PreviewReply|null|undefined} rep @returns {string} */
export function previewSummary(rep) {
  if (!rep || !rep.summary) return '';
  if (!rep.count || rep.count <= 1 || !rep.first) return rep.summary;
  return tp('rev.first_due', { resume: rep.summary, premier: rep.first });
}

/** The user's presets as list options: { value, label }. */
/** @param {Preset[]|null|undefined} presets @returns {{value: string, label: string}[]} */
export function presetOptions(presets) {
  return (presets || []).map((p) => ({ value: String(p.id), label: p.title }));
}

/**
 * The content of the chosen preset (copied into the wake-up at creation); '' if missing.
 */
/** @param {Preset[]|null|undefined} presets @param {unknown} id @returns {string} */
export function presetText(presets, id) {
  const p = (presets || []).find((x) => String(x.id) === String(id));
  return p ? p.content : '';
}

/**
 * The line of a finished wake-up: "finished 16:01 · 3 times", "removed 16:01", "stopped:
 * thread closed 16:01".
 */
/** @param {WakeupLine} r @returns {string} */
export function terminatedLine(r) {
  const head = [r.end_label, r.finished_label].filter(Boolean).join(' ');
  return [head, r.times ? tp('rev.n_times', { n: r.times }) : ''].filter(Boolean).join(' · ');
}

/**
 * The card fingerprint: what is displayed (the sheet only redraws if it changes).
 */
/** @param {WakeupLine[]|null|undefined} list @param {WakeupLine[]|null|undefined} [terminatedOnes] @returns {string} */
export function wakeupsSig(list, terminatedOnes) {
  /** @param {WakeupLine} r */
  const line = (r) => [r.number, r.body, r.next_label, r.cadence, r.times, r.set_by,
    r.set_by_session, r.end_label, r.finished_label];
  return JSON.stringify([(list || []).map(line), (terminatedOnes || []).map(line)]);
}

// -- notched sliders + 3 modes by intent ------------

/**
 * Implicit horizon of a recurring wake-up left "unbounded" on the UI side: it runs while the
 * thread stays open (stops by itself when the thread closes, and stays renewable beyond a
 * year).
 */
const DEFAULT_OPEN_END = '1an';

/**
 * The 18 non-linear notches of the "In…" slider (5 min → 1 week). Each `code` is directly
 * accepted by `domain/reveils.analyser_duree`.
 */
/** @type {DurationNotch[]} */
export const DURATION_NOTCHES = [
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

/**
 * The label of a notch, in the interface language (`key` is translated, `label` is
 * neutral).
 */
/** @param {DurationNotch} notch @returns {string} */
export const notchLabel = (notch) => (notch.key ? tp(notch.key) : notch.label || '');

/**
 * Short days, in the interface language (a function: the language can change after loading).
 */
export const shortDays = () => [tp('rev.day_short_mon'), tp('rev.day_short_tue'), tp('rev.day_short_wed'),
  tp('rev.day_short_thu'), tp('rev.day_short_fri'), tp('rev.day_short_sat'), tp('rev.day_short_sun')];

/** The index of `DURATION_NOTCHES` for a given code (`'30m'` → 4), or the default (30m). */
/** @param {string} code @returns {number} */
export function notchOfDurationCode(code) {
  const idx = DURATION_NOTCHES.findIndex((c) => c.code === code);
  return idx >= 0 ? idx : 4;
}

/** Position in % (0..100) of a value on its slider, for CSS filling. */
/** @param {number|string} val @param {number|string} min @param {number|string} max @returns {number} */
export function cursorPercent(val, min, max) {
  const span = Number(max) - Number(min);
  if (!(span > 0)) return 0;
  const p = ((Number(val) - Number(min)) / span) * 100;
  return Math.max(0, Math.min(100, Math.round(p * 10) / 10));
}

/** `'09:30'` → `570` (minutes since midnight), or `540` as fallback if unreadable. */
/** @param {unknown} hhmm @returns {number} */
function minutesOfTime(hhmm) {
  const s = String(hhmm || '').trim();
  if (!TIME_OK.test(s)) return 9 * 60;
  return Number(s.slice(0, 2)) * 60 + Number(s.slice(3, 5));
}

/** Any minutes → `'HH:MM'` (modulo 24 h, negative values included). */
/** @param {unknown} total @returns {string} */
function timeOfMinutes(total) {
  const m = ((Math.round(Number(total) || 0) % 1440) + 1440) % 1440;
  const h = Math.floor(m / 60);
  const mi = m % 60;
  return `${String(h).padStart(2, '0')}:${String(mi).padStart(2, '0')}`;
}

/** Notch 0..95 (15 min step) ↔ `'HH:MM'`. */
/** @param {unknown} hhmm @returns {number} */
export function notchOfTime(hhmm) {
  return Math.min(95, Math.max(0, Math.round(minutesOfTime(hhmm) / 15) % 96));
}
/** @param {unknown} notch @returns {string} */
export function timeOfNotch(notch) {
  const c = Math.min(95, Math.max(0, Math.round(Number(notch) || 0)));
  return timeOfMinutes(c * 15);
}

/** Shifts an `'HH:MM'` time by `deltaMinutes` (e.g. −15 or +15), modulo 24 h. */
/** @param {unknown} hhmm @param {unknown} deltaMinutes @returns {string} */
export function shiftTime(hhmm, deltaMinutes) {
  return timeOfMinutes(minutesOfTime(hhmm) + Number(deltaMinutes || 0));
}

/** Short label of an ISO date (`YYYY-MM-DD`) relative to `maintenant` (Paris). */
/** @param {string|null|undefined} dateIso @param {Date|null|undefined} now @returns {string} */
export function chosenDateLabel(dateIso, now) {
  if (!dateOk(dateIso)) return tp('rev.date');
  const todayKey = parisOf(now).date;
  if (dateIso === todayKey) return tp('rev.today');
  if (dateIso === addDays(todayKey, 1)) return tp('rev.tomorrow');
  const d = new Date(`${dateIso}T00:00:00Z`);
  const dow = d.getUTCDay() === 0 ? 7 : d.getUTCDay();
  return `${shortDays()[dow - 1]} ${dateIso.slice(8, 10)}/${dateIso.slice(5, 7)}`;
}

/**
 * Readable target in Paris time for "In `minutes`": "→ Today 16:12", "→ Tomorrow 09:15" or
 * "→ Thu 26/11 · 14:00".
 */
/** @param {Date|null|undefined} now @param {unknown} minuteCount @returns {string} */
export function dueIn(now, minuteCount) {
  const base = now instanceof Date ? now : new Date();
  const target = new Date(base.getTime() + Number(minuteCount || 0) * 60000);
  const todayKey = parisOf(base).date;
  const p = parisOf(target);
  if (p.date === todayKey) return tp('rev.due_today', { heure: p.time });
  if (p.date === addDays(todayKey, 1)) return tp('rev.due_tomorrow', { heure: p.time });
  return `→ ${shortDays()[p.weekday - 1]} ${p.date.slice(8, 10)}/${p.date.slice(5, 7)} · ${p.time}`;
}

/** The 5 quick day chips for the "At / On" tab (Paris). */
/** @param {Date|null|undefined} now @returns {{date: string, label: string}[]} */
export function upcomingDays(now) {
  const todayKey = parisOf(now).date;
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

/** Clean initial state of the panel (Paris time). */
/** @param {Date|null|undefined} now @returns {Required<Omit<PanelState, 'boundMode' | 'occurrences'>> & {boundMode: string, occurrences: number}} */
export function initialStateOptionA(now) {
  const { date, time } = parisOf(now);
  const nextRound = `${String((Number(time.slice(0, 2)) + 1) % 24).padStart(2, '0')}:00`;
  return {
    tab: 'in',
    notch: 4, // 30 min
    repeat: false,
    day: addDays(date, 1),
    time: '09:00',
    nextRound: nextRound,
    recurringDays: ['lun', 'mar', 'mer', 'jeu', 'ven'],
    recurringTime: '09:00',
    boundMode: 'open', // 'open' | 'occurrences' | 'date'
    occurrences: 5,
    untilDate: addDays(date, 14),
  };
}

/** @param {PanelState} state @returns {ScheduleResult} */
function boundedBody(state) {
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

/**
 * Converts the panel state into a server scheduling body (`POST …/reveils/apercu` and `POST
 * …/reveils`).
 */
/** @param {PanelState} state @param {Date|null|undefined} now @returns {ScheduleResult} */
export function scheduleBodyOptionA(state, now) {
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
    const p = parisOf(now);
    // If the chosen day is today (or passed by a midnight slip) and the time is already
    // past, `a` cleanly schedules the next occurrence (tomorrow at that time) without a 422
    // "deadline already passed" refusal.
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

/** Full creation body (`texte` + scheduling of the panel). */
/** @param {unknown} rawText @param {PanelState} state @param {Date|null|undefined} now @returns {ScheduleResult} */
export function creationBodyOptionA(rawText, state, now) {
  const text = cleanText(rawText);
  if (!text) return { error: tp('rev.err_text'), field: 'text' };
  if (text.length > TEXT_MAX) {
    return { error: tp('rev.err_text_long', { n: text.length, max: TEXT_MAX }), field: 'text' };
  }
  const r = scheduleBodyOptionA(state, now);
  if (r.error) return r;
  return { payload: { body: text, ...r.payload } };
}

/**
 * Concise summary displayed at the bottom of the panel from `POST …/reveils/apercu`. When
 * repetition is in "open" mode (no manual bound), the technical one-year count is removed
 * ("from … to … (261 times at most)").
 */
/** @param {PreviewReply|null|undefined} rep @param {PanelState|null|undefined} state @returns {string} */
export function summaryOptionA(rep, state) {
  if (!rep || !rep.summary) return '';
  if (!rep.count || rep.count <= 1) return rep.summary;
  const unbounded = !state || !state.boundMode || state.boundMode === 'open';
  if (unbounded) {
    const head = String(rep.summary).split(', de ')[0];
    return rep.first ? tp('rev.from_first', { tete: head, premier: rep.first }) : head;
  }
  return previewSummary(rep);
}
