import type { Apiv3MessageAttachment } from '../../../tests/front/types/api.generated.js';

export type MessageAttachment = Apiv3MessageAttachment;

export type Attachment = Pick<MessageAttachment, 'id' | 'name' | 'type' | 'size'>
  & Partial<Pick<MessageAttachment, 'archived' | 'in_deck'>> & { deck_id?: number | null };

export interface PendingFile<F = { readonly name: string; readonly type: string; readonly size: number }> {
  file: F;
  name: string;
  isSketch?: boolean;
}

export const GENERIC = 'application/octet-stream';

export const TYPES: Record<string, string[] | undefined> = {
  'image/png': ['png'],
  'image/jpeg': ['jpg', 'jpeg'],
  'image/gif': ['gif'],
  'image/webp': ['webp'],
  'application/pdf': ['pdf'],
  'application/zip': ['zip'],
  // QuickTime .mov and .m4v are MP4s.
  'video/mp4': ['mp4', 'm4v', 'mov'],
  'video/webm': ['webm'],
  // OGG carries Opus; M4A and .m4b audiobooks are MP4 with AAC.
  'audio/mpeg': ['mp3'],
  'audio/wav': ['wav'],
  'audio/mp4': ['m4a', 'm4b'],
  'audio/ogg': ['ogg', 'oga', 'opus'],
  'audio/flac': ['flac'],
  // Server recognizes text from bytes; keeps original extension.
  'text/plain': [],
};

export function rendered(attachment: { type?: string } | null | undefined) {
  if (attachment && attachment.type === GENERIC) return 'fichier';
  if (!attachment || !attachment.type || !TYPES[attachment.type]) return null;
  if (attachment.type === 'application/pdf') return 'pdf';
  if (attachment.type === 'application/zip') return 'archive';
  if (attachment.type.startsWith('video/')) return 'video';
  if (attachment.type.startsWith('audio/')) return 'audio';
  if (attachment.type === 'text/plain') return 'texte';
  return 'image';
}
