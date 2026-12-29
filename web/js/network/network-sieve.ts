
export interface SieveState {
  memory: Map<string, number>;
  seated: Map<string, number>;
  armed: Map<string, number>;
  kept: Set<string> | null;
  shown: Map<string, number>;
  repos: Map<string, number>;
  decks: Map<string, number> | null;
  decksSig: string;
  chosen: Set<string> | null;
  t: number;
  veiling?: boolean;
}

export const sieve: SieveState = {
  memory: new Map(),
  seated: new Map(),
  armed: new Map(),
  kept: null,
  shown: new Map(),
  repos: new Map(),
  decks: null,
  decksSig: 'all',
  chosen: null,
  t: 0,
};

export function shownOf(id: string): number {
  const shown = sieve.shown.get(id);
  return shown !== undefined ? shown : (passes(id) ? 1 : 0);
}

export function passes(id: string): boolean { return !sieve.kept || sieve.kept.has(id); }

export function linkShown(l: { source: { id: string }; target: { id: string } }): number {
  if (!sieve.kept && !sieve.shown.size) return 1;
  return Math.min(shownOf(l.source.id), shownOf(l.target.id));
}

// Clear layer mask instead of visible=false so hidden spheres do not block raycasts.
export function veil(obj: { traverse: (fn: (o: { layers: { mask: number } }) => void) => void }, hidden: boolean) {
  obj.traverse((o) => { o.layers.mask = hidden ? 0 : 1; });
}
