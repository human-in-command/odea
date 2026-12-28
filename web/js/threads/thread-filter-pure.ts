type FilterThread<P = Record<string, unknown>> = {
  subject?: string|null;
  goal?: string|null;
  participants?: P[]|null;
};

export function normalizeQuery(text: unknown): string {
  return String(text == null ? '' : text)
    .normalize('NFD').replace(/[̀-ͯ]/g, '')
    .toLowerCase().replace(/\s+/g, ' ').trim();
}

function threadFields<P>(thread: FilterThread<P>, nameOf: (p: P) => string[]): string {
  const pieces = [thread.subject, thread.goal];
  for (const p of thread.participants || []) pieces.push(...nameOf(p));
  return normalizeQuery(pieces.filter((piece) => piece != null).join(' '));
}

export function filterThreads<P, T extends FilterThread<P>>(threads: T[], text: unknown, nameOf: (p: P) => string[]): T[] {
  const words = normalizeQuery(text).split(' ').filter(Boolean);
  if (!words.length) return threads;
  return threads.filter((thread) => {
    const fields = threadFields(thread, nameOf);
    return words.every((word) => fields.includes(word));
  });
}
