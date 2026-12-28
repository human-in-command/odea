// @ts-check

import { tn, tp } from '../i18n/i18n-pure.ts';
import { formatSize, instanceParts } from '../core/formats-pure.ts';
import { LIMITS } from '../core/limits-pure.ts';
import { GENERIC, TYPES } from './attachments-types-pure.js';

/** @typedef {import('./attachments-types-pure.js').Attachment} Attachment */
/** @typedef {number | string} Id */
/** @typedef {{ name?: string, type?: string, size?: number } | null | undefined} LocalFile */
/**
 * @typedef {Partial<import('../../../tests/front/types/api.generated.js').ContentAttachmentPreviewImageResponse>
 *   & Partial<import('../../../tests/front/types/api.generated.js').ContentAttachmentPreviewPDFResponse>
 *   & Partial<import('../../../tests/front/types/api.generated.js').ContentAttachmentPreviewZipResponse>
 *   & Partial<import('../../../tests/front/types/api.generated.js').ContentAttachmentPreviewVideoResponse>} Preview
 */
/** @typedef {import('../../../tests/front/types/api.generated.js').ContentAttachmentPreviewZip} Zip */
/** @typedef {import('../../../tests/front/types/api.generated.js').ContentAttachmentPreviewZipEntry} ZipEntry */
/**
 * @typedef {{ name: string, size: number, encrypted: boolean, suspect: boolean }} TreeFile
 * @typedef {{ name: string, files: TreeFile[] }} TreeGroup
 */

// Office files are ZIP archives; attached as archive under their own name.
const OFFICE = ['docx', 'docm', 'dotx', 'dotm', 'xlsx', 'xlsm', 'xlsb', 'xltx', 'xltm', 'pptx', 'pptm',
  'potx', 'potm', 'ppsx', 'ppsm', 'odt', 'ods', 'odp', 'odg'];
// Browser MIME is advisory; server decides type from content.
const ZIP_ADVERTISED = new Set(['application/zip', 'application/x-zip-compressed',
  'application/x-zip']);
const OFFICE_ADVERTISED = /^application\/vnd\.(openxmlformats-officedocument\.|oasis\.opendocument\.|ms-(word|excel|powerpoint)\.[a-z.]*macroenabled\.)/i;
/** @param {string} type */
function advertisedArchive(type) { return ZIP_ADVERTISED.has(type) || OFFICE_ADVERTISED.test(type); }
export const ACCEPT = '';
// Server attachment max size (100 MB).
export const SIZE_MAX = LIMITS.attachmentMaxBytes;
/** @type {Record<string, string | undefined>} */
const SHORT_KEY = {
  'application/zip': 'pieces.type_zip',
  'video/mp4': 'pieces.type_mp4', 'video/webm': 'pieces.type_webm',
  'audio/mpeg': 'pieces.type_mp3', 'audio/wav': 'pieces.type_wav', 'audio/mp4': 'pieces.type_m4a',
  'audio/ogg': 'pieces.type_ogg', 'audio/flac': 'pieces.type_flac',
  'text/plain': 'pieces.type_text', [GENERIC]: 'pieces.type_file',
};
/** @type {Record<string, string | undefined>} */
const SHORT = { 'image/png': 'PNG', 'image/jpeg': 'JPEG', 'image/gif': 'GIF',
  'image/webp': 'WebP', 'application/pdf': 'PDF' };

/** Short label. @param {string} type */
export function brief(type) {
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
/** @param {string | null | undefined} name */
export function isMarkdown(name) {
  return /\.(md|markdown)$/i.test(name || '');
}

/** Readable size. @param {number} n */
export function readableSize(n) {
  return formatSize(n);
}

export function addHelp() {
  return tp('pieces.add_help', { max: readableSize(SIZE_MAX) });
}

// Any type sends (server checks bytes); only emptiness and size cap reject client-side.
/** @param {LocalFile} f */
export function refusalBeforeSend(f) {
  const name = (f && f.name) || tp('pieces.this_file');
  if (!f || !f.size) return tp('pieces.err_empty', { nom: name });
  if (f.size > SIZE_MAX) {
    return tp('pieces.err_too_big', { nom: name, taille: readableSize(f.size), max: readableSize(SIZE_MAX) });
  }
  return null;
}

/** @param {number | string | undefined} n */
function two(n) { return String(n).padStart(2, '0'); }

// Clipboard pastes arrive as "image.png"; Paris timestamp avoids collisions.
/**
 * @param {LocalFile} f
 * @param {Date} date
 */
export function pasteName(f, date) {
  const name = (f && f.name) || '';
  if (name && !/^image\.(png|jpe?g|gif|webp)$/i.test(name)) return name;
  const ext = (TYPES[(f && f.type) || ''] || ['png'])[0];
  const shares = instanceParts(date);
  return `capture-${shares.year}-${shares.month}-${shares.day}-` +
    `${two(shares.hour)}${shares.minute}${shares.second}.${ext}`;
}

// No server preview for generic, audio, or text; video needs one for dimensions/thumbnail.
/** @param {{ type?: string } | null | undefined} attachment */
export function hasPreview(attachment) {
  return !!attachment && !!attachment.type && !!TYPES[attachment.type] && !attachment.type.startsWith('audio/')
    && attachment.type !== 'text/plain';
}

/** @param {LocalFile} f */
export function fileKind(f) {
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

/** @param {string} type */
function advertisedVideo(type) {
  return VIDEO_ADVERTISED.has(type);
}

/** Audio MIME. @param {string} type */
function advertisedAudio(type) {
  return AUDIO_ADVERTISED.has(type);
}

/** Text MIME. @param {string} type */
function advertisedText(type) {
  return TEXT_ADVERTISED.has(type);
}

/** Label. @param {{ name: string, size: number, type: string }} attachment */
export function label(attachment) {
  return `${attachment.name} · ${readableSize(attachment.size)} · ${brief(attachment.type)}`;
}

/** Archived label. @param {{ name?: string } | null | undefined} attachment */
export function archivedLabel(attachment) {
  return attachment && attachment.name ? tp('pieces.archived_named', { nom: attachment.name }) : tp('pieces.archived');
}

/**
 * @param {Id} tid
 * @param {string} name
 * @param {string | null} [displayMode]
 */
export function depositPath(tid, name, displayMode) {
  const choice = displayMode === 'inline' || displayMode === 'large' ? `&display=${displayMode}` : '';
  return `/api/v3/ui/threads/${tid}/attachments?name=${encodeURIComponent(name)}${choice}`;
}

/** @param {Id} tid @param {Id} id */
export function attachmentPath(tid, id) {
  return `/api/v3/threads/${tid}/attachments/${id}`;
}

// Signed URL token because <video>/<audio> tags cannot send X-Odea-Interface.
/**
 * @param {Id} tid
 * @param {Id} id
 */
export function tokenPath(tid, id) {
  return `/api/v3/threads/${tid}/attachments/${id}/token`;
}

/** @param {Id} tid @param {Id} id */
export function previewPath(tid, id) {
  return `/api/v3/threads/${tid}/attachments/${id}/preview`;
}

/**
 * @param {Id} tid
 * @param {Id} id
 * @param {string} size
 * @param {number} [page]
 */
export function thumbnailPath(tid, id, size, page = 1) {
  return `/api/v3/threads/${tid}/attachments/${id}/thumbnail?size=${size}${page > 1 ? `&page=${page}` : ''}`;
}

/** @param {Preview | null | undefined} a */
export function showablePreview(a) {
  if (!a || a.state !== 'ready') return false;
  if (a.pdf) return a.pdf.pages > 0;
  if (a.zip) return !a.zip.office && Array.isArray(a.zip.list);
  return !!a.image;
}

/** Pages label. @param {number} n */
export function pagesLabel(n) {
  return tn('pieces.pages', n);
}

/** @param {Partial<Zip> | null | undefined} zip */
export function fileCount(zip) {
  if (!zip) return 0;
  const l = zip.list || [];
  return zip.truncated ? Math.max(zip.entries || 0, l.length) : l.filter((x) => !x.directory).length;
}

/**
 * @param {Partial<Zip> | null | undefined} zip
 * @param {number} [size]
 */
export function zipSummary(zip, size) {
  const n = fileCount(zip);
  const t = typeof size === 'number' ? readableSize(size) : null;
  const account = zip && zip.truncated
    ? tn('pieces.zip_more', n)
    : tn('pieces.files', n);
  return [account, t].filter(Boolean).join(' · ');
}

/** @param {Partial<ZipEntry>[] | null | undefined} list */
export function zipTree(list) {
  /** @type {Map<string, TreeGroup>} */
  const groups = new Map();
  /** @type {TreeFile[]} */
  const root = [];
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

/** Files label. @param {number} n */
export function filesLabel(n) {
  return n ? tn('pieces.files', n) : tp('pieces.empty');
}

/** Marks. @param {TreeFile} f */
export function entryMarks(f) {
  return [f.encrypted ? tp('pieces.encrypted') : null, f.suspect ? tp('pieces.suspicious_path') : null].filter(Boolean);
}

/**
 * @param {{ name?: string, nom?: string } | null | undefined} attachment
 * @returns {string}
 */
export function attachmentName(attachment) {
  return (attachment && (attachment.name || attachment.nom)) || '';
}

/**
 * @param {{ size?: number, size_bytes?: number, taille?: number } | null | undefined} attachment
 * @returns {number}
 */
export function attachmentSize(attachment) {
  if (!attachment) return 0;
  return attachment.size ?? attachment.size_bytes ?? attachment.taille ?? 0;
}

/**
 * @param {{ author?: unknown, auteur?: unknown } | null | undefined} attachment
 * @returns {unknown}
 */
export function attachmentAuthor(attachment) {
  return (attachment && (attachment.author || attachment.auteur)) || null;
}

export {
  SEEN_FILES, readCarrier, isAgentSketchLine, noCarrierText, displayOf, lineKind, lineHead, lineLabel, singleAttachment, isDeckCarrierBubble, GROUP_GAP_MS, CARRIER_MERGE_WINDOW_MS, normalizeMessageFile, messageFiles, filesHeldBy, isHumanAuthor, isCarrierMessage, canMergeCarrierIntoText, groupHumanCarriers, isStandaloneCarrier, continuationOf, readDisplay, carrierSummary, pendingAttachments,
} from './attachments-carrier-pure.js';

export { GENERIC, TYPES, rendered } from './attachments-types-pure.js';
