// Pure unit tests: an attachment fits on one line in the thread
// ("1 image : capture.png"); lone attachments of the same author that follow each
// other make only one ("3 images : a.png, b.png, c.png"); `display: "grand"`
// (server v67) keeps the former preview.
//
// COMMAND (from the repository root):
//   node tests/front/attachments/attachment-line-grouping.test.mjs

import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const js = (f) => fileURLToPath(new URL(`../../../web/js/${f}`, import.meta.url));
let P;
try {
  P = await import(js('attachments/attachments-pure.js'));
} catch (e) { console.error(`FAIL: ${e.message}`); process.exit(1); }

let n = 0; let failures = 0;
function cas(name, f) {
  n += 1;
  try { f(); } catch (e) { failures += 1; console.error(`FAIL: ${name}\n  ${e.message}`); }
}

const emma = { handle: 'emma@odea', agent_type: 'human' };
const expert = { handle: 'demo-ops-claude@host', session_code: 'cugul' };
const png = (id, name) => ({ id, name, type: 'image/png', size: 74000, archived: false });
const carrier = (p, threadId = 140) => `1 pièce jointe : ${p.name} (72 Ko, ${p.type}) — \`odea piece ${threadId} ${p.id}\``;
let seq = 11000;
function msg(author, attachment, { t = '2026-10-10T13:44:54Z', content, ...rest } = {}) {
  seq += 1;
  return { id: seq, thread_id: 140, kind: 'message', author, created_at: t, attachment,
    content: content !== undefined ? content : (attachment ? carrier(attachment) : 'texte'), ...rest };
}

cas('display: large only when set on message or attachment', () => {
  assert.equal(P.displayOf({}), 'inline');
  assert.equal(P.displayOf({ display: null }), 'inline');
  assert.equal(P.displayOf({ display: 'inline' }), 'inline');
  assert.equal(P.displayOf({ display: 'large' }), 'large');
  assert.equal(P.displayOf({ attachment: { display: 'large' } }), 'large');
  assert.equal(P.displayOf({ display: 'énorme' }), 'inline');
  assert.equal(P.displayOf(null), 'inline');
});

cas('line kind', () => {
  assert.equal(P.lineKind(png(1, 'a.png')), 'image');
  assert.equal(P.lineKind({ type: 'application/pdf' }), 'pdf');
  assert.equal(P.lineKind({ type: 'application/zip' }), 'archive');
  assert.equal(P.lineKind({ type: 'text/plain' }), 'texte');
});

cas('line label: single, plural, mixed kinds', () => {
  assert.equal(P.lineLabel([png(1, 'capture.png')]), '1 image : capture.png');
  assert.equal(P.lineLabel([png(1, 'a.png'), png(2, 'b.png'), png(3, 'c.png')]), '3 images : a.png, b.png, c.png');
  assert.equal(P.lineHead([{ type: 'application/pdf' }]), '1 PDF');
  assert.equal(P.lineHead([{ type: 'application/pdf' }, { type: 'application/pdf' }]), '2 PDF');
  assert.equal(P.lineHead([{ type: 'application/zip' }]), '1 archive');
  assert.equal(P.lineHead([png(1, 'a.png'), { type: 'application/pdf' }]), '2 fichiers');
});

cas('single attachment: agent carrier line does not count as text', () => {
  assert.equal(P.singleAttachment(msg(emma, png(96, 'capture.png'))), true);
  assert.equal(P.singleAttachment(msg(expert, png(93, '634-marge.png'))), true);
});

cas('not standalone: surrounding text, reply, summary, archived, hidden, deleted, large', () => {
  const p = png(5, 'x.png');
  assert.equal(P.singleAttachment(msg(emma, p, { content: `${carrier(p)}\nRegarde ça` })), false);
  assert.equal(P.singleAttachment(msg(emma, p, { reply_to: 10 })), false);
  assert.equal(P.singleAttachment(msg(emma, p, { summary: 'r' })), false);
  assert.equal(P.singleAttachment(msg(emma, { ...p, archived: true })), false);
  assert.equal(P.singleAttachment(msg(emma, p, { hidden: true })), false);
  assert.equal(P.singleAttachment(msg(emma, p, { deleted: true })), false);
  assert.equal(P.singleAttachment(msg(emma, p, { display: 'large' })), false);
  assert.equal(P.singleAttachment(msg(emma, null)), false);
  assert.equal(P.singleAttachment({ kind: 'system', attachment: p }), false);
});

cas('three pasted screenshots at once: one continuation', () => {
  const a = msg(emma, png(1, 'a.png'), { t: '2026-10-10T13:44:54Z' });
  const b = msg(emma, png(2, 'b.png'), { t: '2026-10-10T13:44:56Z' });
  const c = msg(emma, png(3, 'c.png'), { t: '2026-10-10T13:45:01Z' });
  assert.equal(P.continuationOf(a, b), true);
  assert.equal(P.continuationOf(b, c), true);
});

cas('alternating image and comment: nothing groups', () => {
  const l = [msg(expert, png(93, '634-marge.png')), msg(expert, null, { content: '**Maquette**' }),
    msg(expert, png(94, '634-commenter.png')), msg(expert, null, { content: 'Tu sélectionnes…' })];
  assert.equal(P.continuationOf(l[0], l[1]), false);
  assert.equal(P.continuationOf(l[1], l[2]), false);
  assert.equal(P.continuationOf(l[2], l[3]), false);
});

cas('different authors, different sessions, gap over 10 min: no continuation', () => {
  const a = msg(emma, png(1, 'a.png'));
  assert.equal(P.continuationOf(a, msg(expert, png(2, 'b.png'))), false);
  const e1 = msg(expert, png(3, 'c.png'));
  assert.equal(P.continuationOf(e1, msg({ ...expert, session_code: 'higur' }, png(4, 'd.png'))), false);
  assert.equal(P.continuationOf(a, msg(emma, png(5, 'e.png'), { t: '2026-10-10T13:55:00Z' })), false);
  assert.equal(P.continuationOf(a, msg(emma, png(6, 'f.png'), { t: '2026-10-10T13:54:54Z' })), true);
});

cas('large attachment breaks the continuation', () => {
  const a = msg(emma, png(1, 'a.png'));
  const b = msg(emma, png(2, 'b.png'), { display: 'large' });
  const c = msg(emma, png(3, 'c.png'));
  assert.equal(P.continuationOf(a, b), false);
  assert.equal(P.continuationOf(b, c), false);
});

cas('attachment upload: display query param only when chosen', () => {
  assert.equal(P.depositPath(140, 'a b.png'), '/api/v3/ui/threads/140/attachments?name=a%20b.png');
  assert.equal(P.depositPath(140, 'a.png', 'large'), '/api/v3/ui/threads/140/attachments?name=a.png&display=large');
  assert.equal(P.depositPath(140, 'a.png', 'inline'), '/api/v3/ui/threads/140/attachments?name=a.png&display=inline');
  assert.equal(P.depositPath(140, 'a.png', 'autre'), '/api/v3/ui/threads/140/attachments?name=a.png');
});

cas('read display preference: inline, large, or null', () => {
  assert.equal(P.readDisplay({ display: 'large' }), 'large');
  assert.equal(P.readDisplay({ display: 'inline' }), 'inline');
  assert.equal(P.readDisplay({ display: null }), null);
  assert.equal(P.readDisplay(null), null);
});

if (failures) { console.error(`${failures}/${n} cases failed`); process.exit(1); }
console.log(`${n} cases, all green`);
