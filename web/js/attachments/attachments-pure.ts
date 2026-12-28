import { tn, tp } from '../i18n/i18n-pure.ts';
import { formatSize, instanceParts } from '../core/formats-pure.ts';
import { LIMITS } from '../core/limits-pure.ts';
import { GENERIC, TYPES } from './attachments-types-pure.ts';
import type { Attachment } from './attachments-types-pure.ts';
import type {
  ContentAttachmentPreviewImageResponse,
  ContentAttachmentPreviewPDFResponse,
  ContentAttachmentPreviewVideoResponse,
  ContentAttachmentPreviewZip,
  ContentAttachmentPreviewZipEntry,
  ContentAttachmentPreviewZipResponse,
} from '../../../tests/front/types/api.generated.js';

export type { Attachment };
export type Id = number | string;
export type LocalFile = { name?: string; type?: string; size?: number } | null | undefined;
export type Preview = Partial<ContentAttachmentPreviewImageResponse>
  & Partial<ContentAttachmentPreviewPDFResponse>
  & Partial<ContentAttachmentPreviewZipResponse>
  & Partial<ContentAttachmentPreviewVideoResponse>;
export type Zip = ContentAttachmentPreviewZip;
export type ZipEntry = ContentAttachmentPreviewZipEntry;
export type TreeFile = { name: string; size: number; encrypted: boolean; suspect: boolean };
export type TreeGroup = { name: string; files: TreeFile[] };

// Office files are ZIP archives; attached as archive under their own name.
const OFFICE = ['docx', 'docm', 'dotx', 'dotm', 'xlsx', 'xlsm', 'xlsb', 'xltx', 'xltm', 'pptx', 'pptm',
  'potx', 'potm', 'ppsx', 'ppsm', 'odt', 'ods', 'odp', 'odg'];
// Browser MIME is advisory; server decides type from content.
const ZIP_ADVERTISED = new Set(['application/zip', 'application/x-zip-compressed',
  'application/x-zip']);
const OFFICE_ADVERTISED = /^application\/vnd\.(openxmlformats-officedocument\.|oasis\.opendocument\.|ms-(word|excel|powerpoint)\.[a-z.]*macroenabled\.)/i;
function advertisedArchive(type: string) { return ZIP_ADVERTISED.has(type) || OFFICE_ADVERTISED.test(type); }
export const ACCEPT = '';
// Server attachment max size (100 MB).
export const SIZE_MAX = LIMITS.attachmentMaxBytes;
const SHORT_KEY: Record<string, string | undefined> = {
  'application/zip': 'pieces.type_zip',
  'video/mp4': 'pieces.type_mp4', 'video/webm': 'pieces.type_webm',
  'audio/mpeg': 'pieces.type_mp3', 'audio/wav': 'pieces.type_wav', 'audio/mp4': 'pieces.type_m4a',
  'audio/ogg': 'pieces.type_ogg', 'audio/flac': 'pieces.type_flac',
  'text/plain': 'pieces.type_text', [GENERIC]: 'pieces.type_file',
};
const SHORT: Record<string, string | undefined> = { 'image/png': 'PNG', 'image/jpeg': 'JPEG', 'image/gif': 'GIF',
  'image/webp': 'WebP', 'application/pdf': 'PDF' };

/** Short label. */
export function brief(type: string) {
  const key = SHORT_KEY[type];
  if (key) return tp(key);
  return SHORT[type] || type;
}

// QuickTime qt is MP4; .mkv is not recognized by the server.
const VIDEO_ADVERTISED = new Set(['video/mp4', 'video/webm', 'video/quicktime']);
const EXT_VIDEO = /\.(mp4|m4v|mov|webm)$/i;

// Browser MIME is advisory; ADTS .aac is not re-read by the server and stays generic.
const AUDIO_ADVERTISED = new Set(['audio/mpeg', 'audio/mp3', 'audio/wav', 'audio/x-wav',
  'audio/wave', 'audio/mp4', 'audio/x-m4a', 'audio/aac', 'audio/ogg', 'application/ogg',
  'audio/flac', 'audio/x-flac']);
const EXT_AUDIO = /\.(mp3|wav|m4a|m4b|oga|ogg|opus|flac)$/i;

const TEXT_ADVERTISED = new Set(['text/plain', 'text/markdown', 'text/html', 'text/css',
  'text/javascript', 'application/javascript', 'application/json', 'application/x-sh',
  'application/xml', 'text/x-diff', 'text/x-python']);
const EXT_TEXT = new RegExp('\\.(md|markdown|txt|text|log|patch|diff|csv|tsv|json|ya?ml|toml'
  + '|ini|cfg|conf|js|mjs|cjs|ts|py|pyw|sh|bash|zsh|go|rs|java|rb|php|c|h|cpp|hpp|cs|swift|kt'
  + '|sql|css|scss|html?|xml|svg|vue|svelte|env|gitignore|dockerfile|makefile|lock)$', 'i');

// Name picks rendering (Markdown vs escaped pre), never type; server checks bytes.
export function isMarkdown(name: string | null | undefined) {
  return /\.(md|markdown)$/i.test(name || '');
}

/** Readable size. */
export function readableSize(n: number) {
  return formatSize(n);
}

export function addHelp() {
  return tp('pieces.add_help', { max: readableSize(SIZE_MAX) });
}

// Any type sends (server checks bytes); only emptiness and size cap reject client-side.
export function refusalBeforeSend(f: LocalFile) {
  const name = (f && f.name) || tp('pieces.this_file');
  if (!f || !f.size) return tp('pieces.err_empty', { nom: name });
  if (f.size > SIZE_MAX) {
    return tp('pieces.err_too_big', { nom: name, taille: readableSize(f.size), max: readableSize(SIZE_MAX) });
  }
  return null;
}

function two(n: number | string | undefined) { return String(n).padStart(2, '0'); }

// Clipboard pastes arrive as "image.png"; Paris timestamp avoids collisions.
export function pasteName(f: LocalFile, date: Date) {
  const name = (f && f.name) || '';
  if (name && !/^image\.(png|jpe?g|gif|webp)$/i.test(name)) return name;
  const ext = (TYPES[(f && f.type) || ''] || ['png'])[0];
  const shares = instanceParts(date);
  return `capture-${shares.year}-${shares.month}-${shares.day}-` +
    `${two(shares.hour)}${shares.minute}${shares.second}.${ext}`;
}

// No server preview for generic, audio, or text; video needs one for dimensions/thumbnail.
export function hasPreview(attachment: { type?: string } | null | undefined) {
  return !!attachment && !!attachment.type && !!TYPES[attachment.type] && !attachment.type.startsWith('audio/')
    && attachment.type !== 'text/plain';
}

export function fileKind(f: LocalFile) {
  const type = (f && f.type) || '';
  if (type === 'application/pdf') return 'pdf';
  if (type.startsWith('image/') && TYPES[type]) return 'image';
  if (advertisedVideo(type)) return 'video';
  if (advertisedAudio(type)) return 'audio';
  if (advertisedText(type)) return 'texte';
  if (advertisedArchive(type)) return 'archive';
  const name = (f && f.name) || '';
  const ext = (/\.([a-z0-9]+)$/i.exec(name) || [])[1];
  if (!type && ext) {
    const e = ext.toLowerCase();
    if (e === 'zip' || OFFICE.includes(e)) return 'archive';
    if (EXT_VIDEO.test(name)) return 'video';
    if (EXT_AUDIO.test(name)) return 'audio';
    if (EXT_TEXT.test(name)) return 'texte';
  }
  return 'fichier';
}

function advertisedVideo(type: string) {
  return VIDEO_ADVERTISED.has(type);
}

/** Audio MIME. */
function advertisedAudio(type: string) {
  return AUDIO_ADVERTISED.has(type);
}

/** Text MIME. */
function advertisedText(type: string) {
  return TEXT_ADVERTISED.has(type);
}

/** Label. */
export function label(attachment: { name: string; size: number; type: string }) {
  return `${attachment.name} · ${readableSize(attachment.size)} · ${brief(attachment.type)}`;
}

/** Archived label. */
export function archivedLabel(attachment: { name?: string } | null | undefined) {
  return attachment && attachment.name ? tp('pieces.archived_named', { nom: attachment.name }) : tp('pieces.archived');
}

export function depositPath(tid: Id, name: string, displayMode?: string | null) {
  const choice = displayMode === 'inline' || displayMode === 'large' ? `&display=${displayMode}` : '';
  return `/api/v3/ui/threads/${tid}/attachments?name=${encodeURIComponent(name)}${choice}`;
}

export function attachmentPath(tid: Id, id: Id) {
  return `/api/v3/threads/${tid}/attachments/${id}`;
}

// Signed URL token because <video>/<audio> tags cannot send X-Odea-Interface.
export function tokenPath(tid: Id, id: Id) {
  return `/api/v3/threads/${tid}/attachments/${id}/token`;
}

export function previewPath(tid: Id, id: Id) {
  return `/api/v3/threads/${tid}/attachments/${id}/preview`;
}

export function thumbnailPath(tid: Id, id: Id, size: string, page = 1) {
  return `/api/v3/threads/${tid}/attachments/${id}/thumbnail?size=${size}${page > 1 ? `&page=${page}` : ''}`;
}

export function showablePreview(a: Preview | null | undefined) {
  if (!a || a.state !== 'ready') return false;
  if (a.pdf) return a.pdf.pages > 0;
  if (a.zip) return !a.zip.office && Array.isArray(a.zip.list);
  return !!a.image;
}

/** Pages label. */
export function pagesLabel(n: number) {
  return tn('pieces.pages', n);
}

export function fileCount(zip: Partial<Zip> | null | undefined) {
  if (!zip) return 0;
  const l = zip.list || [];
  return zip.truncated ? Math.max(zip.entries || 0, l.length) : l.filter((x) => !x.directory).length;
}

export function zipSummary(zip: Partial<Zip> | null | undefined, size?: number) {
  const n = fileCount(zip);
  const t = typeof size === 'number' ? readableSize(size) : null;
  const account = zip && zip.truncated
    ? tn('pieces.zip_more', n)
    : tn('pieces.files', n);
  return [account, t].filter(Boolean).join(' · ');
}

export function zipTree(list: Partial<ZipEntry>[] | null | undefined) {
  const groups: Map<string, TreeGroup> = new Map();
  const root: TreeFile[] = [];
  for (const x of list || []) {
    const name = String(x.name || '');
    const i = name.indexOf('/');
    const f = { name, size: x.size || 0, encrypted: !!x.encrypted, suspect: !!x.suspect_path };
    if (i < 0 || i === name.length - 1) {
      if (x.directory || i === name.length - 1) {
        if (!groups.has(name)) groups.set(name, { name, files: [] });
        continue;
      }
      root.push(f);
      continue;
    }
    const d = name.slice(0, i + 1);
    const group = groups.get(d) || { name: d, files: [] };
    groups.set(d, group);
    if (!x.directory) group.files.push({ ...f, name: name.slice(i + 1) });
  }
  const out = [...groups.values()].map((g) => ({ ...g, n: g.files.length }));
  return { folders: out, root };
}

/** Files label. */
export function filesLabel(n: number) {
  return n ? tn('pieces.files', n) : tp('pieces.empty');
}

/** Marks. */
export function entryMarks(f: TreeFile) {
  return [f.encrypted ? tp('pieces.encrypted') : null, f.suspect ? tp('pieces.suspicious_path') : null].filter(Boolean);
}

export function attachmentName(attachment: { name?: string; nom?: string } | null | undefined): string {
  return (attachment && (attachment.name || attachment.nom)) || '';
}

export function attachmentSize(attachment: { size?: number; size_bytes?: number; taille?: number } | null | undefined): number {
  if (!attachment) return 0;
  return attachment.size ?? attachment.size_bytes ?? attachment.taille ?? 0;
}

export function attachmentAuthor(attachment: { author?: unknown; auteur?: unknown } | null | undefined): unknown {
  return (attachment && (attachment.author || attachment.auteur)) || null;
}

export {
  SEEN_FILES, readCarrier, isAgentSketchLine, noCarrierText, displayOf, lineKind, lineHead, lineLabel, singleAttachment, isDeckCarrierBubble, GROUP_GAP_MS, CARRIER_MERGE_WINDOW_MS, normalizeMessageFile, messageFiles, filesHeldBy, isHumanAuthor, isCarrierMessage, canMergeCarrierIntoText, groupHumanCarriers, isStandaloneCarrier, continuationOf, readDisplay, carrierSummary, pendingAttachments,
} from './attachments-carrier-pure.ts';

export { GENERIC, TYPES, rendered } from './attachments-types-pure.ts';
