// @ts-check

import { rendered } from '../attachments/attachments-types-pure.js';

/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3ReplyFile} ReplyFile */

// message_id points to the parent message so the viewer can reply to the same file again.
/**
 * @param {ReplyFile} f
 * @param {number} parentId
 */
export function replyFileView(f, parentId) {
  const record = { id: f.id, name: f.name, type: f.content_type, message_id: parentId };
  const image = rendered(record) === 'image';
  return { record, image, labelKey: image ? 'msg.reply_image' : 'msg.reply_file' };
}
