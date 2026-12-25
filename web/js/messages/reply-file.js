// @ts-check

import { h } from '../core/core.js';
import { tp } from '../i18n/i18n-pure.js';
import { download, enlargeImage, thumbnail } from '../attachments/attachments-media.js';
import { replyFileView } from './reply-file-pure.js';

/**
 * @param {number} tid
 * @param {number} parentId
 * @param {import('./reply-file-pure.js').ReplyFile} f
 * @param {{ answerable?: boolean }} [viewer]
 */
export function replyFileEl(tid, parentId, f, viewer) {
  const { record, image, labelKey } = replyFileView(f, parentId);
  const img = image ? h('img', { class: 'reply-file-img', alt: '' }) : null;
  const status = h('span', { class: 'reply-file-status' });
  const button = h('button', { class: 'reply-file', type: 'button', title: f.name },
    img,
    h('span', { class: 'reply-file-n', text: tp(labelKey, { rank: f.rank, total: f.total }) }),
    h('span', { class: 'reply-file-name', text: f.name }));
  button.addEventListener('click', (/** @type {Event} */ ev) => {
    // Prevent click from bubbling to a parent card that opens the thread.
    ev.stopPropagation();
    if (image) enlargeImage(tid, record, viewer);
    else download(tid, record, status);
  });
  if (img) {
    thumbnail(tid, f.id, 's')
      .then((url) => { img.src = url; })
      .catch(() => { img.remove(); });
  }
  return h('div', { class: 'reply-file-row' }, button, status);
}
