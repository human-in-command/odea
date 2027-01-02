// Hardcoded server permission matrix (#1741): kept separate from guest-page-pure.ts to avoid circular testing.
import { describe, test } from 'node:test';
import assert from 'node:assert/strict';
import { execFile } from 'node:child_process';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { attachmentShown, callAllowed, guestPageView, routeKey, systemLineKey } from '../../../web/guest/guest-page-pure.ts';
import { TEXTS as FR } from '../../../web/js/i18n/locales/fr/gateway-pure.ts';
import { TEXTS as EN } from '../../../web/js/i18n/locales/en/gateway-pure.ts';

const ME = 'GET /me';
const ACTIVATE = 'POST /activate';
const THREAD = 'GET /thread';
const DOCUMENT = 'GET /documents/{id}';
const FILE = 'GET /attachments/{id}';
const WAIT = 'GET /wait';
const MESSAGE = 'POST /messages';
const ASK = 'POST /ask';
const DEPOSIT = 'POST /documents';

const MATRIX = {
  read_write: [THREAD, DOCUMENT, FILE, WAIT, MESSAGE, ASK, DEPOSIT],
  read_only: [THREAD, DOCUMENT, FILE, WAIT],
  write_only: [MESSAGE, ASK, DEPOSIT],
  read_ask: [THREAD, DOCUMENT, FILE, WAIT, ASK],
};
const ALLOWED = {
  read_write: ['read', 'write', 'ask', 'deposit a document', 'wait'],
  read_only: ['read', 'wait'],
  write_only: ['write', 'ask', 'deposit a document'],
  read_ask: ['read', 'ask', 'wait'],
};

test('the page keys calls by method, path without query, and document id', () => {
  assert.equal(routeKey('get', '/thread?after=12'), 'GET /thread');
  assert.equal(routeKey('GET', '/documents/42'), 'GET /documents/{id}');
  assert.equal(routeKey('POST', '/documents'), 'POST /documents');
  assert.equal(callAllowed(['GET /thread'], 'GET', '/thread?after=0'), true);
  assert.equal(callAllowed(['GET /thread'], 'POST', '/messages'), false);
});

test('a file is a call of its own, opened by the right to read', () => {
  assert.equal(routeKey('GET', '/attachments/7'), FILE);
  assert.equal(callAllowed(guestPageView({ permissions: 'read_only' }).calls, 'GET', '/attachments/7'), true);
  assert.equal(callAllowed(guestPageView({ permissions: 'write_only' }).calls, 'GET', '/attachments/7'), false);
});

test('only an image opens in the page, any other file is downloaded', () => {
  assert.equal(attachmentShown({ id: 1, content_type: 'image/png', image: true }), 'image');
  assert.equal(attachmentShown({ id: 2, content_type: 'text/plain; charset=utf-8', image: false }), 'download');
});

test('the file sentences are in both catalogues and name the file', () => {
  for (const key of ['guest.attachment_download', 'guest.attachment_failed']) {
    for (const text of [FR[key], EN[key]]) assert.match(text, /\{name\}/, key);
    assert.notEqual(FR[key], EN[key], `${key} is translated`);
  }
});

test('each known mode shows what its rights allow, and nothing more', () => {
  const expect = {
    read_write: { read: true, wait: true, write: true, deposit: true, ask: true, notice: '' },
    read_only: { read: true, wait: true, write: false, deposit: false, ask: false, notice: 'guest.notice_read_only' },
    write_only: { read: false, wait: false, write: true, deposit: true, ask: true, notice: 'guest.notice_write_only' },
    read_ask: { read: true, wait: true, write: false, deposit: false, ask: true, notice: 'guest.notice_read_ask' },
  };
  for (const [mode, want] of Object.entries(expect)) {
    for (const closed of [false, true]) {
      const v = guestPageView({ permissions: mode, allowed: ALLOWED[mode], closed });
      const got = { read: v.read, wait: v.wait, write: v.write, deposit: v.deposit, ask: v.ask, notice: v.notice };
      assert.deepEqual(got, want, `${mode} (closed: ${closed})`);
      assert.equal(v.writeEnabled, want.write && !closed, `${mode} write enabled`);
      assert.equal(v.depositEnabled, want.deposit && !closed, `${mode} deposit enabled`);
      assert.equal(v.askEnabled, want.ask && !closed, `${mode} ask enabled`);
    }
  }
});

test('no mode lets the page call a route its rights refuse, open or closed thread', () => {
  for (const mode of Object.keys(MATRIX)) {
    for (const closed of [false, true]) {
      const v = guestPageView({ permissions: mode, closed });
      for (const route of v.calls) {
        if (route === ME || route === ACTIVATE) continue;
        assert.ok(MATRIX[mode].includes(route), `${mode} may not call ${route}`);
      }
      for (const route of MATRIX[mode]) {
        assert.ok(v.calls.includes(route), `${mode} should call ${route}`);
      }
    }
  }
});

test('a mode the page does not know follows allowed, and shows one sentence without it', () => {
  const followed = guestPageView({ permissions: 'future_mode', allowed: ['read', 'wait'] });
  assert.equal(followed.read, true);
  assert.equal(followed.wait, true);
  assert.equal(followed.write, false);
  assert.deepEqual(followed.calls.slice().sort(), [ACTIVATE, ME, THREAD, DOCUMENT, FILE, WAIT].sort());

  const nothing = guestPageView({ permissions: 'future_mode' });
  assert.deepEqual(nothing.calls.slice().sort(), [ACTIVATE, ME].sort());
  assert.equal(nothing.notice, 'guest.notice_unknown');
  assert.equal(nothing.read, false);
  assert.equal(nothing.write, false);

  const emptyList = guestPageView({ permissions: 'read_write', allowed: ['weird'] });
  assert.equal(emptyList.read, false);
  assert.equal(emptyList.notice, 'guest.notice_unknown');
});

test('rights not read yet show no sentence about the link, and call only the metadata', () => {
  const v = guestPageView({});
  assert.equal(v.pending, true);
  assert.equal(v.notice, '');
  assert.deepEqual(v.calls.slice().sort(), [ACTIVATE, ME].sort());
  assert.equal(guestPageView({ permissions: 'read_only' }).pending, false);
});

test('a known mode without allowed uses its matrix, as after a reload', () => {
  const v = guestPageView({ permissions: 'read_only', allowed: null });
  assert.equal(v.read, true);
  assert.equal(v.write, false);
});

test('the help lists only what the guest may do', () => {
  assert.deepEqual(guestPageView({ permissions: 'read_only' }).helpKeys, ['guest.help_can_read']);
  assert.deepEqual(guestPageView({ permissions: 'write_only' }).helpKeys,
    ['guest.help_can_write', 'guest.help_can_deposit', 'guest.help_can_ask']);
  assert.deepEqual(guestPageView({ permissions: 'read_ask' }).helpKeys, ['guest.help_can_read', 'guest.help_can_ask']);
});

test('a system line of a closed event reads its sentence; any other event reads its content', () => {
  assert.equal(systemLineKey('joined'), 'guest.event_joined');
  assert.equal(systemLineKey('left'), 'guest.event_left');
  assert.equal(systemLineKey('closed'), 'guest.event_closed');
  assert.equal(systemLineKey('reopened'), 'guest.event_reopened');
  for (const other of [undefined, '', 'invited', 'an_event_of_tomorrow', 'constructor', 'Joined']) {
    assert.equal(systemLineKey(other), '', `${other} is not a closed event`);
  }
});

test('each event has its sentence in both catalogues, and no sentence names a person', () => {
  for (const event of ['joined', 'left', 'closed', 'reopened']) {
    const key = systemLineKey(event);
    assert.ok(FR[key], `${key} in French`);
    assert.ok(EN[key], `${key} in English`);
    assert.notEqual(FR[key], EN[key], `${key} is translated`);
    for (const text of [FR[key], EN[key]]) {
      assert.doesNotMatch(text, /[@#]/, `${key} names no one`);
    }
  }
  assert.equal(EN['guest.event_joined'], 'A participant joined the thread.');
  assert.equal(FR['guest.event_closed'], 'Fil fermé.');
});

describe('guest page in isolated processes', { concurrency: 4 }, () => {
  test('a message with three files shows all three, the image included', async () => {
    const result = await runCase({ name: 'three files', mode: 'read_only', closed: false, sends: [],
      messages: [{ id: 1, author: 'Owner', kind: 'human', at: '2026-12-01T10:00:00Z', content: 'Bonjour',
        attachments: [
          { id: 11, name: 'plan.pdf', content_type: 'application/pdf', image: false },
          { id: 12, name: 'notes.txt', content_type: 'text/plain; charset=utf-8', image: false },
          { id: 13, name: 'photo.png', content_type: 'image/png', image: true },
        ] }] });
    assert.equal(result.filesShown, 3, 'every file of the message is shown');
  });

  test('the page never sends a route its rights refuse, when it runs in a browser-like page', async () => {
    const cases = [
      { name: 'read_write', mode: 'read_write', closed: false, sends: ['text', 'deposit', 'question'],
        expectSent: ['POST /messages', 'POST /documents', 'POST /ask'] },
      { name: 'read_write closed', mode: 'read_write', closed: true, sends: ['text', 'deposit', 'question'],
        expectSent: [] },
      { name: 'read_only', mode: 'read_only', closed: false, sends: ['text', 'deposit', 'question'], expectSent: [] },
      { name: 'write_only', mode: 'write_only', closed: false, sends: ['text', 'deposit', 'question'],
        expectSent: ['POST /messages', 'POST /documents', 'POST /ask'] },
      { name: 'read_ask', mode: 'read_ask', closed: false, sends: ['text', 'deposit', 'question'], expectSent: ['POST /ask'] },
      { name: 'read_ask closed', mode: 'read_ask', closed: true, sends: ['text', 'deposit', 'question'], expectSent: [] },
    ];
    const results = await Promise.all(cases.map(runCase));
    for (const [i, c] of cases.entries()) {
      const result = results[i];
      const refused = result.calls.filter((r) => !MATRIX[c.mode].includes(r) && r !== ME);
      assert.deepEqual(refused, [], `${c.name}: calls the server refused`);
      assert.equal(result.refusals, 0, `${c.name}: refusals received`);
      assert.deepEqual(result.sent, c.expectSent, `${c.name}: the sends`);
      if (c.mode === 'write_only') assert.equal(result.calls.includes(THREAD), false, `${c.name}: no thread read`);
      for (const form of ['deposit', 'question']) {
        if (result.formBar[form]) {
          assert.equal(result.formBar[form].hiddenWhileOpen, true, `${c.name}: the bar hides while ${form} is open`);
          assert.equal(result.formBar[form].backAfterSend, true, `${c.name}: the bar comes back after ${form}`);
        }
      }
      if (c.mode === 'write_only') assert.ok(!result.calls.includes(THREAD), 'write_only never reads the thread');
    }
  });

  test('a deposit confirms itself on every access that sends one, write-only included', async () => {
    // Write-only cannot read the thread back, so deposit confirmation must show in statusLine.
    const result = await runCase({ name: 'write_only deposit', mode: 'write_only', closed: false,
      sends: ['deposit'] });
    assert.deepEqual(result.sent, ['POST /documents'], 'the deposit is sent');
    assert.equal(result.statusLine, 'Document déposé dans le fil.', 'the deposit says it went in');
  });

  test('a write-only guest learns that the thread is closed at the first refused send', async () => {
    const result = await runCase({ name: 'write_only closes', mode: 'write_only', closed: undefined,
      sends: ['text'], closeOnSend: true });
    assert.equal(result.calls.includes(THREAD), false, 'no thread is read');
    assert.equal(result.text, 'bonjour', 'the typed text stays in place');
    assert.equal(result.textDisabled, true, 'the writing area is disabled');
    assert.equal(result.composeError, 'The thread is closed.', 'the reason is shown');
  });

  test('a refused wait re-reads the rights once, stops the loop and says why', async () => {
    const result = await runCase({ name: 'wait refused', mode: 'read_write', closed: false, sends: [],
      waitDenied: true });
    assert.equal(result.meCount, 2, 'the rights are read once more, not in a loop');
    assert.equal(result.calls.filter((r) => r === WAIT).length, 1, 'the wait is not retried');
    assert.equal(result.statusLine, 'Refused.', 'the reason is shown');
  });

  test('a failed read of the rights is not a link not recognized: the page waits and shows the thread', async () => {
    const result = await runCase({ name: 'me fails', mode: 'read_write', closed: false, sends: [],
      meFailures: ['503', 'network'] });
    assert.equal(result.noticeSeen, false, 'no sentence about the link at any moment');
    assert.equal(result.threadShown, true, 'the thread is shown once the rights are read');
    assert.ok(result.calls.includes(THREAD), 'the thread is read');
    assert.equal(result.meCount, 3, 'two failures, then the answer');
  });

  test('a rights change during a run redraws once: one more read of /gateway/me, no loop', async () => {
    const result = await runCase({ name: 'switch', mode: 'write_only', closed: false,
      sends: ['text'], switchTo: 'read_only' });
    assert.equal(result.refusals, 1, 'one refused send');
    assert.equal(result.meCount, 2, 'the rights are read again exactly once');
    assert.ok(result.calls.includes(THREAD), 'the thread is read once the rights allow it');
  });
});

const DRIVER = path.join(path.dirname(fileURLToPath(import.meta.url)), 'guest-page-driver.mjs');
let activeDrivers = 0;
const driverQueue = [];
function runCase(c) {
  return new Promise((resolve, reject) => {
    const start = () => {
      activeDrivers += 1;
      execFile(process.execPath, [DRIVER, JSON.stringify({ ...c, matrixOf: MATRIX })],
        { timeout: 20000 }, (err, stdout, stderr) => {
          activeDrivers -= 1;
          if (driverQueue.length) driverQueue.shift()();
          if (err) reject(new Error(`${c.name}: ${stderr || err.message}`));
          else resolve(JSON.parse(stdout.trim().split('\n').pop()));
        });
    };
    if (activeDrivers < 4) start();
    else driverQueue.push(start);
  });
}
