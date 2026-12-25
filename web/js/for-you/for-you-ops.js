/*
 * Odea v2 — the user's interface, for-you-ops.js:
 * operational session/tool cards on "For You" and Sessions: silent-session follow-up panel
 * (`sessionsSilent`), compaction requests, pending tool permissions, tool disconnections
 * with interactive reconnect flow, pending review decks, abandoned handoffs, and context
 * threshold alerts.
 *
 * Imports `for-you-shared.js`; never imports `for-you.js` or sibling `for-you-*.js` modules.
 */

import { $, $$, sessionAddress, ago, api, appendAll, clear, errorBox, fmtHM, h, navigate,
  humanAgent, doSessionName, statePill, span, toolName } from '../core/core.js';
import { PROGRESS_CHECK } from '../composer/shortcuts-pure.js';
import { gauge } from '../participants/participants.js';
import { ALERT_THRESHOLD } from '../sessions/sessions-pure.js';
import { tn, tp } from '../i18n/i18n-pure.js';
import { handoffDate, abandonLine, handoffTitle, handoffMetaLine } from '../sessions/handoff-pure.js';
import { reconnectState, reconnectPaintKey } from './for-you-pure.js';
import { isRequest, minutesLeft, threadInstruction } from '../threads/permission-pure.js';
import { requestActions } from '../threads/thread-permission.js';
import { t } from '../i18n/i18n.js';
import { launchConsentBlock } from '../machines/launch-consent.js';
import { ptState, forYouSpaceBadge, forYouCorner, measuredSessionName } from './for-you-shared.js';

/** @typedef {import('../../../tests/front/types/api.generated.js').Routes} Routes */
/** @typedef {import('./for-you-sections-pure.js').Payload} Payload */
/** @typedef {NonNullable<Payload['compactions']>[number]} Compaction */
/** @typedef {NonNullable<Payload['permissions']>[number]} PermissionCard */
/**
 * A cut-off tool of the payload. `instruction` is read but no server type carries it.
 * @typedef {NonNullable<Payload['disconnections']>[number] & {instruction?: string}} Disconnection
 */
/** @typedef {NonNullable<Payload['decks']>[number]} Deck */
/** @typedef {NonNullable<Payload['abandoned_handoffs']>[number]} Handoff */
/** @typedef {NonNullable<Payload['context_sessions']>[number]} ContextSession */
/** @typedef {NonNullable<Routes['GET /api/v3/ui/silent-sessions']['threads']>[number]} SilentThread */
/** @typedef {import('./for-you-sections-pure.js').ReconnectStream} ReconnectStream */

// -- follow up on silent sessions ----------------------------------------------------------

/**
 * The button and its panel live in the Sessions screen (sessions.js); the sending logic
 * stays here, with `ptPost`.
 */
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
    const filtered = r || /** @type {typeof r} */ ({}); // an empty answer lists nothing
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

// -- compaction ----------------------------------------------------------------------------

/**
 * @param {Compaction[]} list
 * @returns {HTMLElement}
 */
export function ptCompactions(list) {
  const box = h('div', { class: 'pt-compactions' },
    h('div', { class: 'section-title' }, h('span', { text: tp('pt.compact_title') }),
      h('span', { class: 'sub', text: tn('pt.n_sessions', list.length) })));
  for (const a of list) {
    const stat = h('div', { class: 'pt-qstat' });
    const close = (/** @type {'done' | 'cancelled'} */ state) => async (/** @type {Event} */ ev) => {
      const b = /** @type {HTMLButtonElement} */ (ev.currentTarget); // a button listener
      b.disabled = true;
      try {
        await api('POST', `/api/v3/ui/actions/${a.id}/close`, { state });
      } catch (e) {
        b.disabled = false;
        if (e.status !== 401) clear(stat).appendChild(errorBox(e));
      }
    };
    box.appendChild(h('div', { class: 'card pt-compact', dataset: { aid: String(a.id) } },
      h('div', { class: 'pt-compact-head' },
        h('span', { class: 'pt-compact-name', text: measuredSessionName(a), title: sessionAddress(a) }),
        forYouCorner(a, a.metrics && a.metrics.context_used != null ? gauge(a.metrics) : null)),
      h('p', { class: 'pt-compact-line', text: a.human_line || tp('pt.compact_hint') }),
      h('div', { class: 'pt-qmeta', text: tp('pt.requested_by', { qui: humanAgent(a.requester), ago: ago(a.requested_on) })
        + (a.why ? ` · ${a.why}` : '') }),
      h('div', { class: 'pt-compact-actions' },
        h('button', { class: 'btn', type: 'button', text: tp('pt.compact_done'), onclick: close('done') }),
        h('button', { class: 'link', type: 'button', text: tp('pt.compact_cancel'), onclick: close('cancelled') })),
      stat));
  }
  return box;
}

// -- pending permissions -------------------------------------------------------------------

const ptPermExpanded = new Set();   // ids of the requests whose input is unfolded
const ptPermDone = new Map();       // id -> accepted decision (the card says "transmitted" until it leaves)

/**
 * @param {PermissionCard} p
 * @returns {HTMLElement}
 */
function ptRequestPermission(p) {
  // The actions are those of the thread banner (thread-permission.js).
  const remainder = minutesLeft(p, Date.now());
  const desc = p.description && p.description !== p.command ? p.description : '';
  const instruction = p.instruction || threadInstruction(p);
  const ageText = tp('perm.waiting_since', { ago: ago(p.since) })
    + (remainder === null ? '' : tp('perm.timeout_terminal', { min: remainder }));
  const el = h('div', { class: 'card pt-compact pt-permission', dataset: { aid: String(p.id) } });
  const g = requestActions(p, ptPermExpanded, ptPermDone, {
    shownDesc: desc,
    onToggle: (/** @type {boolean} */ open) => el.classList.toggle('is-expanded', open),
  });
  if (g.details.open) el.classList.add('is-expanded');
  appendAll(el, [
    h('div', { class: 'pt-permission-head' },
      h('span', { class: 'pt-permission-who' },
        h('span', { class: 'pt-compact-name', text: doSessionName(p), title: sessionAddress(p) }),
        p.tool ? h('span', { class: 'pt-permission-tool', text: p.tool }) : null),
      forYouCorner(p, h('span', { class: 'pt-permission-age', text: ageText }))),
    desc ? h('p', { class: 'pt-permission-desc', text: desc }) : null,
    p.command ? h('pre', { class: 'pt-permission-cmd pt-permission-preview', text: p.command }) : null,
    g.details,
    g.actions,
    g.notice,
    instruction ? h('p', { class: 'pt-compact-line faint', text: instruction }) : null,
    g.stat]);
  return el;
}

/**
 * @param {PermissionCard[]} list
 * @returns {HTMLElement}
 */
export function ptPermissions(list) {
  const box = h('div', { class: 'pt-compactions pt-permissions' },
    h('div', { class: 'section-title' }, h('span', { text: tp('pt.perm_title') }),
      h('span', { class: 'sub', text: tn('pt.n_sessions', list.length) })));
  for (const p of list) {
    if (isRequest(p)) {
      box.appendChild(ptRequestPermission(p));
      continue;
    }
    const stat = h('div', { class: 'pt-qstat' });
    const seen = async (/** @type {Event} */ ev) => {
      const b = /** @type {HTMLButtonElement} */ (ev.currentTarget); // a button listener
      b.disabled = true;
      try {
        await api('POST', `/api/v3/ui/actions/${p.id}/close`, { state: 'cancelled' });
      } catch (e) {
        b.disabled = false;
        if (e.status !== 401) clear(stat).appendChild(errorBox(e));
      }
    };
    const request = p.description || p.tool;
    box.appendChild(h('div', { class: 'card pt-compact pt-permission', dataset: { aid: String(p.id) } },
      h('div', { class: 'pt-compact-head' },
        h('span', { class: 'pt-compact-name', text: doSessionName(p), title: sessionAddress(p) }),
        forYouSpaceBadge(p)),
      h('p', { class: 'pt-compact-line', text: p.tool && p.description
        ? tp('perm.waits_tool', { outil: p.tool }) : tp('perm.waits_plain') }),
      request ? h('pre', { class: 'pt-permission-cmd', text: request }) : null,
      h('p', { class: 'pt-compact-line', text: p.instruction || '' }),
      h('div', { class: 'pt-qmeta', text: tp('perm.waiting_since', { ago: ago(p.since) }) }),
      h('div', { class: 'pt-compact-actions' },
        h('button', { class: 'link', type: 'button', text: tp('pt.seen'), onclick: seen })),
      stat));
  }
  return box;
}

// -- consent a tool waits for before its launch --------------------------------------------

/** One card per machine and tool; only the machine's owner is sent them.
 * @param {import('../../../tests/front/types/api.generated.js').Apiv3LaunchConsentCard[]} list */
export function ptLaunchConsents(list) {
  const box = h('div', { class: 'pt-compactions pt-consents' },
    h('div', { class: 'section-title' }, h('span', { text: tp('consent.title') }),
      h('span', { class: 'sub', text: tn('pt.n_machines', new Set(list.map((c) => c.machine_id)).size) })));
  for (const c of list) {
    const name = toolName(c.tool);
    box.appendChild(h('div', { class: 'card pt-compact pt-consent', dataset: { consent: `${c.machine_id}|${c.tool}` } },
      h('div', { class: 'pt-compact-head' },
        h('span', { class: 'pt-compact-name', text: tp('pt.tool_on_machine', { outil: name, machine: c.machine }) })),
      launchConsentBlock({ machineId: c.machine_id, machine: c.machine, toolId: c.tool, tool: name,
        kind: c.kind, request: c.request, mine: true }, () => /** @type {any} */ (ptState.callbacks).refreshForYou('geste'))));
  }
  return box;
}

// -- tool disconnected on a machine --------------------------------------------------------

/** @param {Reconnection} s the id of its flow, for a path */
const flowId = (s) => encodeURIComponent(s.stream?.id ?? '');

/**
 * What one cut-off card keeps between two redraws.
 * @typedef {{d: Disconnection, stream: ReconnectStream | null, code: string,
 *   timer: ReturnType<typeof setInterval> | null, inFlight: boolean,
 *   error: (Parameters<typeof errorBox>[0] & {status?: number}) | null}} Reconnection
 */
/** @type {Map<string, Reconnection>} */
const ptReco = new Map(); // card id -> its reconnection

/**
 * @param {Disconnection} d
 */
function stateReco(d) {
  let s = ptReco.get(d.id);
  if (!s) {
    // The server declares `reconnect` as a string and never fills it; the screen reads a flow.
    const stream = /** @type {ReconnectStream | null} */ (/** @type {unknown} */ (d.reconnect || null));
    s = { d, stream, code: '', timer: null, inFlight: false, error: null };
    ptReco.set(d.id, s);
  }
  s.d = d;
  const reconnect = /** @type {ReconnectStream | null} */ (/** @type {unknown} */ (d.reconnect)); // as above
  if (reconnect && (!s.stream || s.stream.id === reconnect.id)) s.stream = reconnect;
  return s;
}

/**
 * @param {Reconnection} s
 */
function paintReco(s) {
  const z = /** @type {HTMLElement|null} */ (document.querySelector(`.pt-deconnexion[data-aid="${s.d.id}"] .pt-reco`));
  if (!z) return;
  const key = reconnectPaintKey(s.stream, s.inFlight, s.error);
  if (z.dataset.paint === key) return;
  z.dataset.paint = key;
  clear(z).appendChild(contentReco(s));
}

/**
 * @param {Reconnection} s
 */
function followReco(s) {
  const e = reconnectState(s.stream, s.d.machine);
  if (!e.follow) {
    clearInterval(s.timer ?? undefined);
    s.timer = null;
    return;
  }
  if (s.timer) return;
  s.timer = setInterval(async () => {
    if (!document.querySelector(`.pt-deconnexion[data-aid="${s.d.id}"]`)) {
      // The card is gone (connection back, other page): stop.
      clearInterval(s.timer ?? undefined);
      s.timer = null;
      return;
    }
    try {
      /** @type {Routes['GET /api/v3/ui/reconnects/{stream_id}']} */
      const view = await api('GET', `/api/v3/ui/reconnects/${flowId(s)}`);
      s.stream = view;
      s.error = null;
    } catch (err) {
      if (err.status === 404) s.stream = null;
      else s.error = err;
    }
    followReco(s);
    paintReco(s);
  }, 2000);
}

/**
 * @param {Reconnection} s
 * @param {() => Promise<ReconnectStream>} run
 */
async function actionReco(s, run) {
  if (s.inFlight) return;
  s.inFlight = true;
  s.error = null;
  paintReco(s);
  try {
    s.stream = await run();
  } catch (err) {
    s.error = err;
  }
  s.inFlight = false;
  followReco(s);
  paintReco(s);
}

/**
 * @param {Reconnection} s
 * @returns {HTMLElement}
 */
function contentReco(s) {
  const e = reconnectState(s.stream, s.d.machine);
  const z = h('div', { class: 'pt-reco-corps' });
  if (e.view === 'bouton') {
    if (e.line) z.appendChild(h('p', { class: 'pt-compact-line' + (e.error ? ' pt-reco-echec' : ''),
      text: e.line }));
    z.appendChild(h('div', { class: 'pt-compact-actions' },
      h('button', { class: 'btn primary', type: 'button', text: e.button, disabled: s.inFlight,
        onclick: () => actionReco(s, () => api('POST', '/api/v3/ui/reconnects', { card: s.d.id })) })));
  } else if (e.view === 'lien') {
    z.appendChild(h('p', { class: 'pt-compact-line' },
      e.code ? '1. ' : '', tp('pt.reco_open_intro'),
      h('a', { href: s.stream?.url, target: '_blank', rel: 'noopener noreferrer', class: 'pt-reco-link',
        text: tp('pt.reco_open_link') })));
    if (s.stream?.user_code) {
      z.appendChild(h('p', { class: 'pt-compact-line' }, tp('pt.reco_type_code'),
        h('code', { text: s.stream?.user_code })));
    }
    if (e.code) {
      const field = h('input', { type: 'text', class: 'pt-reco-code', autocomplete: 'off',
        spellcheck: 'false', autocapitalize: 'off', 'aria-label': tp('pt.reco_code_aria'),
        placeholder: tp('pt.reco_code_ph'), maxlength: '600' });
      field.value = s.code;
      const send = () => {
        const code = field.value;
        s.code = '';
        field.value = '';
        if (!code.trim()) return;
        actionReco(s, () => api('POST', `/api/v3/ui/reconnects/${flowId(s)}/code`,
          { code }));
      };
      field.addEventListener('input', () => { s.code = field.value; });
      field.addEventListener('keydown', (/** @type {KeyboardEvent} */ ev) => { if (ev.key === 'Enter') send(); });
      z.appendChild(h('div', { class: 'pt-compact-actions pt-reco-saisie' },
        h('span', { text: tp('pt.reco_step2') }), field,
        h('button', { class: 'btn primary', type: 'button', text: s.inFlight ? tp('pt.reco_sending') : tp('pt.reco_submit'), disabled: s.inFlight,
          onclick: send })));
    } else if (e.line) {
      z.appendChild(h('p', { class: 'pt-compact-line', text: e.line }));
    }
  } else {
    z.appendChild(h('p', { class: 'pt-compact-line' + (e.view === 'fait' ? ' pt-reco-ok' : ''),
      text: e.line }));
  }
  if (e.cancel) {
    z.appendChild(h('div', { class: 'pt-compact-actions' },
      h('button', { class: 'link', type: 'button', text: tp('common.cancel'), disabled: s.inFlight,
        onclick: () => actionReco(s, () => api('POST',
          `/api/v3/ui/reconnects/${flowId(s)}/cancel`, {})) })));
  }
  if (s.stream && s.stream.expires_on && e.view === 'lien') {
    z.appendChild(h('div', { class: 'pt-qmeta', text: tp('pt.reco_link_until', { heure: fmtHM.format(new Date(s.stream.expires_on)) }) }));
  }
  if (s.error && s.error.status !== 401) z.appendChild(errorBox(s.error));
  return z;
}

/**
 * @param {Disconnection[]} list
 * @returns {HTMLElement}
 */
export function ptDisconnections(list) {
  const box = h('div', { class: 'pt-compactions pt-deconnexions' },
    h('div', { class: 'section-title' }, h('span', { text: tp('pt.deco_title') }),
      h('span', { class: 'sub', text: tn('pt.n_machines', list.length) })));
  for (const d of list) {
    const s = d.reconnectable ? stateReco(d) : null;
    box.appendChild(h('div', { class: 'card pt-compact pt-deconnexion', dataset: { aid: String(d.id) } },
      h('div', { class: 'pt-compact-head' },
        h('span', { class: 'pt-compact-name', text: tp('pt.tool_on_machine', { outil: d.tool_name, machine: d.machine }) })),
      h('p', { class: 'pt-compact-line', text: tp('pt.deco_one', { outil: d.tool_name, machine: d.machine }) }),
      s ? h('div', { class: 'pt-reco', dataset: { paint: reconnectPaintKey(s.stream, s.inFlight, s.error) } },
        contentReco(s))
        : h('p', { class: 'pt-compact-line', text: d.instruction || '' }),
      h('div', { class: 'pt-qmeta', text: [d.since ? tp('pt.disconnected_ago', { ago: ago(d.since) }) : '', d.reason || '']
        .filter(Boolean).join(' · ') })));
    if (s) followReco(s);
  }
  return box;
}

// -- decks, abandoned handoffs and context alerts ------------------------------------------

/**
 * A review deck with blocks awaiting their decision. The decision is made block by block in
 * the document: the card leads there.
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
 * @param {Handoff[]} list
 * @returns {HTMLElement}
 */
export function ptHandoff(list) {
  const box = h('div', { class: 'pt-compactions' },
    h('div', { class: 'section-title' }, h('span', { text: handoffTitle(list) }),
      h('span', { class: 'sub', text: tn('pt.n_sessions', list.length) })));
  for (const r of list) {
    const stat = h('div', { class: 'pt-qstat' });
    const seen = h('button', { class: 'btn', type: 'button', text: tp('pt.seen') });
    seen.onclick = async () => {
      seen.disabled = true;
      try {
        await api('POST', `/api/v3/ui/handoffs/${r.id}/seen`, {});
        ptState.callbacks.refreshForYou('geste');
      } catch (e) {
        seen.disabled = false;
        if (e.status !== 401) clear(stat).appendChild(errorBox(e));
      }
    };
    const badge = forYouSpaceBadge(r);
    box.appendChild(h('div', { class: 'card pt-compact', dataset: { relais: String(r.id) } },
      badge ? h('div', { class: 'pt-compact-head' },
        h('span', { class: 'pt-compact-name', text: abandonLine(r) }), badge)
        : h('p', { class: 'pt-compact-line', text: abandonLine(r) }),
      h('div', { class: 'pt-qmeta', text: handoffMetaLine(r, humanAgent(r.requester || ''), ago(handoffDate(r))) }),
      h('div', { class: 'pt-compact-actions' }, seen,
        h('a', { class: 'link', href: '/sessions', text: tp('pt.see_sessions') })),
      stat));
  }
  return box;
}

/**
 * Redraws in place the gauges and percentages a pushed value changed: the context alerts
 * (rows and header pills) and the compaction cards.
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
    for (const el of found(`.pt-compact[data-aid="${a.id}"] .gauge`)) el.replaceWith(gauge(metrics));
  }
}

/**
 * Decision: one line per session beyond the threshold, with the link to Sessions, where the
 * Context column lives. "Ask to compact" has left the interface (handoff replaces it, "Hand
 * off…" in the session's ⋯ menu).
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
