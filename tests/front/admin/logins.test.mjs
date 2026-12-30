
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const chemin = fileURLToPath(new URL(
  '../../../web/js/admin/logins-pure.ts', import.meta.url));
const P = await import(chemin);

let n = 0; let echecs = 0;
function cas(nom, f) {
  n += 1;
  try { f(); } catch (e) { echecs += 1; console.error(`FAIL: ${nom}\n  ${e.message}`); }
}

cas('code: at least 8 characters, free text, trimmed', () => {
  for (const ok of ['12345678', 'abcdefgh', 'Mot de passe !', 'été 2026', 'abc\tdefgh', 'x'.repeat(160), '🔑'.repeat(160)]) {
    assert.equal(P.codeMatches(ok), true, ok);
  }
  for (const ko of ['', '1234567', '  1234567  ', 'x'.repeat(161), 'abcdefg\n', null, undefined]) {
    assert.equal(P.codeMatches(ko), false, JSON.stringify(ko));
  }
});

cas('code: composed accents counted once (NFC)', () => {
  assert.equal(P.codeMatches('e\u0301te\u0301 2026'), true);
  // 9 code points typed, 7 characters once composed: refused
  assert.equal(P.codeMatches('e\u0301te\u0301 202'), false);
});

cas('code change: the form says what is missing, and only a complete one can be sent', () => {
  const cases = [
    ['', '', '', 'no_current'],
    ['old code 1', '', '', 'no_new'],
    ['old code 1', 'short', '', 'length'],
    ['old code 1', 'x'.repeat(161), '', 'length'],
    ['old code 1', '  old code 1  ', '', 'same'],
    ['été 2026', 'e\u0301te\u0301 2026', '', 'same'],
    ['old code 1', 'new code 2', '', 'no_confirm'],
    ['old code 1', 'new code 2', 'new code 3', 'differ'],
    ['old code 1', 'new code 2', 'new code 2', 'ready'],
  ];
  for (const [current, next, confirm, want] of cases) {
    assert.equal(P.codeChangeState(current, next, confirm), want, JSON.stringify([current, next, confirm]));
  }
});

cas('browser: name and OS, otherwise truncated raw text', () => {
  assert.equal(P.browserSummary('Mozilla/5.0 (X11; Linux x86_64; rv:131.0) Gecko/20100101 Firefox/131.0'),
    'Firefox 131 · Linux');
  assert.equal(P.browserSummary('Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Mobile/15E148 Safari/604.1'),
    'Safari 18 · iPhone');
  assert.equal(P.browserSummary('Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/129.0.0.0 Mobile Safari/537.36'),
    'Chrome 129 · Android');
  assert.equal(P.browserSummary('Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/129.0.0.0 Safari/537.36 Edg/129.0.0.0'),
    'Edge 129 · Windows');
  assert.equal(P.browserSummary('Mozilla/5.0 (Macintosh; Intel Mac OS X 14_6) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.6 Safari/605.1.15'),
    'Safari 17 · macOS');
  assert.equal(P.browserSummary('curl/8.5.0'), 'curl/8.5.0');
  assert.equal(P.browserSummary(''), 'navigateur inconnu');
  assert.equal(P.browserSummary('x'.repeat(100)).length, 40);
});

cas('line: succeeded, failed, new IP, unknown account', () => {
  const base = { id: 1, at: '2026-10-08T18:00:00.000000Z', ok: true, ip: '82.64.10.1', origin: 'public',
    browser: 'curl/8.5.0', new_ip: false, login: 'emma', display_name: 'Emma' };
  assert.deepEqual(P.loginLine(base), {
    status: 'réussie', ko: false, qui: 'Emma', origine: 'Internet', newAddress: false,
    ip: '82.64.10.1', navigateur: 'curl/8.5.0' });
  const r = P.loginLine({ ...base, ok: false, login: null, display_name: null, origin: 'lan' });
  assert.equal(r.status, 'échouée');
  assert.equal(r.ko, true);
  assert.equal(r.qui, 'compte non désigné');
  assert.equal(r.origine, 'réseau local');
  assert.equal(P.loginLine({ ...base, new_ip: true }).newAddress, true);
});

cas('alert: the "For you" text', () => {
  assert.equal(P.alertText({ ip: '82.64.10.1', origin: 'public', browser: 'curl/8.5.0' }),
    'Connexion depuis une adresse jamais vue : 82.64.10.1 (Internet), curl/8.5.0.');
});

cas('profile: the form says what is missing before anything is sent', () => {
  const initial = { displayName: 'Alice', email: 'alice@odea.example' };
  const form = (over) => ({ displayName: 'Alice', email: 'alice@odea.example', currentCode: '', ...over });
  const cases = [
    [form({}), 'unchanged'],
    [form({ displayName: '   ' }), 'no_name'],
    [form({ displayName: 'n'.repeat(101) }), 'name_length'],
    [form({ displayName: 'n'.repeat(100) }), 'ready'],
    [form({ displayName: 'Carol', currentCode: '' }), 'ready'],
    [form({ email: 'carol@odea' }), 'bad_email'],
    [form({ email: 'carol@@odea.example' }), 'bad_email'],
    [form({ email: 'carol@odea..example' }), 'bad_email'],
    [form({ email: 'carol dana@odea.example' }), 'bad_email'],
    [form({ email: 'carol@odea.example' }), 'no_current'],
    [form({ email: 'carol@odea.example', currentCode: '12345678' }), 'ready'],
    [form({ email: 'ALICE@odea.example' }), 'unchanged'],
  ];
  for (const [value, want] of cases) {
    assert.equal(P.profileChangeState(initial, value), want, JSON.stringify(value));
  }
});

cas('profile: only the changed fields are sent, the code only with a new address', () => {
  const initial = { displayName: 'Alice', email: 'alice@odea.example' };
  assert.deepEqual(P.profileBody(initial, { displayName: ' Carol ', email: 'alice@odea.example', currentCode: 'x' }),
    { display_name: 'Carol' });
  assert.deepEqual(P.profileBody(initial, { displayName: 'Alice', email: 'Carol@Odea.example', currentCode: '12345678' }),
    { email: 'carol@odea.example', current_code: '12345678' });
  assert.deepEqual(P.profileBody(initial, { displayName: 'Carol', email: 'carol@odea.example', currentCode: '12345678' }),
    { display_name: 'Carol', email: 'carol@odea.example', current_code: '12345678' });
  assert.deepEqual(P.profileBody(initial, { displayName: 'Alice', email: 'alice@odea.example', currentCode: '' }), {});
});

cas('browsers: current first, a session from before the record is an unknown browser', () => {
  const lines = P.browserLines([
    { id: 1, browser: '', ip: '', last_used_on: null, current: false },
    { id: 2, browser: 'curl/8.5.0', ip: '203.0.113.7', last_used_on: '2026-12-30', current: true },
  ]);
  assert.deepEqual(lines.map((line) => [line.id, line.name, line.current]),
    [[2, 'curl/8.5.0', true], [1, 'navigateur inconnu', false]]);
  assert.match(lines[0].detail, /^203\.0\.113\.7 · dernière utilisation .*30\/12$/);
  assert.equal(lines[1].detail, 'dernière utilisation inconnue');
});

console.log(`${n - echecs}/${n} cases`);
if (echecs) throw new Error(`${echecs} failure(s)`);
