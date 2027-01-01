export function memoryStorage(entries = []) {
  const map = new Map(entries);
  return {
    getItem: (key) => (map.has(key) ? map.get(key) : null),
    setItem: (key, value) => map.set(key, String(value)),
    removeItem: (key) => map.delete(key),
  };
}

export const refusal = (status, body = {}) => Object.assign(new Error(body.why || 'refused'), { status, body });

export function simulatedServer() {
  const calls = [];
  const planned = [];
  let held = null;

  async function answer(call) {
    calls.push(call);
    const next = planned.shift() ?? { reply: {} };
    if (next.delayed) await next.delayed;
    if (next.refuse) throw next.refuse;
    return next.reply;
  }

  return {
    calls,
    answer,
    reply(reply) { planned.push({ reply }); },
    refuse(status, body) { planned.push({ refuse: refusal(status, body) }); },
    delay(reply) {
      planned.push({ reply, delayed: new Promise((resolve) => { held = resolve; }) });
    },
    delayRefusal(status, body) {
      planned.push({ refuse: refusal(status, body), delayed: new Promise((resolve) => { held = resolve; }) });
    },
    release() { held(); },
    take() { return calls.splice(0); },
  };
}

export async function playStory(steps) {
  const world = {};
  for (const step of steps) {
    await step.gesture(world);
    if (step.expect) step.expect(world);
  }
  return world;
}
