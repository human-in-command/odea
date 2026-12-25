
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
 * @returns {Set<string>}
 */
export function networkFilter() { return chosen; }

/**
 * @param {UiSession} s
 * @param {Set<string>} seated
 * @returns {string[]}
 */
export function filterKinds(s, seated) {
  const out = [stateKind(s)].filter((k) => k !== null);
  if (seated.has(s.code) && s.state !== 'ended') out.push('scheduled');
  return out;
}

/**
 * @param {UiSession} s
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

// Buttons disable during replay because filter counts reflect live state only.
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
