export function simulatedServer(replies) {
  const queue = [...replies];
  const calls = [];
  return {
    calls,
    async request(method, path, body) {
      calls.push({ method, path, body });
      if (queue.length === 0) throw new Error(`no prepared reply for ${method} ${path}`);
      const next = queue.shift();
      if (next instanceof Error) throw next;
      return typeof next === 'function' ? next() : next;
    },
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
