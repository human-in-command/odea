
import { tp } from '../i18n/i18n-pure.js';
import { api, clear, errorBox, h } from '../core/core.js';
import { t } from '../i18n/i18n.js';
import { placeOf, PLACES } from './shortcuts-pure.js';
import { lengthWarning, loadPresets } from './composer.js';

/** @typedef {import('../../../tests/front/types/api.generated.js').UiPreset} Preset */
/** @template {keyof import('../../../tests/front/types/api.generated.js').Routes} R @typedef {import('../../../tests/front/types/api.generated.js').Reply<R>} Reply */

function presetForm() {
  const title = h('input', { class: 'pt-field', type: 'text', maxlength: '100',
    placeholder: tp('presets.title_ph'), 'aria-label': tp('presets.title_aria') });
  // Omit maxlength so pastes are not silently truncated; server validates MESSAGE_MAX.
  const content = h('textarea', { class: 'pt-field', rows: '3',
    placeholder: tp('presets.body_ph'), 'aria-label': tp('presets.body_aria') });
  const warning = lengthWarning(content);
  const place = h('select', { class: 'pt-field' },
    ...PLACES.map((l) => h('option', { value: l, text: t('presets.where_' + l) })));
  const placeLabel = h('label', { class: 'pt-pplace' },
    h('span', { text: t('presets.where') }), place);
  /** @param {Preset | null} preset the preset to prefill, null: an empty creation form */
  const fill = (preset) => {
    title.value = preset ? preset.title : '';
    content.value = preset ? preset.content : '';
    place.value = preset ? placeOf(preset) : 'thread';
  };
  return { title, content, warning, place, placeLabel, fill };
}

/**
 * @param {Preset} p
 * @param {(preset: Preset) => void} onEdit
 * @param {(preset: Preset, confirmation: HTMLElement) => void} onDelete
 */
function presetRow(p, onEdit, onDelete) {
  const conf = h('div', { class: 'confirm', hidden: true },
    h('div', { class: 'faint', text: tp('presets.confirm_del', { titre: p.title }) }),
    h('div', { class: 'actions' },
      h('button', { class: 'btn danger small', type: 'button', text: tp('presets.delete'),
        onclick: () => onDelete(p, conf) }),
      h('button', { class: 'btn small', type: 'button', text: tp('presets.cancel'),
        onclick: () => { conf.hidden = true; } })));
  return h('div', { class: 'pt-prow' },
    h('span', { class: 'pt-prow-t', text: p.title }),
    h('span', { class: 'faint pt-prow-l', text: t('presets.where_' + placeOf(p)) }),
    h('button', { class: 'chip', type: 'button', text: tp('presets.edit'), title: tp('presets.edit_tip'),
      onclick: () => onEdit(p) }),
    h('button', { class: 'chip', type: 'button', text: tp('presets.delete'), title: tp('presets.delete_tip'),
      onclick: () => { conf.hidden = false; } }),
    conf);
}

/**
 * @param {Preset} edited
 * @param {string} title
 * @param {string} content
 * @param {string} place
 */
function changedFields(edited, title, content, place) {
  /** @type {{ title?: string, content?: string, place?: string }} */
  const body = {};
  if (title !== edited.title) body.title = title;
  if (content !== edited.content) body.content = content;
  if (place !== placeOf(edited)) body.place = place;
  return body;
}

export function presetsPanel() {
  const gList = h('div', { class: 'pt-plist' });
  const gstat = h('div', { role: 'status' });
  const form = presetForm();
  const save = h('button', { class: 'btn small primary', type: 'button', text: tp('presets.save') });
  const closeG = h('button', { class: 'chip pt-gclose', type: 'button', text: tp('visio.close') });
  const panelG = h('div', { class: 'pt-management', hidden: true },
    h('div', { class: 'pt-ghead' }, h('span', { class: 'pt-gtitre', text: tp('presets.heading') }), closeG),
    gList, form.title, form.content, form.warning, form.placeLabel,
    h('div', { class: 'pt-gact' },
      h('span', { class: 'cmp-hint', text: tp('presets.shared_hint') }),
      h('span', { class: 'pt-fill' }), save),
    gstat);
  // Stop click bubbling to parent For You card which opens the thread.
  panelG.addEventListener('click', (/** @type {Event} */ ev) => ev.stopPropagation());
  panelG.addEventListener('keydown', (/** @type {KeyboardEvent} */ ev) => { if (ev.key === 'Escape') closeManagement(); });
  /** @type {Preset | null} the preset being edited, null: creation */
  let inEdition = null;
  /** @param {Preset} p */
  function edit(p) {
    inEdition = p;
    form.fill(p);
    clear(gstat);
    form.title.focus();
  }
  function resetForm() {
    inEdition = null;
    form.fill(null);
  }
  /** @param {Preset[]} items */
  function drawList(items) {
    clear(gList);
    if (!items.length) {
      gList.appendChild(h('div', { class: 'faint', text: tp('presets.empty') }));
      return;
    }
    for (const p of items) gList.appendChild(presetRow(p, edit, deletePreset));
  }
  function refreshManagement() {
    loadPresets(true).then(drawList,
      (e) => { if (e.status !== 401) clear(gstat).appendChild(errorBox(e)); });
  }
  /** @param {Preset} p @param {HTMLElement} conf */
  async function deletePreset(p, conf) {
    conf.hidden = true;
    try {
      const presetRoute = `/api/v3/admin/presets/${p.id}`;
      await /** @type {Promise<Reply<'DELETE /api/v3/admin/presets/{preset_id}'>>} */ (api('DELETE', presetRoute));
    } catch (e) {
      if (e.status !== 401) clear(gstat).appendChild(errorBox(e));
      return;
    }
    if (inEdition && inEdition.id === p.id) resetForm();
    clear(gstat).appendChild(h('div', { class: 'ok-line', text: tp('presets.deleted') }));
    refreshManagement();
  }
  async function savePreset() {
    const title = form.title.value;
    const content = form.content.value;
    if (!title.trim() || !content.trim()) {
      clear(gstat).appendChild(h('div', { class: 'faint',
        text: tp('presets.required') }));
      return;
    }
    const place = form.place.value;
    const body = inEdition ? changedFields(inEdition, title, content, place) : { title, content, place };
    if (inEdition && !Object.keys(body).length) {
      clear(gstat).appendChild(h('div', { class: 'faint', text: tp('presets.nothing_changed') }));
      return;
    }
    save.disabled = true;
    try {
      if (inEdition) {
        const editedRoute = `/api/v3/admin/presets/${inEdition.id}`;
        await /** @type {Promise<Reply<'PATCH /api/v3/admin/presets/{preset_id}'>>} */ (api('PATCH', editedRoute, body));
      } else {
        await /** @type {Promise<Reply<'POST /api/v3/admin/presets'>>} */ (api('POST', '/api/v3/admin/presets', body));
      }
    } catch (e) {
      // Keep user input intact on 422 validation errors (bounds, anti-secrets).
      if (e.status !== 401) clear(gstat).appendChild(errorBox(e));
      save.disabled = false;
      return;
    }
    save.disabled = false;
    resetForm();
    clear(gstat).appendChild(h('div', { class: 'ok-line', text: tp('presets.saved') }));
    refreshManagement();
  }
  save.addEventListener('click', savePreset);
  function open() {
    resetForm();
    clear(gstat);
    panelG.hidden = false;
    refreshManagement(); // force fresh fetch for ground truth rather than page cache
    form.title.focus();
  }
  function closeManagement() {
    panelG.hidden = true;
    resetForm();
    clear(gstat);
  }
  closeG.addEventListener('click', closeManagement);
  return { panel: panelG, open, close: closeManagement };
}
