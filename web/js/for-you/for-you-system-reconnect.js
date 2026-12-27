// @ts-check

import { api, clear, errorBox, fmtHM, h } from '../core/core.js';
import { tp } from '../i18n/i18n-pure.js';
import { reconnectState, reconnectPaintKey } from './for-you-pure.js';
import { choiceBlock } from './for-you-system-choices.js';

/** @typedef {import('../../../tests/front/types/api.generated.js').Routes} Routes */
/** @typedef {import('./for-you-sections-pure.js').ReconnectStream} ReconnectStream */
/**
 * instruction is read at runtime but omitted from the generated server type.
 * @typedef {NonNullable<import('./for-you-sections-pure.js').Payload['disconnections']>[number] & {instruction?: string}} Disconnection
 */
/**
 * @typedef {{d: Disconnection, stream: ReconnectStream | null, code: string,
 *   timer: ReturnType<typeof setInterval> | null, inFlight: boolean, done: () => void,
 *   held: {id: string|null, reason: string},
 *   error: (Parameters<typeof errorBox>[0] & {status?: number}) | null}} Reconnection
 */
/** @type {Map<string, Reconnection>} */
const ptReco = new Map();

const REMOVE = () => ({ id: 'removed', label: tp('pt.removed_btn'), detail: tp('pt.removed_tip') });

/**
 * @param {Disconnection} d
 */
function stateReco(d) {
  let s = ptReco.get(d.id);
  if (!s) {
    // Server declares reconnect as string but sends a stream object at runtime.
    const stream = /** @type {ReconnectStream | null} */ (/** @type {unknown} */ (d.reconnect || null));
    s = { d, stream, code: '', timer: null, inFlight: false, error: null, done: () => {}, held: { id: null, reason: '' } };
    ptReco.set(d.id, s);
  }
  s.d = d;
  const reconnect = /** @type {ReconnectStream | null} */ (/** @type {unknown} */ (d.reconnect));
  if (reconnect && (!s.stream || s.stream.id === reconnect.id)) s.stream = reconnect;
  return s;
}

/**
 * The reconnect steps of a disconnected tool, inside its card.
 * @param {Disconnection} d
 * @param {() => void} done
 * @returns {HTMLElement}
 */
export function reconnectZone(d, done) {
  if (!d.reconnectable) {
    const s = { d, done, held: { id: null, reason: '' } };
    return h('div', { class: 'pt-reconnect' }, offer(/** @type {Reconnection} */ (s), [REMOVE()]));
  }
  const s = stateReco(d);
  s.done = done;
  const zone = h('div', { class: 'pt-reconnect', dataset: { paint: reconnectPaintKey(s.stream, s.inFlight, s.error) } },
    contentReco(s));
  followReco(s);
  return zone;
}

/** @param {Reconnection} s @param {{id: string, label: string, detail?: string}[]} options */
function offer(s, options) {
  const block = choiceBlock(options, { held: s.held, send: async (option) => {
    if (option.id === 'reconnect') {
      await actionReco(s, () => api('POST', '/api/v3/ui/reconnects', { card: s.d.id }));
      return;
    }
    await api('POST', '/api/v3/ui/machines/choices',
      { machine_id: s.d.machine_id, kind: 'tool', key: s.d.tool, state: 'removed' });
    s.done();
  } });
  return h('div', { class: 'pt-reco-corps' }, block.answers, block.side);
}

/** @param {Reconnection} s */
const flowId = (s) => encodeURIComponent(s.stream?.id ?? '');

/**
 * @param {Reconnection} s
 */
function paintReco(s) {
  const z = /** @type {HTMLElement|null} */ (document.querySelector(`.pt-fr-sys[data-aid="${s.d.id}"] .pt-reconnect`));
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
    if (!document.querySelector(`.pt-fr-sys[data-aid="${s.d.id}"]`)) {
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
    z.appendChild(offer(s, [{ id: 'reconnect', label: e.button || tp('pt.reco_btn') }, REMOVE()]));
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
    z.appendChild(h('div', { class: 'pt-qmeta', text: tp('pt.reco_link_until', { time: fmtHM.format(new Date(s.stream.expires_on)) }) }));
  }
  if (s.error && s.error.status !== 401) z.appendChild(errorBox(s.error));
  return z;
}

