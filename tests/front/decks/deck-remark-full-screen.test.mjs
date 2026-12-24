import test from 'node:test';
import assert from 'node:assert/strict';

import { remarkFromFullScreen } from '../../../web/js/decks/decks-remarks-pure.js';

test('#2454: a remark kept from full screen redraws the page once the server accepts it', async () => {
  const sent = [];
  let drawn = 0;
  const send = async (id, anchor, text) => { sent.push([id, anchor, text]); return { remark: { id: 9 } }; };
  const remark = remarkFromFullScreen(send, () => { drawn += 1; });
  const r = await remark(42, 'un commentaire');
  assert.deepEqual(sent, [[42, null, 'un commentaire']]);
  assert.equal(drawn, 1);
  assert.deepEqual(r, { remark: { id: 9 } });
});

test('#2454: a refused remark draws nothing and stays a rejection', async () => {
  let drawn = 0;
  const send = async () => { throw Object.assign(new Error('refused'), { body: { why: 'closed' } }); };
  const remark = remarkFromFullScreen(send, () => { drawn += 1; });
  await assert.rejects(remark(42, 'un commentaire'), /refused/);
  assert.equal(drawn, 0);
});
