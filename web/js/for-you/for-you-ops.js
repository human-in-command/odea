
import { $, $$, sessionAddress, ago, api, clear, errorBox, h, navigate, doSessionName, statePill, span } from '../core/core.js';
import { PROGRESS_CHECK } from '../composer/shortcuts-pure.js';
import { gauge } from '../participants/participants.js';
import { ALERT_THRESHOLD } from '../sessions/sessions-pure.js';
import { tn, tp } from '../i18n/i18n-pure.js';
import { t } from '../i18n/i18n.js';
import { ptState, forYouCorner, measuredSessionName } from './for-you-shared.js';

/** @typedef {import('../../../tests/front/types/api.generated.js').Routes} Routes */
/** @typedef {import('./for-you-sections-pure.js').Payload} Payload */
/** @typedef {NonNullable<Payload['decks']>[number]} Deck */
/** @typedef {NonNullable<Payload['context_sessions']>[number]} ContextSession */
/** @typedef {NonNullable<Routes['GET /api/v3/ui/silent-sessions']['threads']>[number]} SilentThread */
/** @typedef {import('./for-you-sections-pure.js').ReconnectStream} ReconnectStream */

export function sessionsSilent() {
  const button = h('button', { class: 'btn small pt-silent-b', type: 'button',
    text: tp('pt.silent_btn'),
    title: tp('pt.silent_btn_tip') });
  const panel = h('div', { class: 'card pt-silent confirm', hidden: true, role: 'region',
    'aria-label': tp('pt.silent_aria') });
  const close = () => { panel.hidden = true; clear(panel); button.disabled = false; };
  const threadLine = (/** @type {SilentThread} */ f) => {
    const state = h('span', { class: 'pt-mu-state' });
    const el = h('li', { class: 'pt-mu-thread', dataset: { tid: String(f.thread_id) } },
      h('div', { class: 'pt-mu-head' },
        h('a', { class: 'pt-mu-subject', href: `/threads/${f.thread_id}`,
          text: f.subject || tp('pt.thread_num', { id: f.thread_id }) }),
        state),
      h('div', { class: 'pt-mu-sess' }, (f.sessions || []).map((x) => h('span', { class: 'pt-mu-s',
        title: x.address },
        tp('pt.silent_since', { nom: doSessionName(x), span: span(x.silent_min * 60) }),
        x.in_turn ? statePill('occupee') : null))));
    el.stateEl = state;
    return el;
  };
  /**
   * @param {SilentThread[]} threads
   * @param {HTMLButtonElement} go
   * @param {HTMLElement} summary
   */
  async function send(threads, go, summary) {
    ptState.sends.add('muettes');
    go.disabled = true;
    let ok = 0;
    for (const f of threads) {
      const li = $(`.pt-mu-thread[data-tid="${f.thread_id}"]`, panel);
      const st = h('div');
      const forWhom = f.sessions && f.sessions.length === 1 ? f.sessions[0].address : null;
      li.stateEl.textContent = tp('pt.silent_sending');
      if (await ptState.callbacks.ptPost(f.thread_id, PROGRESS_CHECK, st, null, forWhom)) {
        ok += 1;
        li.stateEl.textContent = tp('pt.silent_asked');
        li.classList.add('ok');
      } else {
        li.stateEl.textContent = tp('pt.silent_failed');
        li.classList.add('err');
        li.appendChild(st);
      }
    }
    ptState.sends.delete('muettes');
    clear(summary).appendChild(h('div', { class: ok === threads.length ? 'ok-line' : 'error-line',
      text: ok === threads.length
        ? tp('pt.silent_sent_all', { fils: tn('pt.rest_threads', ok) })
        : tp('pt.silent_sent_partial', { ok, total: threads.length }) }));
    $$('.pt-mu-act .btn:not(.primary)', panel).forEach((b) => b.remove());
    go.replaceWith(h('button', { class: 'btn', type: 'button', text: tp('common.close'),
      onclick: close }));
  }
  async function open() {
    button.disabled = true;
    panel.hidden = false;
    clear(panel).appendChild(h('div', { class: 'faint', text: tp('pt.silent_searching') }));
    let r;
    try {
      r = await api('GET', '/api/v3/ui/silent-sessions');
    } catch (e) {
      clear(panel);
      if (e.status !== 401) panel.appendChild(errorBox(e));
      panel.appendChild(h('div', { class: 'actions' },
        h('button', { class: 'btn', type: 'button', text: tp('common.close'), onclick: close })));
      return;
    }
    clear(panel);
    const filtered = r || /** @type {typeof r} */ ({});
    const threads = filtered.threads || [];
    if (!threads.length) {
      panel.appendChild(h('p', { class: 'pt-mu-title',
        text: tp('pt.silent_none', { min: filtered.threshold_min }) }));
      panel.appendChild(h('div', { class: 'actions' },
        h('button', { class: 'btn', type: 'button', text: tp('common.close'), onclick: close })));
      return;
    }
    const summary = h('div', { role: 'status' });
    const go = h('button', { class: 'btn primary', type: 'button',
      text: tp('pt.silent_go', { send: t('pt.send'), prompt: t('threads.status_prompt'), msgs: tn('pt.n_messages', threads.length) }) });
    go.addEventListener('click', () => send(threads, go, summary));
    panel.appendChild(h('p', { class: 'pt-mu-title',
      text: tp('pt.silent_found', { sessions: tn('pt.n_silent_sessions', filtered.sessions), min: filtered.threshold_min, fils: tn('pt.rest_threads', threads.length) }) }));
    panel.appendChild(h('ul', { class: 'pt-mu-list' }, threads.map(threadLine)));
    panel.appendChild(h('div', { class: 'faint pt-mu-note',
      text: tp('pt.silent_note') }));
    panel.appendChild(h('div', { class: 'actions pt-mu-act' },
      h('button', { class: 'btn', type: 'button', text: tp('common.cancel'), onclick: close }), go));
    panel.appendChild(summary);
    go.focus();
  }
  button.addEventListener('click', open);
  return { button, panel };
}

/**
 * @param {Deck[]} list
 * @returns {HTMLElement}
 */
export function ptAssemblages(list) {
  const box = h('div', { class: 'pt-compactions pt-assemblages' });
  const groups = [
    { decks: list.filter((d) => d.to_review > 0), title: 'pt.decks_title', label: 'pt.deck_label', button: 'pt.deck_btn' },
    { decks: list.filter((d) => !(d.to_review > 0)), title: 'pt.decks_read_title', label: 'pt.deck_read_label', button: 'pt.deck_read_btn' },
  ];
  for (const { decks, title, label, button } of groups) {
    if (!decks.length) continue;
    box.appendChild(h('div', { class: 'section-title' }, h('span', { text: t(title) }),
      h('span', { class: 'sub', text: t(decks.length > 1 ? 'pt.deck_many' : 'pt.deck_one', { n: decks.length }) })));
    for (const d of decks) box.appendChild(assemblageCard(d, label, button));
  }
  return box;
}

/**
 * @param {Deck} d @param {string} label @param {string} button
 * @returns {HTMLElement}
 */
function assemblageCard(d, label, button) {
  const open = h('button', { class: 'btn primary', type: 'button', text: t(button),
    onclick: () => navigate(`/threads/${d.thread_id}/doc/t${d.id}`) });
  const remainder = d.to_review > 0
    ? t(d.to_review === 1 ? 'pt.deck_blocks_one' : 'pt.deck_blocks_many', { n: d.to_review }) : null;
  return h('div', { class: 'card pt-compact', dataset: { doc: String(d.id) } },
    h('div', { class: 'pt-compact-head' },
      h('span', { class: 'pt-qmeta', text: [t(label), d.author ? t('pt.deck_by', { auteur: d.author }) : null]
        .filter(Boolean).join(' · ') }),
      forYouCorner(d, d.activity_at ? h('span', { class: 'pt-qmeta', text: ago(d.activity_at) }) : null)),
    h('p', { class: 'pt-compact-line' }, h('b', { text: d.title || `Deck #${d.id}` })),
    d.excerpt ? h('p', { class: 'pt-compact-line', text: d.excerpt }) : null,
    h('div', { class: 'pt-qmeta', text: [remainder && d.blocks ? `${remainder} / ${d.blocks}` : remainder,
      d.thread_subject || `#${d.thread_id}`]
      .filter(Boolean).join(' · ') }),
    h('div', { class: 'pt-compact-actions' }, open));
}

/**
 * @param {{context_sessions?: import('../core/session-values-pure.js').HeldSession[], compactions?: import('../core/session-values-pure.js').HeldSession[]}} data
 */
export function updateForYouGauges(data) {
  /** @type {HTMLElement[]} */
  const pills = ptState.alertPills;
  const roots = [document, ...pills.filter((pill) => !pill.isConnected)];
  const found = (/** @type {string} */ selector) => roots.flatMap((root) => [
    ...root.querySelectorAll(selector),
    ...(root instanceof HTMLElement && root.matches(selector) ? [root] : [])]);
  for (const x of data.context_sessions || []) {
    const metrics = x.metrics;
    if (!metrics) continue;
    for (const el of found(`.pt-alert-ctx[data-sid="${x.session_id}"] .gauge`)) el.replaceWith(gauge(metrics));
    for (const el of found(`.pt-pill[data-sid="${x.session_id}"] .pt-pill-m`)) {
      el.textContent = tp('pt.ctx_pill', { pct: metrics.percent });
    }
  }
  for (const a of data.compactions || []) {
    const metrics = a.metrics;
    if (!metrics || metrics.context_used == null) continue;
    for (const el of found(`.pt-fr-sys[data-aid="${a.id}"] .gauge`)) el.replaceWith(gauge(metrics));
  }
}

/**
 * Compaction moved to session handoff menu; only link to Sessions here.
 * @param {ContextSession[]} list
 * @returns {HTMLElement}
 */
export function ptAlertsContext(list) {
  const box = h('div', { class: 'pt-alerts', role: 'status' });
  for (const x of list) {
    box.appendChild(h('div', { class: 'pt-alert-ctx', dataset: { sid: String(x.session_id) } },
      h('span', { class: 'pt-alert-txt' },
        h('b', { text: measuredSessionName(x), title: sessionAddress(x) }),
        tp('pt.ctx_over_inline', { seuil: ALERT_THRESHOLD })),
      gauge(x.metrics),
      h('a', { class: 'link', href: '/sessions', text: tp('pt.sessions_link') })));
  }
  return box;
}
