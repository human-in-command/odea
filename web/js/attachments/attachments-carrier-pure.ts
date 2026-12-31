import { tn, tp } from '../i18n/i18n-pure.ts';
import { formatSize, instanceParts } from '../core/formats-pure.ts';

import { GENERIC, rendered } from './attachments-types-pure.ts';
import type { Attachment, PendingFile } from './attachments-types-pure.ts';
import type { Apiv3MessagePageFile, MessagingMessageItemResponse } from '../../../tests/front/types/api.generated.js';

export type ServerMessage = MessagingMessageItemResponse;
export type PageFile = Apiv3MessagePageFile;
export type FileEntry = Partial<PageFile> & Partial<Attachment> & { message_id?: number | null, expanded?: boolean };
export type ThreadMessage = Partial<Omit<ServerMessage, 'attachment' | 'author'>> & {
  attachment?: Attachment & { display?: string };
  author?: (Partial<NonNullable<ServerMessage['author']>> & { type?: string }) | null;
  attachments?: FileEntry[];
  viewed_doc?: unknown;
  _mergedFiles?: FileEntry[];
  _mergedCarrierIds?: (number | undefined)[];
};

export const SEEN_FILES = 6;

// Legacy FR/EN agent carrier line; CARRIER_CUT handles 200-char excerpt truncation.
const CARRIER = /^(?:1 pièce jointe :|1 attachment:) (.+) \((?:(?:archive ZIP|ZIP archive), )?([^()]+?), ([^,()\s]+)\) — `odea piece (\d+) (\d+)`$/;
const CARRIER_EN = /^1 attachment:\s+(.+?)\s+\((?:ZIP archive, )?([^()]+?),\s*([^,()\s]+)\)(?:\s+—\s+`(?:odea|agora) (?:piece|attachment) (\d+) (\d+)`)?$/;
const CARRIER_CUT = /^(?:1 pièce jointe :|1 attachment:)\s+(.+?)\s+\((?:(?:archive ZIP|ZIP archive), )?([^()]+?),\s*([^,()\s]+)\)(?:\s+— .*)?$/;

export function readCarrier(text: string | null | undefined) {
  const s = String(text || '').trim();
  const m = CARRIER.exec(s);
  if (m) return { name: m[1], size: m[2], type: m[3], thread: Number(m[4]), attachment: Number(m[5]) };
  const en = CARRIER_EN.exec(s);
  if (en) return { name: en[1], size: en[2], type: en[3], thread: en[4] ? Number(en[4]) : 0, attachment: en[5] ? Number(en[5]) : 0 };
  return null;
}

export function isAgentSketchLine(line: string | null | undefined) {
  return /^  \[croquis\] /.test(String(line || ''));
}

export function noCarrierText(text: string | null | undefined) {
  return String(text || '')
    .split('\n')
    .filter((l) => !readCarrier(l) && !isAgentSketchLine(l))
    .join('\n')
    .trim();
}

export function displayOf(m: ThreadMessage | null | undefined) {
  const a = (m && m.display) || (m && m.attachment && m.attachment.display);
  return a === 'large' ? 'large' : 'inline';
}

export function lineKind(attachment: { type?: string } | null | undefined) {
  return rendered(attachment) || 'fichier';
}

export function lineHead(attachments: { type?: string }[] | null | undefined) {
  const l = attachments || [];
  const kinds = new Set(l.map(lineKind));
  const g = kinds.size === 1 ? [...kinds][0] : 'fichier';
  return tn(`pieces.word_${g}`, l.length);
}

export function lineLabel(attachments: { name?: string; type?: string }[] | null | undefined) {
  return `${lineHead(attachments)} : ${(attachments || []).map((p) => p.name).join(', ')}`;
}

export function singleAttachment(m: ThreadMessage | null | undefined) {
  return !!m && m.kind === 'message' && !!m.attachment && !m.attachment.archived && !m.deleted && !m.hidden
    && !m.secret && !m.reply_to && !m.summary && !m.viewed_doc && !m.request
    && !(m.evidence && m.evidence.length) && displayOf(m) === 'inline' && !noCarrierText(m.content);
}

export function isDeckCarrierBubble(m: ThreadMessage | null | undefined) {
  if (!m || m.kind !== 'message') return false;
  if (m.deleted || m.hidden || m.secret || m.reply_to || m.summary || m.viewed_doc
    || m.request || (m.evidence && m.evidence.length)) return false;
  const list = Array.isArray(m.attachments) && m.attachments.length
    ? m.attachments
    : (m.attachment ? [m.attachment] : []);
  if (!list.length) return false;
  if (!list.every((a) => !!(a && (a.in_deck || a.deck_id != null)))) return false;
  return !noCarrierText(m.content);
}

export const GROUP_GAP_MS = 10 * 60 * 1000;

export const CARRIER_MERGE_WINDOW_MS = 90 * 1000;

// Keep source message_id across merges so replies target the originating message.
export function filesHeldBy(m: ThreadMessage) {
  const expanded = expandedByPerson(m) ? { expanded: true } : {};
  return messageFiles(m).map((f) => ({ message_id: m.id, ...f, ...expanded }));
}

function authorKey(m: ThreadMessage | null | undefined) {
  const a = (m && m.author) || undefined;
  return `${(a && a.handle) || ''}#${(a && (a.session_code || a.session_id)) || ''}`;
}

export function normalizeMessageFile(f: FileEntry | null | undefined) {
  if (!f || f.id == null) return null;
  return {
    id: f.id,
    name: f.name || '',
    type: f.content_type || f.type || GENERIC,
    size: typeof f.size_bytes === 'number' ? f.size_bytes : (typeof f.size === 'number' ? f.size : 0),
    archived: !!f.archived,
    in_deck: !!f.in_deck,
    deck_id: f.deck_id != null ? f.deck_id : null,
    ...(f.message_id ? { message_id: f.message_id } : {}),
    ...(f.expanded ? { expanded: true } : {}),
  };
}

export function messageFiles(m: ThreadMessage | null | undefined) {
  if (!m) return [];
  const raw: FileEntry[] = [];
  if (Array.isArray(m._mergedFiles) && m._mergedFiles.length) raw.push(...m._mergedFiles);
  if (Array.isArray(m.files) && m.files.length) raw.push(...m.files);
  else if (Array.isArray(m.attachments) && m.attachments.length) raw.push(...m.attachments);
  else if (m.attachment) raw.push(m.attachment);
  const seen = new Set();
  const out: NonNullable<ReturnType<typeof normalizeMessageFile>>[] = [];
  for (const item of raw) {
    const f = normalizeMessageFile(item);
    if (!f || seen.has(f.id)) continue;
    seen.add(f.id);
    out.push(f);
  }
  return out;
}

export function isHumanAuthor(m: ThreadMessage | null | undefined) {
  const t = m && m.author && (m.author.agent_type || m.author.type);
  return t === 'human' || t === 'operator';
}

export function expandedByPerson(m: ThreadMessage | null | undefined) {
  return isHumanAuthor(m) && displayOf(m) === 'large';
}

export function isExpandedFile(m: ThreadMessage, f: FileEntry) {
  return m._mergedFiles ? !!f.expanded : expandedByPerson(m);
}

export function isCarrierMessage(m: ThreadMessage | null | undefined) {
  if (!m || m.kind !== 'message') return false;
  if (m.deleted || m.hidden || m.secret || m.reply_to || m.summary || m.viewed_doc
    || m.request || (m.evidence && m.evidence.length)) return false;
  if (m.carrier === true) return messageFiles(m).length > 0;
  const files = messageFiles(m);
  if (!files.length) return false;
  return !noCarrierText(m.content);
}

export function canMergeCarrierIntoText(
  carrier: ThreadMessage | null | undefined,
  nextMsg: ThreadMessage | null | undefined,
  windowMs = CARRIER_MERGE_WINDOW_MS,
) {
  if (!carrier || !isCarrierMessage(carrier) || isDeckCarrierBubble(carrier)) return false;
  if (!isHumanAuthor(carrier)) return false;
  if (!nextMsg || nextMsg.kind !== 'message' || isCarrierMessage(nextMsg)) return false;
  if (nextMsg.deleted || nextMsg.hidden || nextMsg.secret) return false;
  if (!noCarrierText(nextMsg.content)) return false;
  if (authorKey(carrier) !== authorKey(nextMsg)) return false;
  if (typeof carrier.id === 'number' && typeof nextMsg.id === 'number' && !(nextMsg.id > carrier.id)) {
    return false;
  }
  const t1 = Date.parse(carrier.created_at || '');
  const t2 = Date.parse(nextMsg.created_at || '');
  if (Number.isNaN(t1) || Number.isNaN(t2)) return false;
  const gap = t2 - t1;
  return gap >= 0 && gap <= windowMs;
}

export function groupHumanCarriers(items: ThreadMessage[] | null | undefined, windowMs = CARRIER_MERGE_WINDOW_MS) {
  const list = Array.isArray(items) ? items : [];
  const out: ThreadMessage[] = [];
  let i = 0;
  while (i < list.length) {
    const m = list[i];
    if (isCarrierMessage(m) && !isDeckCarrierBubble(m) && isHumanAuthor(m)) {
      const batch = [m];
      let j = i + 1;
      while (j < list.length && isCarrierMessage(list[j]) && !isDeckCarrierBubble(list[j])
        && isHumanAuthor(list[j]) && authorKey(list[j]) === authorKey(m)) {
        const gap = Date.parse(list[j].created_at || '') - Date.parse(batch[batch.length - 1].created_at || '');
        if (!(gap >= 0 && gap <= windowMs)) break;
        batch.push(list[j]);
        j += 1;
      }
      const nextMsg = j < list.length ? list[j] : null;
      if (nextMsg && canMergeCarrierIntoText(batch[batch.length - 1], nextMsg, windowMs)) {
        const mergedFiles = [];
        for (const c of batch) mergedFiles.push(...filesHeldBy(c));
        mergedFiles.push(...filesHeldBy(nextMsg));
        out.push({
          ...nextMsg,
          _mergedFiles: mergedFiles,
          _mergedCarrierIds: batch.map((c) => c.id),
        });
        i = j + 1;
        continue;
      }
      for (const c of batch) out.push(c);
      i = j;
      continue;
    }
    out.push(m);
    i += 1;
  }
  return out;
}

export function isStandaloneCarrier(m: ThreadMessage | null | undefined) {
  return isCarrierMessage(m) && !isDeckCarrierBubble(m) && !expandedByPerson(m);
}

export function continuationOf(a: ThreadMessage, b: ThreadMessage) {
  if (!singleAttachment(a) || !singleAttachment(b) || authorKey(a) !== authorKey(b) || !((b.id ?? 0) > (a.id ?? 0))) return false;
  const gap = Date.parse(b.created_at || '') - Date.parse(a.created_at || '');
  return gap >= 0 && gap <= GROUP_GAP_MS;
}

export function readDisplay(r: { display?: unknown } | null | undefined) {
  const a = r && r.display;
  return a === 'inline' || a === 'large' ? a : null;
}

export function carrierSummary(text: string | null | undefined) {
  const m = CARRIER_CUT.exec(String(text || '').trim().split('\n')[0]);
  if (!m) return null;
  const kind = /^image\//.test(m[3]) ? tp('pieces.kind_image') : /^video\//.test(m[3]) ? tp('pieces.kind_video')
    : /^audio\//.test(m[3]) ? tp('pieces.kind_audio') : m[3] === 'text/plain' ? tp('pieces.kind_text') : tp('pieces.kind_file');
  return tp('pieces.carrier_summary', { genre: kind, nom: m[1], taille: m[2] });
}

// Kept in memory per thread (not storage) because File objects cannot serialize.
export function pendingAttachments<T = PendingFile>() {
  const perThread: Map<number | string, T[]> = new Map();
  return {
    of(tid: number | string) {
      let waiting = perThread.get(tid);
      if (!waiting) { waiting = []; perThread.set(tid, waiting); }
      return waiting;
    },
  };
}
