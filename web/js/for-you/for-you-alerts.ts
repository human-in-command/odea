
import { h, navigate } from '../core/core.ts';
import { current } from '../shell/state.ts';
import { ALERT_THRESHOLD } from '../sessions/sessions-pure.ts';
import { currentAppLanguage, tn, tp } from '../i18n/i18n-pure.ts';
import { formatHourMinute } from '../core/formats-pure.ts';
import { notificationPlan, settledAlerts } from './for-you-cadence-pure.ts';
import { t } from '../i18n/i18n.ts';
import { doIcon, doQuestionAuthor, measuredSessionName, ptState } from './for-you-shared.ts';

export type ForYouData = import('./for-you-sections-pure.ts').ForYouData;

function refreshForYou(navigation: 'geste') {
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

const shown = new Map<number, Notification>();
const timers = new Map<number, ReturnType<typeof setTimeout>>();

function detailOf(question: ForYouData['questions'][number]) {
  return `${doQuestionAuthor(question)} · ${question.thread_subject || tp('pt.thread_num', { id: question.thread_id })}`;
}

function raise(title: string, options: NotificationOptions) {
  try {
    const notification = new Notification(title, options);
    notification.onclick = () => { window.focus(); if (current !== 'pourtoi') navigate('/'); };
    return notification;
  } catch (e) { return null; }
}

function closeAlert(rid: number) {
  shown.get(rid)?.close();
  shown.delete(rid);
  clearTimeout(timers.get(rid));
  timers.delete(rid);
}

export function closeSettledAlerts(waiting: { request_id: number }[]) {
  for (const rid of settledAlerts(shown.keys(), waiting)) closeAlert(rid);
}

export function forgetAlerts() {
  closeSettledAlerts([]);
}

/** Single tag replaces any prior notification. */
export function notifyQuestions(newEntries: ForYouData['questions']) {
  if (!('Notification' in window) || Notification.permission !== 'granted') return;
  const { timed, blocking, normal } = notificationPlan(newEntries);
  for (const question of timed) {
    const rid = question.request_id;
    const time = formatHourMinute(new Date(question.expires_at || ''), currentAppLanguage());
    const notification = raise(tp('cad.notif_timed', { time }),
      { body: detailOf(question), tag: `odea-question-${rid}`, requireInteraction: true });
    if (!notification) continue;
    shown.set(rid, notification);
    const left = Date.parse(question.expires_at || '') - Date.now();
    if (left > 0) timers.set(rid, setTimeout(() => closeAlert(rid), left));
  }
  for (const question of blocking) {
    const notification = raise(tp('cad.notif_blocking'),
      { body: detailOf(question), tag: `odea-question-${question.request_id}` });
    if (notification) shown.set(question.request_id, notification);
  }
  if (!normal.length) return;
  const detail = detailOf(normal[0]);
  const body = normal.length === 1 ? detail
    : tp('pt.notif_many', { count: tn('pt.notif_new_q', normal.length), detail });
  const notification = raise(tp('pt.notif_title'), { body, tag: 'odea-pour-toi', silent: true });
  if (notification) setTimeout(() => notification.close(), 10000);
}

export function alertsPills(data: ForYouData, alertsCtx: ForYouData['context_sessions']) {
  const out: HTMLElement[] = [];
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
