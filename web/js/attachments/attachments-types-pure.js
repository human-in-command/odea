// @ts-check
/*
 * Odea v2 — attachments-types-pure.js: the types of the attachments: the generic
 * type of a file the server does not recognize, the recognized types with their
 * extensions, and how each type renders in a thread. Pure: no DOM, no network.
 */

/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3MessageAttachment} MessageAttachment */

/**
 * An attachment as the cards, the lines and the viewer read it: the server's, of a message.
 * The other sources (file list of a thread, block of a deck) use the same names.
 * @typedef {Pick<MessageAttachment, 'id' | 'name' | 'type' | 'size'>
 *   & Partial<Pick<MessageAttachment, 'archived' | 'in_deck'>> & { deck_id?: number | null }} Attachment
 */

/** The type of a file the server does not recognize. */
export const GENERIC = 'application/octet-stream';

/**
 * The recognized types, and their extension (the first one is the one set).
 * @type {Record<string, string[] | undefined>}
 */
export const TYPES = {
  'image/png': ['png'],
  'image/jpeg': ['jpg', 'jpeg'],
  'image/gif': ['gif'],
  'image/webp': ['webp'],
  'application/pdf': ['pdf'],
  'application/zip': ['zip'],
  // Video, played in the thread (inline player, nothing starts by itself). A QuickTime .mov
  // and an .m4v are MP4s.
  'video/mp4': ['mp4', 'm4v', 'mov'],
  'video/webm': ['webm'],
  // Audio, likewise (OGG carries Opus; M4A is an MP4 with an AAC brand, an .m4b audiobook is one).
  'audio/mpeg': ['mp3'],
  'audio/wav': ['wav'],
  'audio/mp4': ['m4a', 'm4b'],
  'audio/ogg': ['ogg', 'oga', 'opus'],
  'audio/flac': ['flac'],
  // Text, recognized from its bytes by the server: it keeps its name as is (.md, .py,
  // .patch… already speak for themselves).
  'text/plain': [],
};

/**
 * 'image' (preview), 'pdf', 'archive', 'video' (inline player), 'audio' (likewise), 'texte'
 * (read escaped) or 'fichier' (generic: download only), or null (a type the server does not
 * render).
 * @param {{ type?: string } | null | undefined} attachment
 */
export function rendered(attachment) {
  if (attachment && attachment.type === GENERIC) return 'fichier';
  if (!attachment || !attachment.type || !TYPES[attachment.type]) return null;
  if (attachment.type === 'application/pdf') return 'pdf';
  if (attachment.type === 'application/zip') return 'archive';
  if (attachment.type.startsWith('video/')) return 'video';
  if (attachment.type.startsWith('audio/')) return 'audio';
  if (attachment.type === 'text/plain') return 'texte';
  return 'image';
}
