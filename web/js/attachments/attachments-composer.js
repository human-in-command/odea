// Never imports attachments.js or attachments-cards.js (cycle guard).

import { tp } from '../i18n/i18n-pure.js';
import { api, clear, sendFile, errorBox, h } from '../core/core.js';
import { t as tr } from '../i18n/i18n.js';
import { ACCEPT, addHelp, depositPath, fileKind, readDisplay, pasteName,
  refusalBeforeSend, readableSize } from './attachments-pure.js';
import { icon, readDataUrl } from './attachments-media.js';

/** @typedef {import('../../../tests/front/types/api.js').PendingFile} PendingFile */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3MessageDisplay} Display */
/** @template {keyof import('../../../tests/front/types/api.generated.js').Routes} R @typedef {import('../../../tests/front/types/api.generated.js').Reply<R>} Reply */

const DISPLAY_PATH = '/api/v3/ui/me/display';
const DISPLAY_CHOICE = [['inline', 'pieces.disp_inline'], ['large', 'pieces.disp_large']];
/** @type {Promise<Display | null> | null} */
let preference = null;
/** @type {Display | null} */
let knownPref = null;
/** @type {Set<(value: Display | null) => void>} */
const subscribers = new Set();

/** @param {Display | null} v */
function setPreference(v) {
  knownPref = v;
  for (const f of subscribers) f(v);
}

// Retry on network error or 401 before session opens; 404 (older server) stays cached.
export function readPreference() {
  if (!preference) {
    const reply = /** @type {Promise<Reply<'GET /api/v3/ui/me/display'>>} */ (api('GET', DISPLAY_PATH));
    preference = reply.then((r) => {
      setPreference(readDisplay(r));
      return knownPref;
    }, (e) => {
      if (!e || !e.status || e.status === 401) preference = null;
      return null;
    });
  }
  return preference;
}

/**
 * @param {(value: Display) => void} choose
 * @param {string} tagLabel
 * @param {boolean} [menu]
 */
function displaySegment(choose, tagLabel, menu) {
  const el = h('div', { class: 'seg', role: menu ? 'group' : 'radiogroup', 'aria-label': tagLabel },
    ...DISPLAY_CHOICE.map(([v, key]) => h('button', { type: 'button', role: menu ? 'menuitemradio' : 'radio', dataset: { affichage: v }, text: tp(key) })));
  const btns = [...el.querySelectorAll('[data-affichage]')];
  /** @param {string} v */
  const mark = (v) => {
    for (const b of btns) {
      b.classList.toggle('on', b.dataset.affichage === v);
      b.setAttribute('aria-checked', String(b.dataset.affichage === v));
    }
  };
  el.addEventListener('click', (/** @type {Event & { target: Element }} */ ev) => {
    const b = /** @type {HTMLElement | null} */ (ev.target.closest('[data-affichage]'));
    if (!b) return;
    ev.stopPropagation();
    choose(/** @type {Display} */ (b.dataset.affichage));
  });
  el.addEventListener('keydown', (/** @type {KeyboardEvent} */ ev) => {
    if (ev.key !== 'ArrowLeft' && ev.key !== 'ArrowRight') return;
    const i = btns.indexOf(document.activeElement);
    if (i < 0) return;
    ev.preventDefault();
    ev.stopPropagation();
    const j = (i + 1) % btns.length;
    choose(btns[j].dataset.affichage);
    btns[j].focus();
  });
  return { el, mark };
}

export function displayGroup() {
  const seg = displaySegment(async (v) => {
    const before = knownPref;
    if (!before || v === before) return;
    seg.mark(v);
    try {
      const reply = await /** @type {Promise<Reply<'PUT /api/v3/ui/me/display'>>} */ (
        api('PUT', DISPLAY_PATH, { display: v }));
      setPreference(readDisplay(reply) || v);
      preference = Promise.resolve(knownPref);
    } catch (e) {
      setPreference(before);
    }
  }, tp('pieces.disp_label'), true);
  const g = h('div', { class: 'menu-theme menu-affichage', role: 'group', 'aria-label': tp('pieces.disp_label'), hidden: true,
    title: tp('pieces.disp_tip') },
  h('span', { class: 'menu-theme-t', text: tp('pieces.disp_label') }), seg.el);
  subscribers.add((v) => {
    if (v) seg.mark(v);
    g.hidden = !v;
  });
  // Retry once navigation occurs if preference was read before session opened.
  addEventListener('odea:navigation', () => { if (g.hidden) readPreference(); });
  readPreference();
  return g;
}

/**
 * @param {PendingFile} x
 * @param {((entry: PendingFile) => void) | undefined} onEditImage
 * @param {() => void} onWithdraw
 */
function pendingRow(x, onEditImage, onWithdraw) {
  const withdraw = h('button', { class: 'cmp-attachment-x', type: 'button', text: '×',
    'aria-label': tp('pieces.remove_aria', { nom: x.name }), title: tp('pieces.remove') });
  withdraw.addEventListener('click', onWithdraw);
  const kind = fileKind(x.file);
  const thumbnail = kind === 'image' ? h('img', { class: 'cmp-attachment-img', alt: '' })
    : kind === 'pdf' ? h('span', { class: 'cmp-attachment-ic', text: 'PDF' })
      : h('span', { class: 'cmp-attachment-ic', title: kind === 'archive' ? tp('pieces.kind_zip') : kind === 'video' ? tp('pieces.kind_video') : kind === 'audio' ? tp('pieces.kind_audio') : kind === 'texte' ? tp('pieces.kind_text') : tp('pieces.kind_file') },
        icon(kind, '20'));
  if (thumbnail.tagName === 'IMG') readDataUrl(x.file).then((u) => { thumbnail.src = u; }, () => {});
  const edit = (kind === 'image' && typeof onEditImage === 'function')
    ? h('button', {
      class: 'cmp-attachment-edit', type: 'button',
      text: x.isSketch ? tp('pieces.edit_sketch') : tp('pieces.annotate'),
      title: x.isSketch ? tp('pieces.edit_sketch_tip') : tp('pieces.annotate_tip'),
      onclick: () => onEditImage(x),
    })
    : null;
  return h('div', { class: 'cmp-attachment', title: x.name }, thumbnail,
    h('span', { class: 'cmp-attachment-name', text: x.name }),
    h('span', { class: 'cmp-attachment-t', text: readableSize(x.file.size) }),
    edit, withdraw);
}

/**
 * @param {HTMLElement} textZone
 * @param {HTMLElement} repoZone
 * @param {(files: File[], paste: boolean) => void} append
 */
function wireComposerDrop(textZone, repoZone, append) {
  textZone.addEventListener('paste', (ev) => {
    const files = [...((ev.clipboardData && ev.clipboardData.files) || [])];
    if (!files.length) return;
    ev.preventDefault();
    append(files, true);
  });
  repoZone.addEventListener('dragover', (ev) => {
    if (![...(ev.dataTransfer ? ev.dataTransfer.types : [])].includes('Files')) return;
    ev.preventDefault();
    repoZone.classList.add('depot');
  });
  repoZone.addEventListener('dragleave', (ev) => {
    // relatedTarget is null when leaving the window.
    if (!repoZone.contains(/** @type {Node | null} */ (ev.relatedTarget))) repoZone.classList.remove('depot');
  });
  repoZone.addEventListener('drop', (ev) => {
    const files = [...((ev.dataTransfer && ev.dataTransfer.files) || [])];
    repoZone.classList.remove('depot');
    if (!files.length) return;
    ev.preventDefault();
    append(files, false);
  });
}

/**
 * @typedef {object} AttachmentsZone
 * @property {HTMLElement} list
 * @property {HTMLInputElement} input
 * @property {HTMLButtonElement} button
 * @property {(textZone: HTMLElement, repoZone: HTMLElement) => void} wire
 * @property {(tid: number | string) => Promise<boolean>} send
 * @property {(files: Iterable<File>, paste: boolean) => void} add
 * @property {(entryOld: PendingFile | null, file: File, name?: string, isSketch?: boolean) => void} replaceOrAdd
 * @property {() => number} count
 */

/**
 * @param {Element} status
 * @param {(() => void) | null} onChange
 * @param {{ pending?: PendingFile[], onEditImage?: (entry: PendingFile) => void }} [opts]
 * @returns {AttachmentsZone}
 */
export function attachmentsZone(status, onChange, opts) {
  // Caller (thread.js) may pass per-thread pending array so rebuilt composers keep drafts.
  const inWaiting = (opts && opts.pending) || [];
  const list = h('div', { class: 'cmp-attachments', hidden: true });
  const input = h('input', { type: 'file', accept: ACCEPT, multiple: true, hidden: true });
  // Label is "Add a file…", not "Attach…", which read like "Join the thread".
  const button = h('button', { class: 'btn cmp-joindre', type: 'button', text: tr('threads.attach'),
    title: tp('pieces.add_help_full', { aide: addHelp() }) });
  button.addEventListener('click', () => input.click());
  /** @type {Display | null} */
  let choice = null;
  const seg = displaySegment((v) => { choice = v; seg.mark(v); }, tp('pieces.in_thread_once'));
  const toggle = h('div', { class: 'cmp-display', title: tp('pieces.disp_once_tip') },
    h('span', { class: 'cmp-affichage-t', text: tp('pieces.in_thread') }), seg.el);
  readPreference();

  const redraw = () => {
    clear(list);
    list.hidden = !inWaiting.length;
    if (!inWaiting.length) choice = null;
    for (const x of inWaiting) {
      list.appendChild(pendingRow(x, opts && opts.onEditImage, () => {
        inWaiting.splice(inWaiting.indexOf(x), 1);
        redraw();
      }));
    }
    if (inWaiting.length && knownPref) {
      seg.mark(choice || knownPref);
      list.appendChild(toggle);
    }
    if (onChange) onChange();
  };

  /** @param {Iterable<File>} files @param {boolean} paste */
  const append = (files, paste) => {
    const refusal = [];
    for (const f of files) {
      const r = refusalBeforeSend(f);
      if (r) { refusal.push(r); continue; }
      inWaiting.push({ file: f, name: paste ? pasteName(f, new Date()) : (f.name || pasteName(f, new Date())) });
    }
    clear(status);
    for (const r of refusal) status.appendChild(h('div', { class: 'error-line', role: 'alert', text: r }));
    redraw();
  };

  /**
   * @param {PendingFile | null} entryOld
   * @param {File} file
   * @param {string} [name]
   */
  const replaceOrAdd = (entryOld, file, name, isSketch = false) => {
    const r = refusalBeforeSend(file);
    if (r) {
      clear(status).appendChild(h('div', { class: 'error-line', role: 'alert', text: r }));
      return;
    }
    const item = { file, name: name || file.name, isSketch };
    const idx = entryOld ? inWaiting.indexOf(entryOld) : -1;
    if (idx >= 0) inWaiting[idx] = item;
    else inWaiting.push(item);
    clear(status);
    redraw();
  };
  input.addEventListener('change', () => { append([...input.files], false); input.value = ''; });

  /** @param {number | string} tid */
  const send = async (tid) => {
    while (inWaiting.length) {
      const x = inWaiting[0];
      clear(status).appendChild(h('div', { class: 'faint', text: tp('pieces.uploading', { nom: x.name }) }));
      try {
        await sendFile(depositPath(tid, x.name, knownPref ? choice || knownPref : null), x.file);
      } catch (e) {
        clear(status).appendChild(errorBox(e));
        redraw();
        return false;
      }
      inWaiting.shift();
      redraw();
    }
    clear(status);
    return true;
  };

  // Redraw immediately when a rebuilt composer mounts with already-pending files.
  redraw();
  /** @param {HTMLElement} textZone @param {HTMLElement} repoZone */
  const wire = (textZone, repoZone) => wireComposerDrop(textZone, repoZone, append);
  return { list, input, button, wire, send, add: append, replaceOrAdd,
    count: () => inWaiting.length };
}

/** @param {DragEvent} ev */
export const filesAttach = (ev) =>
  [...((ev.dataTransfer && ev.dataTransfer.types) || [])].includes('Files');

// Neutralize accidental file drops at window level; drop zones call preventDefault first.
export function forbidOpeningFile() {
  const guard = (/** @type {DragEvent} */ ev) => { if (filesAttach(ev)) ev.preventDefault(); };
  window.addEventListener('dragover', guard);
  window.addEventListener('drop', guard);
}

/**
 * @template C
 * @param {{
 *   host?: Document | HTMLElement,
 *   veil: HTMLElement,
 *   accept?: ((ev: DragEvent) => C) | null,
 *   describe?: ((context: NonNullable<C> | true) => void) | null,
 *   deposit: (context: NonNullable<C> | true, files: File[]) => void,
 * }} options
 */
export function wireRepo({ host = document, veil, accept, describe, deposit }) {
  let shows = false;
  const onEscape = (/** @type {Event} */ ev) => { if (/** @type {KeyboardEvent} */ (ev).key === 'Escape') hide(); };
  function show() {
    if (shows) return;
    shows = true;
    // Mount detached veil on first hover.
    if (!veil.isConnected && document.body) document.body.appendChild(veil);
    veil.hidden = false;
    document.addEventListener('keydown', onEscape, true);
  }
  function hide() {
    if (!shows) return;
    shows = false;
    veil.hidden = true;
    document.removeEventListener('keydown', onEscape, true);
  }
  /** @type {HTMLElement} */
  const zone = /** @type {HTMLElement} */ (host);
  zone.addEventListener('dragover', (ev) => {
    if (!filesAttach(ev)) return;
    const ctx = accept ? accept(ev) : true;
    if (!ctx) { hide(); return; }
    ev.preventDefault();
    if (ev.dataTransfer) ev.dataTransfer.dropEffect = 'copy';
    if (describe) describe(ctx);
    show();
  });
  zone.addEventListener('dragleave', (ev) => {
    if (!host.contains(/** @type {Node|null} */ (ev.relatedTarget))) hide();
  });
  zone.addEventListener('drop', (ev) => {
    hide();
    if (ev.defaultPrevented) return; // Already handled by an inner drop zone (e.g. composer).
    const files = [...((ev.dataTransfer && ev.dataTransfer.files) || [])];
    if (!files.length) return;
    const ctx = accept ? accept(ev) : true;
    if (!ctx) return;
    ev.preventDefault();
    deposit(ctx, files);
  });
  // Drag started inside page and cancelled or dropped outside.
  zone.addEventListener('dragend', hide);
}
