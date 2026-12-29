// Never imports attachments.ts or attachments-cards.ts (cycle guard).

import { tp } from '../i18n/i18n-pure.ts';
import { api, clear, sendFile, errorBox, h } from '../core/core.ts';
import { t as tr } from '../i18n/i18n.ts';
import { ACCEPT, addHelp, depositPath, fileKind, readDisplay, pasteName,
  refusalBeforeSend, readableSize } from './attachments-pure.ts';
import { icon, readDataUrl } from './attachments-media.ts';
import type { PendingFile as GenericPendingFile } from './attachments-types-pure.ts';
import type { Apiv3MessageDisplay, Reply, Routes } from '../../../tests/front/types/api.generated.js';

export type PendingFile = GenericPendingFile<File>;

export type Display = Apiv3MessageDisplay;

const DISPLAY_PATH = '/api/v3/ui/me/display';
const DISPLAY_CHOICE = [['inline', 'pieces.disp_inline'], ['large', 'pieces.disp_large']];
let preference: Promise<Display | null> | null = null;
let knownPref: Display | null = null;
const subscribers: Set<(value: Display | null) => void> = new Set();

function setPreference(v: Display | null): void {
  knownPref = v;
  for (const f of subscribers) f(v);
}

// Retry on network error or 401 before session opens; 404 (older server) stays cached.
export function readPreference() {
  if (!preference) {
    const reply = api('GET', DISPLAY_PATH) as Promise<Reply<'GET /api/v3/ui/me/display' & keyof Routes>>;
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

function displaySegment(choose: (value: Display) => void, tagLabel: string, menu?: boolean) {
  const el = h('div', { class: 'seg', role: menu ? 'group' : 'radiogroup', 'aria-label': tagLabel },
    ...DISPLAY_CHOICE.map(([v, key]) => h('button', { type: 'button', role: menu ? 'menuitemradio' : 'radio', dataset: { affichage: v }, text: tp(key) })));
  const btns = [...el.querySelectorAll('[data-affichage]')] as HTMLElement[];
  const mark = (v: string) => {
    for (const b of btns) {
      b.classList.toggle('on', b.dataset.affichage === v);
      b.setAttribute('aria-checked', String(b.dataset.affichage === v));
    }
  };
  el.addEventListener('click', (ev: Event) => {
    const b = (ev.target as Element).closest('[data-affichage]') as HTMLElement | null;
    if (!b) return;
    ev.stopPropagation();
    choose(b.dataset.affichage as Display);
  });
  el.addEventListener('keydown', (ev: KeyboardEvent) => {
    if (ev.key !== 'ArrowLeft' && ev.key !== 'ArrowRight') return;
    const i = btns.indexOf(document.activeElement as HTMLElement);
    if (i < 0) return;
    ev.preventDefault();
    ev.stopPropagation();
    const j = (i + 1) % btns.length;
    choose(btns[j].dataset.affichage as Display);
    btns[j].focus();
  });
  const updateLabels = (label: string) => {
    el.setAttribute('aria-label', label);
    for (const [v, key] of DISPLAY_CHOICE) {
      const b = btns.find((btn) => btn.dataset.affichage === v);
      if (b) b.textContent = tp(key);
    }
  };
  return { el, mark, updateLabels };
}

export function displayGroup() {
  const seg = displaySegment(async (v) => {
    const before = knownPref;
    if (!before || v === before) return;
    seg.mark(v);
    try {
      const reply = await (api('PUT', DISPLAY_PATH, { display: v }) as Promise<Reply<'PUT /api/v3/ui/me/display' & keyof Routes>>);
      setPreference(readDisplay(reply) || v);
      preference = Promise.resolve(knownPref);
    } catch (e) {
      setPreference(before);
    }
  }, tp('pieces.disp_label'), true);
  const titleEl = h('span', { class: 'menu-theme-t', text: tp('pieces.disp_label') });
  const g = h('div', { class: 'menu-theme menu-affichage', role: 'group', 'aria-label': tp('pieces.disp_label'), hidden: true,
    title: tp('pieces.disp_tip') },
  titleEl, seg.el);
  const updateLabels = () => {
    const label = tp('pieces.disp_label');
    g.setAttribute('aria-label', label);
    g.title = tp('pieces.disp_tip');
    titleEl.textContent = label;
    seg.updateLabels(label);
  };
  subscribers.add((v) => {
    if (v) seg.mark(v);
    g.hidden = !v;
  });
  if (typeof addEventListener === 'function') {
    addEventListener('odea:lang', updateLabels);
    // Retry once navigation occurs if preference was read before session opened.
    addEventListener('odea:navigation', () => { if (g.hidden) readPreference(); });
  }
  readPreference();
  return g;
}

function pendingRow(x: PendingFile, onEditImage: ((entry: PendingFile) => void) | undefined, onWithdraw: () => void) {
  const withdraw = h('button', { class: 'cmp-attachment-x', type: 'button', text: '×',
    'aria-label': tp('pieces.remove_aria', { nom: x.name }), title: tp('pieces.remove') });
  withdraw.addEventListener('click', onWithdraw);
  const kind = fileKind(x.file);
  const thumbnail = kind === 'image' ? h('img', { class: 'cmp-attachment-img', alt: '' })
    : kind === 'pdf' ? h('span', { class: 'cmp-attachment-ic', text: 'PDF' })
      : h('span', { class: 'cmp-attachment-ic', title: kind === 'archive' ? tp('pieces.kind_zip') : kind === 'video' ? tp('pieces.kind_video') : kind === 'audio' ? tp('pieces.kind_audio') : kind === 'texte' ? tp('pieces.kind_text') : tp('pieces.kind_file') },
        icon(kind, '20'));
  if (thumbnail.tagName === 'IMG') readDataUrl(x.file).then((u) => { (thumbnail as HTMLImageElement).src = u; }, () => {});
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

function wireComposerDrop(textZone: HTMLElement, repoZone: HTMLElement, append: (files: File[], paste: boolean) => void): void {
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
    if (!repoZone.contains(ev.relatedTarget as Node | null)) repoZone.classList.remove('depot');
  });
  repoZone.addEventListener('drop', (ev) => {
    const files = [...((ev.dataTransfer && ev.dataTransfer.files) || [])];
    repoZone.classList.remove('depot');
    if (!files.length) return;
    ev.preventDefault();
    append(files, false);
  });
}

export type AttachmentsZone = {
  list: HTMLElement;
  input: HTMLInputElement;
  button: HTMLButtonElement;
  wire: (textZone: HTMLElement, repoZone: HTMLElement) => void;
  send: (tid: number | string) => Promise<boolean>;
  add: (files: Iterable<File>, paste: boolean) => void;
  replaceOrAdd: (entryOld: PendingFile | null, file: File, name?: string, isSketch?: boolean) => void;
  count: () => number;
};

export function attachmentsZone(
  status: Element,
  onChange: (() => void) | null,
  opts?: { pending?: PendingFile[]; onEditImage?: (entry: PendingFile) => void },
): AttachmentsZone {
  // Caller (thread.ts) may pass per-thread pending array so rebuilt composers keep drafts.
  const inWaiting = (opts && opts.pending) || [];
  const list = h('div', { class: 'cmp-attachments', hidden: true });
  const input = h('input', { type: 'file', accept: ACCEPT, multiple: true, hidden: true });
  // Label is "Add a file…", not "Attach…", which read like "Join the thread".
  const button = h('button', { class: 'btn cmp-joindre', type: 'button', text: tr('threads.attach'),
    title: tp('pieces.add_help_full', { aide: addHelp() }) });
  button.addEventListener('click', () => input.click());
  let choice: Display | null = null;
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

  const append = (files: Iterable<File>, paste: boolean) => {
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

  const replaceOrAdd = (entryOld: PendingFile | null, file: File, name?: string, isSketch = false) => {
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
  input.addEventListener('change', () => { append([...input.files!], false); input.value = ''; });

  const send = async (tid: number | string) => {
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
  const wire = (textZone: HTMLElement, repoZone: HTMLElement) => wireComposerDrop(textZone, repoZone, append);
  return { list, input, button, wire, send, add: append, replaceOrAdd,
    count: () => inWaiting.length };
}

export const filesAttach = (ev: DragEvent) =>
  [...((ev.dataTransfer && ev.dataTransfer.types) || [])].includes('Files');

// Neutralize accidental file drops at window level; drop zones call preventDefault first.
export function forbidOpeningFile(): void {
  const guard = (ev: DragEvent) => { if (filesAttach(ev)) ev.preventDefault(); };
  window.addEventListener('dragover', guard);
  window.addEventListener('drop', guard);
}

export function wireRepo<C>({ host = document, veil, accept, describe, deposit }: {
  host?: Document | HTMLElement;
  veil: HTMLElement;
  accept?: ((ev: DragEvent) => C) | null;
  describe?: ((context: NonNullable<C> | true) => void) | null;
  deposit: (context: NonNullable<C> | true, files: File[]) => void;
}) {
  let shows = false;
  const onEscape = (ev: Event) => { if ((ev as KeyboardEvent).key === 'Escape') hide(); };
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
  const zone = host as HTMLElement;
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
    if (!host.contains(ev.relatedTarget as Node | null)) hide();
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
