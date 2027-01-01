export async function call(method, route, body, headers) {
  const res = await fetch(`${process.env.SCREENS_URL}${route}`, {
    method,
    headers: { ...headers, ...(body ? { 'Content-Type': 'application/json' } : {}) },
    body: body ? JSON.stringify(body) : undefined,
  });
  const text = await res.text();
  if (!res.ok) throw new Error(`${method} ${route}: ${res.status} ${text.slice(0, 400)}`);
  return text ? JSON.parse(text) : {};
}

export function collect(node, keep, found = []) {
  if (!node || typeof node !== 'object') return found;
  if (keep(node)) found.push(node);
  for (const child of Object.values(node)) collect(child, keep, found);
  return found;
}
