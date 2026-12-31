export type TextKind = 'role' | 'subject' | 'message';
export type Say = (key: string, params?: Record<string, string>) => string;

const pick = (list: string, mark: number): string => {
  const items = list.split('|');
  return items[mark % items.length];
};

export function fingerprint(text: string): number {
  let hash = 2166136261;
  for (let at = 0; at < text.length; at++) hash = Math.imul(hash ^ text.charCodeAt(at), 16777619) >>> 0;
  return hash;
}

export function inventedText(kind: TextKind, real: string, say: Say): string {
  const mark = fingerprint(real);
  if (kind === 'message') return pick(say('names.invented_messages'), mark);
  return say('names.invented_title', { task: pick(say('names.invented_tasks'), mark),
    topic: pick(say('names.invented_topics'), Math.floor(mark / 97)) });
}
