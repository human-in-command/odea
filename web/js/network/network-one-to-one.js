
import { $, HUMAN_TYPE, all, api, clear, doSessionName, errorBox, h, navigate, sessionAddress } from '../core/core.js';
import { openDialog } from '../core/dialog.js';
import { current } from '../shell/state.js';
import { graph as sharedGraph } from './network-graph.js';
import { hideTip } from './network-tips.js';
import { humLabel } from './network-names.js';
import { oneToOneRequest } from './network-one-to-one-pure.js';
import { noticeText, tp } from '../i18n/i18n-pure.js';

/** @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewSession} UiSession */
/** @typedef {import('../../../tests/front/types/api.generated.js').Reply<'GET /api/v3/threads'>} ThreadListReply */
/** @typedef {Partial<UiSession> & { agent_handle: string }} OneToOneSession */

/** @type {{ humains?: Array<Parameters<typeof humLabel>[0]> }} */
const graph = /** @type {{ humains?: Array<Parameters<typeof humLabel>[0]> }} */ (/** @type {unknown} */ (sharedGraph));

/** @type {ReturnType<typeof openDialog> | null} */
let oneDialogCtrl = null;

export function closeDialogOneForOne() {
  if (!oneDialogCtrl) return;
  const ctrl = oneDialogCtrl;
  oneDialogCtrl = null;
  ctrl.close({ restoreFocus: true });
}

/**
 * One-shot read of open threads; Network only tracks the active period.
 * @param {OneToOneSession} s
 */
async function oneToOneThread(s) {
  /** @type {{ items: ThreadListReply['items'] }} */
  const r = await all('/api/v3/threads?state=open');
  return (r.items || []).find((t) => {
    const ps = t.participants || [];
    return ps.length === 2
      && ps.some((p) => p.agent_type === HUMAN_TYPE)
      && ps.some((p) => p.agent_type !== HUMAN_TYPE && p.handle === s.agent_handle
        && (s.code ? p.session_code === s.code : !p.session_code));
  }) || null;
}

let oneForProgressInOne = false;
/**
 * Unreadable thread list must not block opening the dialog; server still validates.
 * @param {OneToOneSession | null | undefined} s
 */
export async function oneProposeForOne(s) {
  if (!s || !s.agent_handle || oneForProgressInOne) return;
  oneForProgressInOne = true;
  let existing = null;
  try { existing = await oneToOneThread(s); }
  catch (err) {
    const e = /** @type {{ status?: number }} */ (err);
    if (e.status === 401) { oneForProgressInOne = false; return; }
  }
  oneForProgressInOne = false;
  if (current !== 'reseau') return;
  if (existing) { navigate(`/threads/${existing.id}`); return; }
  openDialogOneForOne(s);
}

/**
 * @param {OneToOneSession} s
 */
function openDialogOneForOne(s) {
  closeDialogOneForOne();
  dispatchEvent(new Event('odea:network-one2one'));
  const name = doSessionName(s);
  const address = sessionAddress(s);
  const terminated = s.state === 'ended';
  const status = h('div', { class: 'cmp-stat', role: 'status' });
  const input = h('input', { class: 'close-text', type: 'text', maxlength: '200',
    value: `${humLabel((graph.humains || [])[0]) || tp('net.me')} ↔ ${name}`,
    placeholder: tp('net.one2one_ph'), 'aria-label': tp('net.one2one_aria') });
  const open = h('button', { class: 'btn primary', type: 'button', text: tp('net.open_thread_btn') });
  const cancel = h('button', { class: 'btn', type: 'button', text: tp('presets.cancel') });
  if (terminated) { open.disabled = true; input.disabled = true; }
  const card = h('div', { class: 'one2one card' },
    h('div', { class: 'section-title' }, h('span', { text: tp('net.one2one_title', { nom: name }) }),
      h('span', { class: 'sub', text: tp('net.one2one_len') })),
    input,
    terminated ? h('div', { class: 'warn-line',
      text: tp('net.one2one_ended') })
      : s.warning_code ? h('div', { class: 'warn-line', text: noticeText(s.warning_code) }) : null,
    h('div', { class: 'cmp-act' },
      terminated ? null : h('span', { class: 'cmp-hint', text: tp('net.one2one_hint', { adresse: address }) }),
      h('span', { class: 'pt-fill' }), cancel, open),
    status);
  // Dismiss tap tooltip so it does not linger under the dialog card.
  hideTip();
  oneDialogCtrl = openDialog({
    role: 'dialog',
    modal: false,
    label: tp('net.one2one_dlg_aria', { nom: name }),
    mountTo: $('#graph-wrap'),
    panelEl: card,
    closeOnOutsideClick: false,
    initialFocus: null,
    onClose: () => { oneDialogCtrl = null; },
  });
  if (!terminated) { input.focus(); input.select(); } else cancel.focus();
  cancel.addEventListener('click', closeDialogOneForOne);
  input.addEventListener('keydown', (/** @type {KeyboardEvent} */ ev) => {
    if (ev.key === 'Enter') { ev.preventDefault(); open.click(); }
  });
  open.addEventListener('click', async () => {
    if (open.disabled) return;
    const subject = input.value.trim();
    // Guard programmatic paste beyond maxlength.
    if (subject.length < 3 || subject.length > 200) {
      clear(status).appendChild(h('div', { class: 'error-line', role: 'alert',
        text: subject ? tp('net.one2one_too_long')
          : tp('net.one2one_too_short') }));
      input.focus();
      return;
    }
    open.disabled = true;
    try {
      /** @type {import('../../../tests/front/types/api.generated.js').Reply<'POST /api/v3/ui/threads'>} */
      const view = await api('POST', '/api/v3/ui/threads', oneToOneRequest(subject, address));
      closeDialogOneForOne();
      navigate(`/threads/${view.id}`);
    } catch (err) {
      const e = /** @type {{ status?: number }} */ (err);
      if (e.status !== 401) clear(status).appendChild(errorBox(err));
      open.disabled = false;
    }
  });
}
