/*
 * Odea v2 — the user's interface, attachments-composer.js:
 * default attachment display preference ("Inline" / "Large" in the ⋯ menu and composer),
 * thread composer pending attachment queue/upload (`attachmentsZone`), and page-level
 * drag-and-drop overlay (`filesAttach`, `forbidOpeningFile`, `wireRepo`).
 *
 * Imports `attachments-media.js`; never imports `attachments.js` or `attachments-cards.js`.
 */

import { tp } from '../i18n/i18n-pure.js';
import { api, clear, sendFile, errorBox, h } from '../core/core.js';
import { t as tr } from '../i18n/i18n.js';
import { ACCEPT, addHelp, depositPath, fileKind, readDisplay, pasteName,
  refusalBeforeSend, readableSize } from './attachments-pure.js';
import { icon, readDataUrl } from './attachments-media.js';

// -- the human's default display (server v67) ----------------------------------------------

/** @typedef {import('../../../tests/front/types/api.js').PendingFile} PendingFile */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3MessageDisplay} Display */
/** @template {keyof import('../../../tests/front/types/api.generated.js').Routes} R @typedef {import('../../../tests/front/types/api.generated.js').Reply<R>} Reply */

const DISPLAY_PATH = '/api/v3/ui/me/display';
const DISPLAY_CHOICE = [['inline', 'pieces.disp_inline'], ['large', 'pieces.disp_large']];
/** @type {Promise<Display | null> | null} the read */
let preference = null;
/** @type {Display | null} its value once come; null: server without v67 (or not read yet) */
let knownPref = null;
/** @type {Set<(value: Display | null) => void>} the group of the ⋯ menu */
const subscribers = new Set();

/** @param {Display | null} v */
function setPreference(v) {
  knownPref = v;
  for (const f of subscribers) f(v);
}

/**
 * The human's preference, read once; null if the server does not know it (404 of a server
 * without v67). A missing network or a session not yet open (401) will be retried.
 */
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
 * An "Inline / Large" segment: `choose(v)` on click, left and right arrows for the
 * neighbor; `menu`: its buttons are entries of the ⋯ menu. Returns `{ el, mark(v) }`.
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
    const b = /** @type {HTMLElement | null} the selector matches the buttons above */ (ev.target.closest('[data-affichage]'));
    if (!b) return;
    ev.stopPropagation();
    choose(/** @type {Display} set from DISPLAY_CHOICE */ (b.dataset.affichage));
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

/**
 * The "Attachments in the thread" group of the ⋯ menu, under Appearance: "Inline" or
 * "Large", the default of the attachments the human sends. Hidden while the server does not
 * answer (and for good without v67). The choice leaves right away; a refusal restores the
 * old one.
 */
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
  // Set before the session opens: the read is retried at navigation.
  addEventListener('odea:navigation', () => { if (g.hidden) readPreference(); });
  readPreference();
  return g;
}

// -- in a thread's composer ----------------------------------------------------------------

/**
 * The row of one waiting file: thumbnail or kind, name, size, "annotate" for an image when
 * the composer can, and remove.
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
 * Paste (text area) and drag and drop (the whole composer).
 * @param {HTMLElement} textZone
 * @param {HTMLElement} repoZone
 * @param {(files: File[], paste: boolean) => void} append
 */
function wireComposerDrop(textZone, repoZone, append) {
  textZone.addEventListener('paste', (ev) => {
    const files = [...((ev.clipboardData && ev.clipboardData.files) || [])];
    if (!files.length) return; // text: the ordinary paste
    ev.preventDefault();
    append(files, true);
  });
  repoZone.addEventListener('dragover', (ev) => {
    if (![...(ev.dataTransfer ? ev.dataTransfer.types : [])].includes('Files')) return;
    ev.preventDefault();
    repoZone.classList.add('depot');
  });
  repoZone.addEventListener('dragleave', (ev) => {
    // `relatedTarget` of a drag event is the node entered, or null outside the window.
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
 * What `attachmentsZone` hands its composer.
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
 * The pending attachments of a composer: an "Attach" button (native selector: on mobile,
 * photo, camera or files), pasting a capture into the text area, dropping a file dragged
 * onto the composer. Each attachment shows (thumbnail or PDF, name, size) and can be removed
 * before sending. `send(tid)` deposits them one by one, in order; at the first refusal,
 * it stops and keeps those not sent.
 * @param {Element} status where the refusals and the progress show
 * @param {(() => void) | null} onChange
 * @param {{ pending?: PendingFile[], onEditImage?: (entry: PendingFile) => void }} [opts]
 * @returns {AttachmentsZone}
 */
export function attachmentsZone(status, onChange, opts) {
  // The waiting list comes from the caller (thread.js: one per thread, kept for the life of
  // the page), so that a rebuilt composer finds it; a zone without one keeps its own.
  const inWaiting = (opts && opts.pending) || [];
  const list = h('div', { class: 'cmp-attachments', hidden: true });
  const input = h('input', { type: 'file', accept: ACCEPT, multiple: true, hidden: true });
  // "Add a file…", no longer "Attach…", which read like "Join the thread" on the same page.
  const button = h('button', { class: 'btn cmp-joindre', type: 'button', text: tr('threads.attach'),
    title: tp('pieces.add_help_full', { aide: addHelp() }) });
  button.addEventListener('click', () => input.click());
  // The display of this send, taken from the human's default; shown with the pending files,
  // if the server knows it (v67).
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

  // A list that arrives already filled (a composer rebuilt on a thread with pending
  // attachments) shows right away, like after a paste.
  redraw();
  /** @param {HTMLElement} textZone @param {HTMLElement} repoZone */
  const wire = (textZone, repoZone) => wireComposerDrop(textZone, repoZone, append);
  return { list, input, button, wire, send, add: append, replaceOrAdd,
    count: () => inWaiting.length };
}

// -- the enlarged drop zone ----------------------------------------------------------------

/**
 * Does the drag carry files? Dragging text or an element of the page is not a drop, it stays
 * free.
 * @param {DragEvent} ev
 */
export const filesAttach = (ev) =>
  [...((ev.dataTransfer && ev.dataTransfer.types) || [])].includes('Files');

/**
 * Nowhere in the application does a file dropped by mistake open the browser on it: dragover
 * and drop neutralized at window level, once at startup (app.js). Drop zones take the
 * gesture before it and warn, to say their effect; the rest is silent.
 */
export function forbidOpeningFile() {
  const guard = (/** @type {DragEvent} */ ev) => { if (filesAttach(ev)) ev.preventDefault(); };
  window.addEventListener('dragover', guard);
  window.addEventListener('drop', guard);
}

/**
 * Wires an enlarged drop zone (on the model of the block column of a document): `host`
 * (document for a whole page) receives dragover / dragleave / drop; the overlay shows when
 * hovering with a file, disappears on leaving the host or the window, on drop, on Escape or
 * when the drag is cancelled (dragend). `accept()` returns the drop context or null (right
 * to write, sheet under a layer…); `describe(ctx)` dresses the overlay when it shows;
 * `deposit(ctx, files)` takes the dropped files. A drop already taken below (a thread
 * composer, the block column) does not count: `defaultPrevented` says it.
 * @template C the drop context, `true` without `accept`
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
    // a detached overlay (set at module load, outside the page) mounts here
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
  /** @type {HTMLElement} a Document dispatches the same drag events as an element */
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
    if (ev.defaultPrevented) return; // taken below: the thread composer got it
    const files = [...((ev.dataTransfer && ev.dataTransfer.files) || [])];
    if (!files.length) return;
    const ctx = accept ? accept(ev) : true;
    if (!ctx) return;
    ev.preventDefault();
    deposit(ctx, files);
  });
  // a drag started from the page, cancelled (Escape) or dropped nowhere
  zone.addEventListener('dragend', hide);
}
