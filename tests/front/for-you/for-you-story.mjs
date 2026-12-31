export function makeStoryServer(prepared) {
  const replies = prepared.slice();
  const calls = [];
  const held = [];

  async function fetch(path, init) {
    const method = (init && init.method) || 'GET';
    const route = String(path).split('?')[0];
    const raw = init && init.body != null ? String(init.body) : null;
    calls.push({ method, route, body: raw == null ? null : JSON.parse(raw) });
    if (replies.length === 0) {
      return new Response(JSON.stringify({
        error: 'story_exhausted',
        why: `story server ran out of prepared replies for ${method} ${route}`,
      }), { status: 500, headers: { 'Content-Type': 'application/json' } });
    }
    const reply = replies.shift();
    const response = new Response(JSON.stringify(reply.body || {}), {
      status: reply.status,
      headers: { 'Content-Type': 'application/json' },
    });
    if (!reply.late) return response;
    return new Promise((resolve) => held.push({ call: calls.length - 1, resolve, response }));
  }

  function release(callIndex) {
    const entry = held.find((item) => item.call === callIndex);
    if (!entry) throw new Error(`story server: call ${callIndex} has no held reply`);
    held.splice(held.indexOf(entry), 1);
    entry.resolve(entry.response);
  }

  return { calls, fetch, release };
}
