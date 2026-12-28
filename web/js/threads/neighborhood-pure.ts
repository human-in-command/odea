type HoverLink = {
  source: string|{id: string};
  target: string|{id: string};
};

const isThread = (id: string): boolean => typeof id === 'string' && id.startsWith('t:');

export function hoverNeighborhood(id: string, links: HoverLink[]): {noeuds: Set<string>, liens: Set<HoverLink>} {
  const ident = (x: string|{id: string}): string => (x && typeof x === 'object' ? x.id : x as string);
  const nodeList = new Set([id]);
  const highlighted: Set<HoverLink> = new Set();
  const threads = new Set([id]);
  if (!isThread(id)) {
    for (const l of links) {
      if (ident(l.source) === id) threads.add(ident(l.target));
      else if (ident(l.target) === id) threads.add(ident(l.source));
    }
  }
  for (const l of links) {
    const s = ident(l.source); const t = ident(l.target);
    const must = isThread(id) ? (s === id || t === id) : (threads.has(s) || threads.has(t));
    if (!must) continue;
    highlighted.add(l);
    nodeList.add(s); nodeList.add(t);
  }
  return { noeuds: nodeList, liens: highlighted };
}
