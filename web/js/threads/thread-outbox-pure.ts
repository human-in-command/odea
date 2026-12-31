export type OutboxStorage = {
  getItem: (key: string) => string | null,
  setItem: (key: string, value: string) => void,
  removeItem: (key: string) => void,
};

const KEY = 'odea.unsent.';

export function createOutbox(storage: () => OutboxStorage) {
  const travelling = new Set<string>();

  function read(tid: number): Record<string, string> {
    try { return JSON.parse(storage().getItem(KEY + tid) || '{}') || {}; } catch (e) { return {}; }
  }

  function write(tid: number, held: Record<string, string>) {
    try {
      if (Object.keys(held).length) storage().setItem(KEY + tid, JSON.stringify(held));
      else storage().removeItem(KEY + tid);
    } catch (e) {}
  }

  return {
    hold(tid: number, id: string, content: string) {
      travelling.add(id);
      write(tid, { ...read(tid), [id]: content });
    },
    stranded(id: string) { travelling.delete(id); },
    release(tid: number, id: string) {
      travelling.delete(id);
      const held = read(tid);
      delete held[id];
      write(tid, held);
    },
    reclaim(tid: number): string[] {
      const held = read(tid);
      const lost = Object.keys(held).filter((id) => !travelling.has(id));
      const texts = lost.map((id) => held[id]);
      for (const id of lost) delete held[id];
      if (lost.length) write(tid, held);
      return texts;
    },
  };
}
