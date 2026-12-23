/*
 * Odea v2 — wakeups-ui-sections.js: SVG icons, time-slider helpers, and the
 * three scheduling tab sections ("In…", "At / On", "Recurring") extracted from
 * wakeups-ui.js.
 */

import { tp } from '../i18n/i18n-pure.js';
import { clear, h } from '../core/core.js';
import {
  today, notchOfDurationCode, notchOfTime, DURATION_NOTCHES, shiftTime, dueIn,
  timeOfNotch, DAYS, shortDays, upcomingDays, notchLabel, chosenDateLabel,
  parisOf, cursorPercent,
} from './wakeups-pure.js';

/** @typedef {import('./wakeups-pure.js').PanelState} PanelState */
/** @typedef {import('./wakeups-pure.js').DurationNotch} DurationNotch */

const NS = 'http://www.w3.org/2000/svg';
const TIME_MILESTONES = [
  ['00:00', '00h'], ['06:00', '06h'], ['09:00', '09h'], ['12:00', '12h'],
  ['15:00', '15h'], ['18:00', '18h'], ['22:00', '22h'],
];

/**
 * @param {Array<[string, Record<string, string>]>} paths
 * @param {number} [size]
 * @returns {SVGSVGElement}
 */
function iconSvg(paths, size = 14) {
  const s = document.createElementNS(NS, 'svg');
  s.setAttribute('viewBox', '0 0 16 16');
  s.setAttribute('width', String(size));
  s.setAttribute('height', String(size));
  s.setAttribute('fill', 'none');
  s.setAttribute('stroke', 'currentColor');
  s.setAttribute('stroke-width', '1.7');
  s.setAttribute('stroke-linecap', 'round');
  s.setAttribute('stroke-linejoin', 'round');
  s.setAttribute('aria-hidden', 'true');
  s.classList.add('rev-ic');
  for (const [tag, attrs] of paths) {
    const el = document.createElementNS(NS, tag);
    for (const [k, v] of Object.entries(attrs)) el.setAttribute(k, v);
    s.appendChild(el);
  }
  return s;
}

export const icIn = () => iconSvg([['circle', { cx: '8', cy: '8.5', r: '5.5' }], ['path', { d: 'M8 5.5v3.2l2.2 1.3M6 1.8h4' }]]);
export const icCalendar = () => iconSvg([['rect', { x: '2.2', y: '3.2', width: '11.6', height: '10.6', rx: '2' }],
  ['path', { d: 'M5.2 1.8v2.6M10.8 1.8v2.6M2.2 6.6h11.6' }]]);
export const icLoop = () => iconSvg([['path', { d: 'M13 5.5H4.5a2.5 2.5 0 0 0 0 5H6M11 3.5l2 2-2 2' }],
  ['path', { d: 'M3 10.5h8.5a2.5 2.5 0 0 0 0-5H10M5 12.5l-2-2 2-2' }]]);
export const icPresets = () => iconSvg([['rect', { x: '3', y: '2.2', width: '10', height: '11.6', rx: '1.8' }],
  ['path', { d: 'M5.5 5.8h5M5.5 8.5h5M5.5 11.2h3' }]], 12);

// Styled slider helper (follows `--p` for progressive filling).
/** @param {HTMLInputElement} inp */
function updateFilling(inp) {
  inp.style.setProperty('--p', `${cursorPercent(inp.value, inp.min, inp.max)}%`);
}

/** @param {(v: string) => void} setterTarget @param {() => void} onChange @returns {HTMLElement} */
function buildTicksTime(setterTarget, onChange) {
  return h('div', { class: 'rev-ticks' },
    TIME_MILESTONES.map(([hhmm, lbl]) => h('button', {
      type: 'button', class: 'rev-tick', text: lbl,
      onclick: () => { setterTarget(hhmm); onChange(); },
    })));
}

/** @param {number} delta @param {() => string|undefined} getter @param {(v: string) => void} setter @param {() => void} onChange @returns {HTMLElement} */
function stepTime(delta, getter, setter, onChange) {
  return h('button', {
    type: 'button', class: 'chip rev-nudge', text: delta > 0 ? `+${delta}m` : `−${Math.abs(delta)}m`,
    'aria-label': delta > 0 ? tp('rev.plus_minutes', { n: delta }) : tp('rev.minus_minutes', { n: Math.abs(delta) }),
    onclick: () => { setter(shiftTime(getter(), delta)); onChange(); },
  });
}

// ==================== TAB 1: IN… ====================
/**
 * @param {{getState: () => PanelState, onChange: () => void, onPickTomorrow9: () => void}} deps
 * @returns {{block: HTMLElement, sync: (now: Date|null|undefined, state: PanelState) => void}}
 */
export function buildInTab({ getState, onChange, onPickTomorrow9 }) {
  const initial = getState();
  const inValTxt = h('span', { class: 'rev-big-accent' });
  const inLarge = h('div', { class: 'rev-big-val' }, h('span', { text: tp('rev.in_label') }), inValTxt);
  const inMeta = h('div', { class: 'rev-big-meta' });
  const durationSlider = h('input', {
    type: 'range', class: 'rev-filed', min: '0', max: String(DURATION_NOTCHES.length - 1), step: '1',
    value: String(initial.notch), 'aria-label': tp('rev.in_aria'),
  });
  const durationMilestones = DURATION_NOTCHES
    .map((c, idx) => (c.milestone ? { idx, el: h('button', {
      type: 'button', class: 'rev-tick', text: c.milestone,
      onclick: () => { getState().notch = idx; onChange(); },
    }) } : null))
    .filter((j) => j !== null);
  const durationMilestonesBar = h('div', { class: 'rev-ticks' }, durationMilestones.map((j) => j.el));

  const inChips = [
    { code: '15m', label: '15 min' },
    { code: '45m', label: '45 min' },
    { code: '2h', label: '2 h' },
  ].map((p) => ({
    code: p.code,
    el: h('button', {
      class: 'chip rev-chip', type: 'button', text: p.label,
      onclick: () => {
        getState().notch = notchOfDurationCode(p.code);
        onChange();
      },
    }),
  }));
  const tomorrow9hChip = h('button', {
    class: 'chip rev-chip cyan', type: 'button', text: tp('rev.tomorrow_9'),
    onclick: () => {
      const state = getState();
      const p = parisOf(new Date());
      state.tab = 'date';
      state.day = upcomingDays(new Date())[1].date;
      state.time = '09:00';
      void p;
      onPickTomorrow9();
    },
  });
  const repeatInLbl = h('span', { class: 'rev-rep-lbl' });
  const repeatInBtn = h('button', {
    class: 'rev-switch-pill', type: 'button',
    onclick: () => {
      const state = getState();
      state.repeat = !state.repeat;
      onChange();
    },
  });
  const block = h('div', { class: 'rev-box' },
    h('div', { class: 'rev-readout' }, inLarge, inMeta),
    h('div', { class: 'rev-track-wrap' }, durationSlider, durationMilestonesBar),
    h('div', { class: 'rev-chips' }, ...inChips.map((p) => p.el), tomorrow9hChip),
    h('div', { class: 'rev-rep-row' }, repeatInLbl, repeatInBtn));

  durationSlider.addEventListener('input', () => {
    getState().notch = Number(durationSlider.value);
    onChange();
  });

  /** @type {(now: Date|null|undefined, state: PanelState) => void} */
  const sync = (now, state) => {
    /** @type {DurationNotch|undefined} */
    const picked = state.notch === undefined ? undefined : DURATION_NOTCHES[state.notch];
    const notch = picked || DURATION_NOTCHES[4];
    durationSlider.value = String(state.notch);
    updateFilling(durationSlider);
    inValTxt.textContent = notchLabel(notch);
    inMeta.textContent = dueIn(now, notch.minutes);
    durationMilestones.forEach((j) => j.el.classList.toggle('on', j.idx === state.notch));
    inChips.forEach((p) => {
      const on = notch.code === p.code;
      p.el.setAttribute('aria-pressed', String(on));
    });
    repeatInLbl.textContent = state.repeat ? tp('rev.repeat_on') : tp('rev.rings_once');
    repeatInBtn.classList.toggle('on', state.repeat);
    repeatInBtn.setAttribute('aria-pressed', String(state.repeat));
    clear(repeatInBtn).append(icLoop(), h('span', {
      text: state.repeat ? tp('rev.every_x', { x: notchLabel(notch) }) : tp('rev.repeat_over_x', { x: notchLabel(notch) }),
    }));
  };

  return { block, sync };
}

// ==================== TAB 2: AT / ON ====================
/**
 * @param {{getState: () => PanelState, onChange: () => void, isOpenOtherDate: () => boolean, setOpenOtherDate: (open: boolean) => void}} deps
 * @returns {{block: HTMLElement, otherDateInput: HTMLInputElement, sync: (now: Date|null|undefined, state: PanelState) => void}}
 */
export function buildDateTab({ getState, onChange, isOpenOtherDate, setOpenOtherDate }) {
  const initial = getState();
  const txtDayDate = h('span');
  const txtTimeDate = h('span', { class: 'rev-big-accent' });
  const largeDate = h('div', { class: 'rev-big-val' }, txtDayDate, h('span', { text: ' · ' }), txtTimeDate);
  const dateMeta = h('div', { class: 'rev-big-meta' });
  const nextDaysRow = h('div', { class: 'rev-chips', role: 'group', 'aria-label': tp('rev.day_aria') });
  const otherDateInput = h('input', { type: 'date', class: 'rev-date-native', 'aria-label': tp('rev.other_date_aria'), hidden: true });

  const dateTimeSlider = h('input', {
    type: 'range', class: 'rev-filed', min: '0', max: '95', step: '1',
    value: String(notchOfTime(initial.time)), 'aria-label': tp('rev.time_aria'),
  });

  const block = h('div', { class: 'rev-box', hidden: true },
    h('div', { class: 'rev-readout' }, largeDate, dateMeta),
    nextDaysRow,
    otherDateInput,
    h('div', { class: 'rev-track-wrap' },
      dateTimeSlider,
      buildTicksTime((v) => { getState().time = v; }, onChange)),
    h('div', { class: 'rev-nudge-row' },
      h('span', { class: 'cmp-hint', text: tp('rev.adjust_time') }),
      stepTime(-15, () => getState().time, (v) => { getState().time = v; }, onChange),
      stepTime(15, () => getState().time, (v) => { getState().time = v; }, onChange),
      stepTime(5, () => getState().time, (v) => { getState().time = v; }, onChange)));

  dateTimeSlider.addEventListener('input', () => {
    getState().time = timeOfNotch(dateTimeSlider.value);
    onChange();
  });
  otherDateInput.addEventListener('change', () => {
    if (otherDateInput.value) {
      getState().day = otherDateInput.value;
      onChange();
    }
  });

  /** @param {PanelState} state */
  const drawDaysNext = (state) => {
    clear(nextDaysRow);
    const list = upcomingDays(new Date());
    const inList = list.some((j) => j.date === state.day);
    const openOther = isOpenOtherDate();
    for (const j of list) {
      const isActive = j.date === state.day && !openOther;
      nextDaysRow.appendChild(h('button', {
        class: 'chip rev-chip', type: 'button', text: j.label,
        'aria-pressed': String(isActive),
        onclick: () => {
          const cur = getState();
          const todayKey = today(new Date());
          cur.day = j.date;
          if (j.date === todayKey && cur.time === '09:00') cur.time = cur.nextRound;
          setOpenOtherDate(false);
          onChange();
        },
      }));
    }
    const otherBtn = h('button', {
      class: 'chip rev-chip', type: 'button',
      'aria-pressed': String(!inList || openOther),
      title: tp('rev.pick_date_tip'),
      onclick: () => {
        const next = !isOpenOtherDate();
        setOpenOtherDate(next);
        onChange();
        if (next) otherDateInput.focus();
      },
    }, icCalendar(), h('span', { text: !inList ? chosenDateLabel(state.day, new Date()) : tp('rev.other') }));
    nextDaysRow.appendChild(otherBtn);
  };

  /** @type {(now: Date|null|undefined, state: PanelState) => void} */
  const sync = (now, state) => {
    drawDaysNext(state);
    otherDateInput.value = state.day ?? '';
    otherDateInput.hidden = !isOpenOtherDate();
    dateTimeSlider.value = String(notchOfTime(state.time));
    updateFilling(dateTimeSlider);
    txtDayDate.textContent = chosenDateLabel(state.day, now);
    txtTimeDate.textContent = state.time ?? '';
    const pNow = parisOf(now);
    dateMeta.textContent = ((state.day ?? '') <= pNow.date && (state.time ?? '') <= pNow.time)
      ? tp('rev.due_tomorrow', { heure: state.time ?? '' }) : '';
  };

  return { block, otherDateInput, sync };
}

// ==================== TAB 3: RECURRING ====================
/**
 * @param {{getState: () => PanelState, onChange: () => void}} deps
 * @returns {{block: HTMLElement, weekButtons: HTMLElement[], sync: (state: PanelState) => void}}
 */
export function buildRecurringTab({ getState, onChange }) {
  const initial = getState();
  const opensBtn = h('button', {
    class: 'chip rev-chip', type: 'button', text: tp('rev.weekdays_btn'),
    onclick: () => { getState().recurringDays = ['lun', 'mar', 'mer', 'jeu', 'ven']; onChange(); },
  });
  const daysAllBtn = h('button', {
    class: 'chip rev-chip', type: 'button', text: tp('rev.every_day'),
    onclick: () => { getState().recurringDays = DAYS.map((j) => j.id); onChange(); },
  });
  const weekButtons = DAYS.map((j, i) => h('button', {
    class: 'chip rev-day', type: 'button', text: shortDays()[i],
    title: tp(j.key), 'aria-label': tp(j.key), 'aria-pressed': 'false',
    onclick: () => {
      const state = getState();
      const s = new Set(state.recurringDays);
      if (s.has(j.id)) s.delete(j.id); else s.add(j.id);
      state.recurringDays = DAYS.filter((x) => s.has(x.id)).map((x) => x.id);
      onChange();
    },
  }));
  const valTimeRec = h('span', { class: 'rev-rec-time' });
  const recTimeSlider = h('input', {
    type: 'range', class: 'rev-filed', min: '0', max: '95', step: '1',
    value: String(notchOfTime(initial.recurringTime)), 'aria-label': tp('rev.recur_time_aria'),
  });
  const block = h('div', { class: 'rev-box', hidden: true },
    h('div', { class: 'rev-chips' }, opensBtn, daysAllBtn),
    h('div', { class: 'rev-days-grid', role: 'group', 'aria-label': tp('rev.weekdays_aria') }, weekButtons),
    h('div', { class: 'rev-rec-time-row' },
      valTimeRec,
      recTimeSlider,
      stepTime(-15, () => getState().recurringTime, (v) => { getState().recurringTime = v; }, onChange),
      stepTime(15, () => getState().recurringTime, (v) => { getState().recurringTime = v; }, onChange)),
    buildTicksTime((v) => { getState().recurringTime = v; }, onChange));

  recTimeSlider.addEventListener('input', () => {
    getState().recurringTime = timeOfNotch(recTimeSlider.value);
    onChange();
  });

  /** @type {(state: PanelState) => void} */
  const sync = (state) => {
    const jCsv = (state.recurringDays || []).join(',');
    opensBtn.setAttribute('aria-pressed', String(jCsv === 'lun,mar,mer,jeu,ven'));
    daysAllBtn.setAttribute('aria-pressed', String(jCsv === 'lun,mar,mer,jeu,ven,sam,dim'));
    const setJ = new Set(state.recurringDays);
    weekButtons.forEach((b, i) => b.setAttribute('aria-pressed', String(setJ.has(DAYS[i].id))));
    valTimeRec.textContent = state.recurringTime ?? '';
    recTimeSlider.value = String(notchOfTime(state.recurringTime));
    updateFilling(recTimeSlider);
  };

  return { block, weekButtons, sync };
}
