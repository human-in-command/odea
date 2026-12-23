/*
 * The quick filters of the Network view: the choice (one page long, never stored), and the
 * bar that carries it, above the scene on a computer, above the monitor on a phone.
 */
import { h } from '../core/core.js';
import { tp } from '../i18n/i18n-pure.js';
import { activitySession } from '../activity/activity.js';
import { isBackgroundJobDetail, knownState, sessionActivityState } from '../activity/activity-pure.js';
import { pressFilter } from './network-filter-pure.js';
import { isHibernatedSession } from '../sessions/warm-hibernate-pure.js';

/** @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewSession} UiSession */

/** @type {Set<string>} */
let chosen = new Set();

/**
 * The chosen filters (`working`, `job`, `scheduled`); empty: everything.
 * @returns {Set<string>}
 */
export function networkFilter() { return chosen; }

/**
 * The filters a session answers to: `working` or `job` (its turn is over, a job runs in the
 * background), and `scheduled` when it is among the codes `seated` in a thread with a wake-up.
 * @param {UiSession} s a session of the server
 * @param {Set<string>} seated the codes seated in a thread with a wake-up
 * @returns {string[]}
 */
export function filterKinds(s, seated) {
  const out = [stateKind(s)].filter((k) => k !== null);
  if (seated.has(s.code) && s.state !== 'ended') out.push('scheduled');
  return out;
}

/**
 * @param {UiSession} s a session of the server
 * @returns {string|null}
 */
function stateKind(s) {
  if (isHibernatedSession(s)) return 'hibernated';
  const a = s && s.session_id != null ? activitySession(s.session_id) : null;
  if (!a) return null;
  if (sessionActivityState(a) === 'working') return 'working';
  const act = a.activity;
  return act && knownState(act) === 'idle' && isBackgroundJobDetail(act.detail) ? 'job' : null;
}

/**
 * A filter bar: `{el, update(counts, replaying)}`. In replay the buttons are greyed: the view
 * only knows the states of now.
 */
/**
 * @param {string} cls
 */
export function createFilterBar(cls) {
  /** @type {[string | null, string, string][]} */
  const choices = [[null, 'all', 'net.filter_all'], ['working', 'working', 'net.filter_working'],
    ['job', 'job', 'net.filter_job'], ['hibernated', 'hibernated', 'net.filter_hibernated'],
    ['scheduled', 'scheduled', 'net.filter_scheduled']];
  const buttons = choices.map(([key, count, label]) => {
    const number = h('b');
    const el = h('button', { class: 'gtool', type: 'button', onclick: () => {
      chosen = pressFilter(chosen, key);
      dispatchEvent(new Event('odea:network-filter'));
    } }, h('span', { text: tp(label) }), number);
    return { key, count, el, number };
  });
  let shown = '';
  return {
    el: h('div', { class: cls, role: 'group', 'aria-label': tp('net.filter_aria') }, buttons.map((b) => b.el)),
    /**
     * @param {Record<string, number>} counts
     * @param {boolean} replaying
     */
    update(counts, replaying) {
      const sig = [...buttons.map((b) => counts[b.count]), ...chosen, replaying].join('|');
      if (sig === shown) return;
      shown = sig;
      for (const b of buttons) {
        const on = replaying ? b.key === null : b.key === null ? !chosen.size : chosen.has(b.key);
        b.number.textContent = String(counts[b.count]);
        b.el.classList.toggle('on', on);
        b.el.setAttribute('aria-pressed', String(on));
        b.el.disabled = replaying;
      }
    },
  };
}
