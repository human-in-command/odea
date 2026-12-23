/*
 * Odea v2 — the user's interface, for-you-alerts.js:
 * "For You" alerts and notifications: the browser notification for new questions, the
 * permission request, and the alert pills of the header (new sign-ins, security factor
 * changes, enrollments, short codes, over-threshold sessions).
 *
 * Imports `for-you-shared.js`, `for-you-pure.js` and `for-you-governance.js`; never imports
 * `for-you.js`. Refreshes go through `ptState.callbacks.refreshForYou`, wired by for-you.js.
 */

import { $, api, clear, errorBox, h, navigate, now } from '../core/core.js';
import { current } from '../shell/state.js';
import { ALERT_THRESHOLD } from '../sessions/sessions-pure.js';
import { alertText } from '../admin/logins-pure.js';
import { tn, tp } from '../i18n/i18n-pure.js';
import { enrollmentReminder, enrollmentText, factorLine } from './for-you-pure.js';
import { t } from '../i18n/i18n.js';
import { doIcon, doQuestionAuthor, measuredSessionName, ptState } from './for-you-shared.js';
import { factorReminder, factorText } from './for-you-governance.js';

/** @typedef {import('./for-you-sections-pure.js').ForYouData} ForYouData */

/**
 * Re-reads "For You" through the callback wired by for-you.js: this module never imports it.
 * @param {'geste'} navigation
 */
function refreshForYou(navigation) {
  return ptState.callbacks.refreshForYou(navigation);
}

// -- browser notifications -----------------------------------------------------------------

/**
 * Permission is requested at the first gesture after unlocking, once, discreetly; nothing if
 * already granted or refused.
 */
export function armNotification() {
  if (!('Notification' in window) || Notification.permission !== 'default') return;
  const request = () => {
    if (Notification.permission !== 'default') return;
    try {
      const p = Notification.requestPermission();
      if (p && p.catch) p.catch(() => {});
    } catch (e) { /* refused: the badge is enough */ }
  };
  document.addEventListener('click', request, { once: true });
  document.addEventListener('keydown', request, { once: true });
}

/**
 * A single silent notification for the batch of new questions (the tag replaces the previous
 * one); nothing without a granted permission.
 * @param {ForYouData['questions']} newEntries
 */
export function notifyQuestions(newEntries) {
  if (!('Notification' in window) || Notification.permission !== 'granted') return;
  const prem = newEntries[0];
  const detail = `${doQuestionAuthor(prem)} · ${prem.thread_subject || tp('pt.thread_num', { id: prem.thread_id })}`;
  const body = newEntries.length === 1 ? detail
    : tp('pt.notif_many', { count: tn('pt.notif_new_q', newEntries.length), detail });
  try {
    const notification = new Notification(tp('pt.notif_title'), { body: body, tag: 'odea-pour-toi', silent: true });
    notification.onclick = () => { window.focus(); if (current !== 'pourtoi') navigate('/'); };
    setTimeout(() => notification.close(), 10000);
  } catch (e) { /* no notification: the badge is enough */ }
}

/**
 * The alert pills of the former right column: a clickable pill each, the most useful action
 * on click, the detail in a tooltip.
 * @param {ForYouData} data
 * @param {ForYouData['context_sessions']} alertsCtx
 */
export function alertsPills(data, alertsCtx) {
  /** @param {Parameters<typeof errorBox>[0] & {status?: number}} e */
  const error = (e) => {
    if (e.status === 401) return;
    const zone = $('#view-pourtoi .pt-erreur');
    if (zone) clear(zone).appendChild(errorBox(e));
  };
  /** @type {HTMLElement[]} */
  const out = [];
  for (const l of data.new_logins || []) {
    const b = h('button', { class: 'pt-pill warn', type: 'button',
      // Cast: LoginRow leaves out the nulls the wire carries, alertText reads them fine.
      title: `${alertText(/** @type {import('../admin/logins-pure.js').LoginRow} */ (l))} — ${t('pt.new_login_tip')}` },
      doIcon('alerte'), t('pt.new_login'), h('span', { class: 'pt-pill-m', text: t('pt.thats_me') }));
    b.onclick = async () => {
      b.disabled = true;
      try {
        await api('POST', `/api/v3/ui/logins/${l.id}/seen`, {});
        refreshForYou('geste');
      } catch (e) { b.disabled = false; error(e); }
    };
    out.push(b);
  }
  for (const a of data.factor_changes || []) {
    const b = h('button', { class: 'pt-pill warn', type: 'button',
      title: `${factorText(a)} — ${factorReminder(a)}` },
      doIcon('alerte'), factorLine(a), h('span', { class: 'pt-pill-m', text: t('pt.thats_me') }));
    b.onclick = async () => {
      b.disabled = true;
      try {
        await api('POST', `/api/v3/ui/auth-factors/alerts/${a.id}/seen`, {});
        refreshForYou('geste');
      } catch (e) { b.disabled = false; error(e); }
    };
    out.push(b);
  }
  if ((data.enrollments || []).length) {
    const e = data.enrollments[0];
    out.push(h('button', { class: 'pt-pill warn', type: 'button',
      title: `${enrollmentText(e, now())} ${enrollmentReminder()}`,
      onclick: () => navigate('/enrollments') },
      doIcon('alerte'),
      data.enrollments.length > 1 ? t('pt.enroll_many') : t('pt.enroll_one'),
      h('span', { class: 'pt-pill-m', text: t('pt.decide') })));
  }
  if (data.short_code) {
    out.push(h('button', { class: 'pt-pill warn', type: 'button',
      title: t('pt.short_code_tip')
        + (data.code_to_set ? ` ${t('pt.server_cmd', { cmd: data.code_to_set })}` : ''),
      onclick: () => navigate('/logins') },
      doIcon('alerte'), t('pt.short_code'), h('span', { class: 'pt-pill-m', text: t('pt.set_code') })));
  }
  for (const x of alertsCtx) {
    out.push(h('button', { class: 'pt-pill', type: 'button', dataset: { sid: String(x.session_id) },
      title: tp('pt.ctx_over_tip', { nom: measuredSessionName(x), seuil: ALERT_THRESHOLD }),
      onclick: () => navigate('/sessions') },
      h('b', { text: measuredSessionName(x) }),
      h('span', { class: 'pt-pill-m', text: tp('pt.ctx_pill', { pct: 'percent' in x.metrics ? x.metrics.percent : undefined }) })));
  }
  return out;
}
