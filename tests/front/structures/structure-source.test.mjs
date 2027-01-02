import { after, before, test } from 'node:test';
import assert from 'node:assert/strict';

const sent = [];
const answer = { id: 7, version: 3, state: 'draft', validated_version: 2, documents: { guide: { id: 12 }, old: { id: 13 } }, crews: [],
  structure: { name: 'Support', purpose: 'Help.', plan: { seats: [], threads: [{ key: 'talk', documents: ['guide'] }] } } };
const kept = { fetch: globalThis.fetch, location: globalThis.location };
const served = async (path, options) => {
  sent.push({ method: options.method, path: path.split('?')[0], body: options.body && JSON.parse(options.body) });
  const body = path.split('?')[0].endsWith('/structures') && options.method === 'GET' ? { structures: [{ id: 7 }] } : answer;
  return { ok: true, status: 200, headers: new Headers(), json: async () => body, text: async () => JSON.stringify(body) };
};
before(() => Object.assign(globalThis, { fetch: served, location: { pathname: '/', search: '', hash: '' } }));
after(() => Object.assign(globalThis, kept));
const { source } = await import('../../../web/js/structures/structure-source.ts?real');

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

test('the read keeps the state and the reason of a request on the version shown', async () => {
  answer.request = { id: 2, state: 'refused', answer: { reason: 'Not now.', answered_at: '2020-01-01T00:00:00Z' } };
  assert.deepEqual((await source.load()).request, { state: 'refused', reason: 'Not now.' });
  delete answer.request;
  assert.equal((await source.load()).request, undefined);
});

test('unseating sends DELETE on the crew seat session route', async () => {
  await source.unseat(4, 'billing', 9);
  assert.deepEqual(sent.at(-1), { method: 'DELETE', path: '/api/v3/ui/crews/4/seats/billing/sessions/9', body: undefined });
});

test('figures asks the structure figures route for the chosen period', async () => {
  await source.figures(7, 30);
  assert.equal(sent.at(-1).method, 'GET');
  assert.equal(sent.at(-1).path, '/api/v3/ui/structures/7/figures');
});

test('fillCrew posts an empty body on the crew fill route and keeps the fill report', async () => {
  const fill = { crew_id: 4, seats: [{ seat: 'lead', seat_name: 'Lead', status: 'launched', machine: 'workstation', level: 'standard' }] };
  answer.fill = fill;
  const loaded = await source.fillCrew(4);
  assert.deepEqual(sent.at(-1), { method: 'POST', path: '/api/v3/ui/crews/4/fill', body: {} });
  assert.deepEqual(loaded.fill, fill);
  delete answer.fill;
  assert.equal((await source.fillCrew(4)).fill, undefined);
});

test('installCrew posts payload on the structure crews route and keeps fill report', async () => {
  const fill = { crew_id: 8, seats: [{ seat: 'lead', seat_name: 'Lead', status: 'launched', machine: 'workstation', level: 'standard' }] };
  answer.fill = fill;
  const loaded = await source.installCrew(7, { name: 'Shop', version: 2, mode: 'block', repository_id: 5 });
  assert.deepEqual(sent.at(-1), { method: 'POST', path: '/api/v3/ui/structures/7/crews', body: { name: 'Shop', version: 2, mode: 'block', repository_id: 5 } });
  assert.deepEqual(loaded.fill, fill);
  delete answer.fill;
  const plain = await source.installCrew(7, { name: 'Desk', version: 2, mode: 'observe' });
  assert.deepEqual(sent.at(-1), { method: 'POST', path: '/api/v3/ui/structures/7/crews', body: { name: 'Desk', version: 2, mode: 'observe' } });
  assert.equal(plain.fill, undefined);
});

test('crew dissolution routes read preview, post remove, delete waiting, and pass dissolve_only_crew on archive', async () => {
  await source.removalPreview(4);
  assert.deepEqual(sent.at(-1), { method: 'GET', path: '/api/v3/ui/crews/4/removal-preview', body: undefined });
  await source.removeCrew(4, { reason: 'Done', apply_now: false });
  assert.deepEqual(sent.at(-1), { method: 'POST', path: '/api/v3/ui/crews/4/remove', body: { reason: 'Done', apply_now: false } });
  await source.cancelWaiting(4);
  assert.deepEqual(sent.at(-1), { method: 'DELETE', path: '/api/v3/ui/crews/4/waiting', body: undefined });
  await source.archive(7, 'Replaced');
  assert.deepEqual(sent.at(-1), { method: 'POST', path: '/api/v3/ui/structures/7/archive', body: { reason: 'Replaced' } });
  await source.archive(7, 'Replaced', true);
  assert.deepEqual(sent.at(-1), { method: 'POST', path: '/api/v3/ui/structures/7/archive', body: { reason: 'Replaced', dissolve_only_crew: true } });
});

test('crew control routes post mode, pause, and resume with lift_absence', async () => {
  await source.switchMode(4, 'block');
  assert.deepEqual(sent.at(-1), { method: 'POST', path: '/api/v3/ui/crews/4/mode', body: { mode: 'block', reason: '' } });
  await source.pauseCrew(4);
  assert.deepEqual(sent.at(-1), { method: 'POST', path: '/api/v3/ui/crews/4/pause', body: {} });
  await source.resumeCrew(4, true);
  assert.deepEqual(sent.at(-1), { method: 'POST', path: '/api/v3/ui/crews/4/resume', body: { lift_absence: true } });
  await source.resumeCrew(4, false);
  assert.deepEqual(sent.at(-1), { method: 'POST', path: '/api/v3/ui/crews/4/resume', body: { lift_absence: false } });
});

test('crew replace, crew documents, list and versions(id) hit the expected routes', async () => {
  await source.list();
  assert.deepEqual(sent.at(-1), { method: 'GET', path: '/api/v3/ui/structures', body: undefined });
  await source.versions(9);
  assert.deepEqual(sent.at(-1), { method: 'GET', path: '/api/v3/ui/structures/9/versions', body: undefined });
  await source.replaceCrew(4, { structure_id: 9, version: 2, reason: 'Upgrade', apply_now: true });
  assert.deepEqual(sent.at(-1), { method: 'POST', path: '/api/v3/ui/crews/4/replace', body: { structure_id: 9, version: 2, reason: 'Upgrade', apply_now: true } });
  await source.setCrewDocuments(4, { guide: 42 });
  assert.deepEqual(sent.at(-1), { method: 'PUT', path: '/api/v3/ui/crews/4/documents', body: { documents: { guide: 42 } } });
  await source.setCrewDocuments(4, {});
  assert.deepEqual(sent.at(-1), { method: 'PUT', path: '/api/v3/ui/crews/4/documents', body: { documents: {} } });
});
