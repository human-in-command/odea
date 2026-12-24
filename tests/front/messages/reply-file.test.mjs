import test from 'node:test';
import assert from 'node:assert/strict';

import { groupHumanCarriers, messageFiles } from '../../../web/js/attachments/attachments-carrier-pure.js';
import { replyFileView } from '../../../web/js/messages/reply-file-pure.js';

const file = { id: 12084, name: '11-scene.png', content_type: 'image/png', rank: 2, total: 5 };

test('an answered image opens as an image of the replied message', () => {
  const view = replyFileView(file, 7);
  assert.equal(view.image, true);
  assert.equal(view.labelKey, 'msg.reply_image');
  assert.deepEqual(view.record, { id: 12084, name: '11-scene.png', type: 'image/png', message_id: 7 });
});

test('another file is named as a file', () => {
  const view = replyFileView({ ...file, name: 'notes.pdf', content_type: 'application/pdf' }, 7);
  assert.equal(view.image, false);
  assert.equal(view.labelKey, 'msg.reply_file');
});

test('a file merged into another bubble keeps the message that holds it', () => {
  const author = { handle: 'sam@odea', agent_type: 'human' };
  const at = (s) => `2026-12-24T10:00:${s}Z`;
  const upload = (id, fileId, s) => ({ id, kind: 'message', carrier: true, content: '', author, created_at: at(s),
    files: [{ id: fileId, name: `${fileId}.png`, content_type: 'image/png', size_bytes: 1 }] });
  const text = { id: 30, kind: 'message', content: 'two pictures', author, created_at: at('20'), files: [] };

  const [merged, ...rest] = groupHumanCarriers([upload(28, 1, '00'), upload(29, 2, '10'), text]);

  assert.equal(rest.length, 0);
  assert.equal(merged.id, 30);
  assert.deepEqual(messageFiles(merged).map((f) => [f.id, f.message_id]), [[1, 28], [2, 29]]);
});
