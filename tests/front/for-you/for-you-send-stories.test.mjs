import { test as nodeTest } from 'node:test';
import assert from 'node:assert/strict';
import { installDom } from './for-you-fake-dom.mjs';
import { makeStoryServer } from './for-you-story.mjs';

const { MESSAGE_MAX } = await import('../../../web/js/composer/message-length-pure.ts');

const TOO_LONG_TEXT = 'x'.repeat(MESSAGE_MAX + 1);

function posted(id, threadId, content) {
  return { status: 201, body: { message: { id, thread_id: threadId, kind: 'message', content } } };
}

function refusal(status, body) {
  return { status, body };
}

function makeStatus(dom) {
  const element = dom.makeEl('div');
  Object.defineProperty(element, 'firstChild', { get: () => element.children[0] || null });
  return element;
}

function errorLines(status) {
  return status.children.filter((child) => child.classList.contains('error-line'));
}

function story(name, prepared, run) {
  return nodeTest(name, async () => {
    const saved = {
      fetch: Object.getOwnPropertyDescriptor(globalThis, 'fetch'),
      addEventListener: Object.getOwnPropertyDescriptor(globalThis, 'addEventListener'),
      removeEventListener: Object.getOwnPropertyDescriptor(globalThis, 'removeEventListener'),
    };
    const { dom, restore } = installDom();
    globalThis.addEventListener ??= () => {};
    globalThis.removeEventListener ??= () => {};
    const store = new Map();
    globalThis.localStorage = {
      getItem: (key) => (store.has(key) ? store.get(key) : null),
      setItem: (key, value) => store.set(key, String(value)),
      removeItem: (key) => store.delete(key),
    };
    const { reopenApi } = await import('../../../web/js/core/core.ts');
    const { ptPost } = await import('../../../web/js/for-you/for-you-post.ts');
    reopenApi();
    const server = makeStoryServer(prepared);
    globalThis.fetch = server.fetch;
    try {
      await run({ ptPost, server, store, dom });
    } finally {
      if (saved.fetch) Object.defineProperty(globalThis, 'fetch', saved.fetch);
      else delete globalThis.fetch;
      if (saved.addEventListener) Object.defineProperty(globalThis, 'addEventListener', saved.addEventListener);
      else delete globalThis.addEventListener;
      if (saved.removeEventListener) Object.defineProperty(globalThis, 'removeEventListener', saved.removeEventListener);
      else delete globalThis.removeEventListener;
      restore();
    }
  });
}

story('an answer is sent: the right call leaves once and the thread is marked read',
  [posted(55, 7, 'Voici la réponse.')],
  async ({ ptPost, server, store, dom }) => {
    const status = makeStatus(dom);
    const errors = [];
    const result = await ptPost(7, 'Voici la réponse.', status, null, null, null, (e) => errors.push(e));
    assert.equal(server.calls.length, 1);
    const [call] = server.calls;
    assert.equal(call.method, 'POST');
    assert.equal(call.route, '/api/v3/ui/message');
    assert.deepEqual(call.body, { thread_id: 7, content: 'Voici la réponse.' });
    assert.equal(result.id, 55);
    assert.equal(errors.length, 0);
    assert.equal(errorLines(status).length, 0);
    assert.equal(JSON.parse(store.get('odea.vu'))['7'], 55);
  });

story('the server refuses: the error shows, then the text can be sent again and succeeds',
  [
    refusal(403, { error: 'forbidden', why: 'Le fil est fermé.', what_to_do: 'Demande au modérateur de l’ouvrir.' }),
    posted(56, 7, 'Texte corrigé.'),
  ],
  async ({ ptPost, server, store, dom }) => {
    const status = makeStatus(dom);
    const errors = [];
    const first = await ptPost(7, 'Texte initial.', status, null, null, null, (e) => errors.push(e));
    assert.equal(first, false);
    assert.equal(server.calls.length, 1);
    const lines = errorLines(status);
    assert.equal(lines.length, 1);
    assert.equal(lines[0].attrs.role, 'alert');
    assert.match(lines[0].textContent, /Le fil est fermé\./);
    assert.equal(errors.length, 1);
    assert.equal(errors[0].status, 403);
    assert.equal(store.has('odea.vu'), false);
    const second = await ptPost(7, 'Texte corrigé.', status, null, null, null, (e) => errors.push(e));
    assert.equal(server.calls.length, 2);
    assert.equal(server.calls[1].body.content, 'Texte corrigé.');
    assert.equal(second.id, 56);
    assert.equal(errors.length, 1);
    assert.equal(JSON.parse(store.get('odea.vu'))['7'], 56);
  });

story('a text that is too long never reaches the server',
  [],
  async ({ ptPost, server, dom }) => {
    const status = makeStatus(dom);
    const errors = [];
    const result = await ptPost(7, TOO_LONG_TEXT, status, null, null, null, (e) => errors.push(e));
    assert.equal(result, false);
    assert.equal(server.calls.length, 0);
    const lines = errorLines(status);
    assert.equal(lines.length, 1);
    assert.equal(lines[0].attrs.role, 'alert');
    assert.ok(lines[0].textContent.length > 0);
    assert.equal(errors.length, 0);
  });

story('a 401 shows no error line, but the caller is told',
  [refusal(401, { error: 'session_ended', why: 'Session terminée.' })],
  async ({ ptPost, server, dom }) => {
    const status = makeStatus(dom);
    const errors = [];
    const result = await ptPost(7, 'Salut.', status, null, null, null, (e) => errors.push(e));
    assert.equal(result, false);
    assert.equal(server.calls.length, 1);
    assert.equal(errorLines(status).length, 0);
    assert.equal(errors.length, 1);
    assert.equal(errors[0].status, 401);
  });

story('two answers are in flight and the replies arrive in reverse order',
  [
    { ...posted(71, 7, 'réponse un'), late: true },
    { ...posted(72, 9, 'réponse deux'), late: true },
  ],
  async ({ ptPost, server, store, dom }) => {
    const first = ptPost(7, 'Première réponse', makeStatus(dom));
    const second = ptPost(9, 'Deuxième réponse', makeStatus(dom));
    assert.equal(server.calls.length, 2);
    assert.equal(server.calls[0].body.thread_id, 7);
    assert.equal(server.calls[1].body.thread_id, 9);
    const bothSettled = Promise.allSettled([first, second]);
    server.release(1);
    const afterSecond = await Promise.race([first, second]);
    assert.ok(afterSecond);
    assert.equal(afterSecond.id, 72);
    assert.equal(afterSecond.content, 'réponse deux');
    server.release(0);
    await bothSettled;
    const outcomes = [await first, await second];
    assert.deepEqual(outcomes.map((m) => m.id), [71, 72]);
    assert.deepEqual(outcomes.map((m) => m.content), ['réponse un', 'réponse deux']);
    const seen = JSON.parse(store.get('odea.vu'));
    assert.equal(seen['7'], 71);
    assert.equal(seen['9'], 72);
  });
