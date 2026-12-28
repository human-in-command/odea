// Leaf module: never imports attachments.ts, attachments-cards.ts, or attachments-composer.ts.

import { tp } from '../i18n/i18n-pure.ts';
import { api, clear, errorBox, h, readFile, svgIcon } from '../core/core.ts';
import { openImage } from '../viewer/viewer.ts';
import { wireMarkdownReader, openReaderAttachment } from '../readers/readers.ts';
import { previewPath, tokenPath, attachmentPath, thumbnailPath, isMarkdown,
  readableSize } from './attachments-pure.ts';
import type { Attachment, Id, Preview } from './attachments-pure.ts';
import type { ViewerImage } from '../viewer/viewer-pure.ts';
import type { Reply, Routes } from '../../../tests/front/types/api.generated.js';

export type MarkdownRenderer = (markdown: string) => Node[];

const NS = 'http://www.w3.org/2000/svg';
const TRACES: Record<string, string[]> = {
  archive: ['M4 1.5h5.5l3 3v10h-8.5z', 'M7.5 2v1.2', 'M8.5 3.2v1.2', 'M7.5 4.4v1.2',
    'M8.5 5.6v1.2', 'M7 7.5h2v2.5h-2z'],
  fichier: ['M4 1.5h5.5l3 3v10h-8.5z', 'M9.5 1.5v3h3'],
  texte: ['M4 1.5h5.5l3 3v10h-8.5z', 'M9.5 1.5v3h3', 'M6 8h4.5', 'M6 10.5h4.5'],
  blocs: ['M3.5 2.5h9v4h-9z', 'M3.5 9.5h9v4h-9z'],
  image: ['M2 3h12v10h-12z', 'M2 11l3.5-3.5 3 3 2-2 3.5 3.5', 'M10.5 6.2h.01'],
  pdf: ['M4 1.5h5.5l3 3v10h-8.5z', 'M9.5 1.5v3h3', 'M6 11.5c1-1.5 2-3.5 2-5 0 2 1 3.5 2.5 4.5'],
  agrandir: ['M9.5 2h4.5v4.5', 'M14 2l-5.5 5.5', 'M6.5 14h-4.5v-4.5', 'M2 14l5.5-5.5'],
  dossier: ['M1.5 3.5h4.5l1.5 1.5h7v8h-13z'],
  ouvrir: ['M9 2.5h4.5v4.5', 'M13.5 2.5l-5.5 5.5', 'M12 9.5v4h-9.5v-9.5h4'],
  telecharger: ['M8 2.5v8', 'M4.8 7.3l3.2 3.2 3.2-3.2', 'M2.5 13.5h11'],
  video: ['M2 3.5h12v9H2z', 'M6.5 6.1l3.4 1.9-3.4 1.9z'],
  lecture: ['M6 3.8l5.8 4.2L6 12.2z'],
  audio: ['M2.5 6.5h2L8 3.8v8.4L4.5 9.5h-2z', 'M10.6 5.7a3.2 3.2 0 0 1 0 4.6',
    'M12.6 3.7a6 6 0 0 1 0 8.6'],
  epingle: ['M10.2 1.6 14.4 5.8 12.9 6.4 10.6 8.7 10.9 11.6 9.9 12.6 7 9.7 3.1 13.6 2.4 12.9 6.3 9 3.4 6.1 4.4 5.1 7.3 5.4 9.6 3.1Z'],
};

/** Line icon. */
export function icon(kind: string, size: number | string) {
  return svgIcon(TRACES[kind], { viewBox: '0 0 16 16', size, className: 'ic-attachment ic-' + kind, strokeWidth: 1.2 });
}

export function pinIcon(full: boolean, size = 13) {
  const svg = document.createElementNS(NS, 'svg');
  for (const [k, v] of [['viewBox', '0 0 16 16'], ['width', String(size)], ['height', String(size)],
    ['aria-hidden', 'true'], ['class', 'ic-mark ic-epingle']]) svg.setAttribute(k, v);
  const p = document.createElementNS(NS, 'path');
  for (const [k, v] of [['d', TRACES.epingle[0]], ['fill', full ? 'currentColor' : 'none'],
    ['stroke', 'currentColor'], ['stroke-width', '1.3'],
    ['stroke-linejoin', 'round'], ['stroke-linecap', 'round']]) p.setAttribute(k, v);
  svg.appendChild(p);
  return svg;
}

// Cached in memory per attachment so thread redraws do not re-fetch bytes.
const previews: Map<string, Promise<string>> = new Map();
const read: Map<string, Promise<Preview | null>> = new Map();
const thumbnails: Map<string, Promise<string>> = new Map();

export function readDataUrl(blob: Blob): Promise<string> {
  return new Promise((ok, ko) => {
    const r = new FileReader();
    // readAsDataURL always yields a string; DOM typing also covers ArrayBuffer.
    r.onload = () => ok(r.result as string);
    r.onerror = () => ko(r.error);
    r.readAsDataURL(blob);
  });
}

export function preview(tid: Id, id: Id) {
  const key = `${tid}/${id}`;
  let p = previews.get(key);
  if (!p) {
    p = readFile(attachmentPath(tid, id)).then(readDataUrl);
    previews.set(key, p);
    p.catch(() => previews.delete(key)); // Retry on failure.
  }
  return p;
}

export async function download(tid: Id, attachment: Pick<Attachment, 'id' | 'name'>, status: Element): Promise<void> {
  try {
    const blob = await readFile(attachmentPath(tid, attachment.id));
    const url = URL.createObjectURL(blob);
    const a = h('a', { href: url, download: attachment.name });
    document.body.appendChild(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(url), 10000);
  } catch (e) {
    clear(status).appendChild(errorBox(e));
  }
}

export function enlargeImage(tid: Id, p: ViewerImage, opts?: Record<string, unknown>): void {
  openImage(tid, p, preview, opts);
}

export function imageFrame(tid: Id, p: Attachment, { viewer, size }: { viewer?: () => Record<string, unknown>; size?: string } = {}) {
  const img = h('img', { class: 'piece-img', alt: p.name, title: tp('pieces.enlarge') });
  const frame = h('button', { class: 'attachment-frame', type: 'button',
    'aria-label': tp('pieces.enlarge_aria', { nom: p.name }) }, img);
  frame.addEventListener('click', () => enlargeImage(tid, p, viewer ? viewer() : undefined));
  // Prefer thumbnail; fall back to full image if missing or on older server.
  (size ? thumbnail(tid, p.id, size).catch(() => preview(tid, p.id)) : preview(tid, p.id))
    .then((url) => { img.src = url; })
    .catch((e) => { frame.replaceWith(h('div', { class: 'piece-manque' }, errorBox(e))); });
  return frame;
}

export function readPreview(tid: Id, id: Id) {
  const key = `${tid}/${id}`;
  let p = read.get(key);
  if (!p) {
    const previewRoute = previewPath(tid, id);
    const reply = api('GET', previewRoute) as Promise<Reply<'GET /api/v3/threads/{thread_id}/attachments/{attachment_id}/preview' & keyof Routes>>;
    p = reply.catch((e) => {
      // Retry only on network failure (no HTTP status), not 403/404.
      if (!e || !e.status) read.delete(key);
      return null;
    });
    read.set(key, p);
  }
  return p;
}

export function thumbnail(tid: Id, id: Id, size: string, page = 1) {
  const key = `${tid}/${id}/${size}/${page}`;
  let p = thumbnails.get(key);
  if (!p) {
    p = readFile(thumbnailPath(tid, id, size, page)).then(readDataUrl);
    thumbnails.set(key, p);
    p.catch(() => thumbnails.delete(key));
  }
  return p;
}

export function readPdf(tid: Id, p: Attachment, pages?: number, since = 1, { download: dl }: { download?: () => void } = {}): void {
  void pages; void since;
  openReaderAttachment(tid, p, { telecharger: dl ? () => dl() : () => download(tid, p, h('div')) });
}

// Lock aspect-ratio from loaded media so thumbnail and player share geometry without jump.
function ratioOf(content: { naturalWidth?: number; naturalHeight?: number; videoWidth?: number; videoHeight?: number }) {
  const w = content.naturalWidth || content.videoWidth || 0;
  const hgt = content.naturalHeight || content.videoHeight || 0;
  return w > 0 && hgt > 0 ? w / hgt : null;
}

// Signed URL token because <video> cannot send X-Odea-Interface; inline avoids viewer gesture conflicts.
export function videoReader(tid: Id, p: Pick<Attachment, 'id' | 'name'>, { play = false } = {}) {
  const video = h('video', { class: 'pfc-video-el pfc-box-video', controls: true,
    preload: 'metadata', playsinline: true, 'aria-label': tp('pieces.video_aria', { nom: p.name }) });
  video.addEventListener('loadedmetadata', () => {
    const r = ratioOf(video);
    if (r) video.style.aspectRatio = String(r);
  });
  const pendingWait = h('p', { class: 'pfc-video-waiting faint', role: 'status',
    text: tp('pieces.video_loading') });
  const tokenRoute = tokenPath(tid, p.id);
  const reply = api('GET', tokenRoute) as Promise<Reply<'GET /api/v3/threads/{thread_id}/attachments/{attachment_id}/token' & keyof Routes>>;
  reply.then((r) => {
    if (!r || !r.token) {
      pendingWait.replaceWith(errorBox(new Error(tp('pieces.no_stream_token'))));
      return;
    }
    pendingWait.remove();
    video.src = `${attachmentPath(tid, p.id)}?token=${encodeURIComponent(r.token)}`;
    // Explicit thumbnail click starts play; catch browser autoplay refusal.
    if (play) video.play().catch(() => {});
  }, (e) => pendingWait.replaceWith(errorBox(e)));
  return h('div', { class: 'pfc-video' }, video, pendingWait);
}

// Pause detached media so playback does not continue after DOM removal.
function cutLeVideo(hostName: Element): void {
  hostName.querySelectorAll('video').forEach((v) => v.pause());
}

// Signed URL token because <audio> cannot send X-Odea-Interface; browser uses Range requests.
export function audioReader(tid: Id, p: Pick<Attachment, 'id' | 'name'>) {
  const audio = h('audio', { class: 'pfc-audio-el', controls: true, preload: 'metadata',
    'aria-label': tp('pieces.audio_aria', { nom: p.name }) });
  const pendingWait = h('p', { class: 'pfc-audio-waiting faint', role: 'status',
    text: tp('pieces.audio_loading') });
  const tokenRoute = tokenPath(tid, p.id);
  const reply = api('GET', tokenRoute) as Promise<Reply<'GET /api/v3/threads/{thread_id}/attachments/{attachment_id}/token' & keyof Routes>>;
  reply.then((r) => {
    if (!r || !r.token) {
      pendingWait.replaceWith(errorBox(new Error(tp('pieces.no_stream_token'))));
      return;
    }
    pendingWait.remove();
    audio.src = `${attachmentPath(tid, p.id)}?token=${encodeURIComponent(r.token)}`;
  }, (e) => pendingWait.replaceWith(errorBox(e)));
  return h('div', { class: 'pfc-audio' }, audio, pendingWait);
}

/** Stop audio. */
function cutLeAudio(hostName: Element): void {
  hostName.querySelectorAll('audio').forEach((a) => a.pause());
}

export function cutLesMedia(hostName: Element): void {
  cutLeVideo(hostName);
  cutLeAudio(hostName);
}

// Cap inline text at 1 MB (attachments can reach 100 MB); larger files download.
export const TEXT_MAX = 1024 * 1024;

// Injected by messages.ts to avoid cyclic import; var avoids TDZ if evaluated mid-cycle.
var renderMarkdown: MarkdownRenderer | null | undefined = null;

export function wireMarkdown(fn: MarkdownRenderer | null | undefined): void {
  renderMarkdown = typeof fn === 'function' ? fn : null;
  wireMarkdownReader(renderMarkdown);
}

// Rendered via DOM/textContent (never raw HTML); name picks Markdown vs escaped pre.
export async function textReader(tid: Id, p: Pick<Attachment, 'id' | 'name' | 'size'>) {
  const hostName = h('div', { class: 'pfc-text' });
  const pendingWait = h('p', { class: 'pfc-text-waiting faint', role: 'status',
    text: tp('pieces.text_loading') });
  hostName.append(pendingWait);
  let blob: Blob;
  try {
    blob = await readFile(attachmentPath(tid, p.id));
  } catch (e) {
    pendingWait.replaceWith(errorBox(e));
    return hostName;
  }
  const integer = await blob.text();
  const shows = integer.slice(0, TEXT_MAX);
  clear(hostName);
  if (isMarkdown(p.name) && renderMarkdown) {
    hostName.append(...renderMarkdown(shows));
  } else {
    hostName.appendChild(h('pre', { class: 'pfc-text-pre' },
      h('code', { text: shows.endsWith('\n') ? shows.slice(0, -1) : shows })));
  }
  if (integer.length > TEXT_MAX) {
    hostName.appendChild(h('p', { class: 'pfc-trunc', role: 'note',
      text: tp('pieces.text_truncated', { montre: readableSize(TEXT_MAX), total: readableSize(p.size || integer.length) }) }));
  }
  return hostName;
}

// Prefer server frame; fall back to video #t=0.1 if thumbnail missing.
async function paintThumbnail(tid: Id, p: Pick<Attachment, 'id'>, background: Element, box: HTMLElement): Promise<void> {
  const putDown = (content: Parameters<typeof ratioOf>[0]) => {
    const r = ratioOf(content);
    if (r) box.style.aspectRatio = String(r);
  };
  try {
    const img = h('img', { class: 'pfc-thumb-img', alt: '' });
    img.addEventListener('load', () => putDown(img));
    img.src = await thumbnail(tid, p.id, 'm');
    background.replaceWith(img);
    return;
  } catch (e) { /* no server thumbnail: fall back to video first frame */ }
  try {
    const tokenRoute = tokenPath(tid, p.id);
    const r = await (api('GET', tokenRoute) as Promise<Reply<'GET /api/v3/threads/{thread_id}/attachments/{attachment_id}/token' & keyof Routes>>);
    if (!r || !r.token) return;
    const v = h('video', { class: 'pfc-thumb-img', muted: true, preload: 'metadata',
      playsinline: true, tabindex: '-1', 'aria-hidden': 'true',
      src: `${attachmentPath(tid, p.id)}?token=${encodeURIComponent(r.token)}#t=0.1` });
    v.addEventListener('loadedmetadata', () => putDown(v));
    background.replaceWith(v);
  } catch (e2) { /* play button frame suffices */ }
}

export function zoneVideo(tid: Id, p: Pick<Attachment, 'id' | 'name'>) {
  const zone = h('div', { class: 'pfc-zone-video' });
  const thumbnail = () => {
    const background = h('span', { class: 'pfc-thumb-background', 'aria-hidden': 'true' });
    const b = h('button', { class: 'pfc-thumb pfc-box-video', type: 'button',
      'aria-label': tp('pieces.play_video_aria', { nom: p.name }), title: tp('pieces.play_video') },
    background, h('span', { class: 'pfc-reading', 'aria-hidden': 'true' }, icon('lecture', '22')));
    paintThumbnail(tid, p, background, b);
    b.addEventListener('click', (ev: Event) => {
      ev.stopPropagation();
      const reader = videoReader(tid, p, { play: true });
      const close = h('button', { class: 'btn small', type: 'button', text: tp('pieces.close_player'),
        title: tp('pieces.stop_close_video') });
      close.addEventListener('click', (ev2: Event) => {
        ev2.stopPropagation();
        cutLeVideo(reader);
        clear(zone).appendChild(thumbnail());
      });
      clear(zone).append(reader, close);
    });
    return b;
  };
  zone.appendChild(thumbnail());
  return zone;
}
