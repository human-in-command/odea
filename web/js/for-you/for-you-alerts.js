
import { h, navigate } from '../core/core.js';
import { current } from '../shell/state.js';
import { ALERT_THRESHOLD } from '../sessions/sessions-pure.js';
import { tn, tp } from '../i18n/i18n-pure.js';
import { t } from '../i18n/i18n.js';
import { doIcon, doQuestionAuthor, measuredSessionName, ptState } from './for-you-shared.js';

/** @typedef {import('./for-you-sections-pure.js').ForYouData} ForYouData */

/**
 * @param {'geste'} navigation
 */
function refreshForYou(navigation) {
  return ptState.callbacks.refreshForYou(navigation);
}

export function armNotification() {
  if (!('Notification' in window) || Notification.permission !== 'default') return;
  const request = () => {
    if (Notification.permission !== 'default') return;
    try {
      const p = Notification.requestPermission();
      if (p && p.catch) p.catch(() => {});
    } catch (e) { /* blocked: badge suffices */ }
  };
  document.addEventListener('click', request, { once: true });
  document.addEventListener('keydown', request, { once: true });
}

/**
 * Single tag replaces any prior notification.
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
  } catch (e) { /* blocked: badge suffices */ }
}

/**
 * @param {ForYouData} data
 * @param {ForYouData['context_sessions']} alertsCtx
 */
export function alertsPills(data, alertsCtx) {
  /** @type {HTMLElement[]} */
  const out = [];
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
