import { test } from 'node:test';
import assert from 'node:assert/strict';

const sent = [];
const answer = { id: 7, version: 3, state: 'draft', validated_version: 2, documents: { guide: { id: 12 }, old: { id: 13 } }, crews: [],
  structure: { name: 'Support', purpose: 'Help.', plan: { seats: [], threads: [{ key: 'talk', documents: ['guide'] }] } } };
globalThis.location = { pathname: '/', search: '', hash: '' };
globalThis.fetch = async (path, options) => {
  sent.push({ method: options.method, path: path.split('?')[0], body: options.body && JSON.parse(options.body) });
  const body = path.split('?')[0].endsWith('/structures') && options.method === 'GET' ? { structures: [{ id: 7 }] } : answer;
  return { ok: true, status: 200, headers: new Headers(), json: async () => body, text: async () => JSON.stringify(body) };
};
const { source } = await import('../../../web/js/structures/structure-source.ts');

test('the screen reads the first structure of the list', async () => {
  const view = await source.load();
  assert.deepEqual([view.id, view.version, view.state, view.validated_version], [7, 3, 'draft', 2]);
  assert.equal(view.holders, undefined);
  assert.deepEqual(sent.map((call) => call.path), ['/api/v3/ui/structures', '/api/v3/ui/structures/7']);
});

test('saving sends the version read and the documents the plan still names', async () => {
  const view = await source.load();
  await source.save(view);
  const save = sent.at(-1);
  assert.equal(save.path, '/api/v3/ui/structures/7/versions');
  assert.equal(save.body.base_version, 3);
  assert.deepEqual(save.body.documents, { guide: 12 });
  await source.validate(view);
  assert.deepEqual(sent.at(-1).body, { validated_version: 2 });
  assert.equal(sent.at(-1).path, '/api/v3/ui/structures/7/versions/3/validate');
});
