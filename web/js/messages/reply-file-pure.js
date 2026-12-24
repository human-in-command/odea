// @ts-check
/*
 * Odea v2 — reply-file-pure.js: the file a reply answers, as the screen names and opens it.
 * Pure: no DOM, no network — testable by node alone.
 */

import { rendered } from '../attachments/attachments-types-pure.js';

/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3ReplyFile} ReplyFile */

/**
 * The label key of the file and its record: `message_id` is the replied message, which holds
 * it, so the viewer can answer the same file again.
 * @param {ReplyFile} f
 * @param {number} parentId
 */
export function replyFileView(f, parentId) {
  const record = { id: f.id, name: f.name, type: f.content_type, message_id: parentId };
  const image = rendered(record) === 'image';
  return { record, image, labelKey: image ? 'msg.reply_image' : 'msg.reply_file' };
}
