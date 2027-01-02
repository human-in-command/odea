export type LayerStorage = {
  getItem: (key: string) => string | null;
  setItem: (key: string, value: string) => void;
  removeItem: (key: string) => void;
};

export const STRUCTURE_LAYER_KEY = 'odea.network.structures';
export const DEFAULT_STRUCTURE_LAYER = false;

export function normalizeStructureLayer(value: unknown): boolean {
  return value === true || value === '1' || value === 'true';
}

export function readStructureLayer(storage: LayerStorage | null | undefined): boolean {
  try {
    return normalizeStructureLayer(storage ? storage.getItem(STRUCTURE_LAYER_KEY) : null);
  } catch {
    return DEFAULT_STRUCTURE_LAYER;
  }
}

export function writeStructureLayer(storage: LayerStorage | null | undefined, on: unknown): boolean {
  try {
    if (!storage) return false;
    const next = normalizeStructureLayer(on);
    if (next) storage.setItem(STRUCTURE_LAYER_KEY, '1');
    else storage.removeItem(STRUCTURE_LAYER_KEY);
    return true;
  } catch {
    return false;
  }
}

export function structureLayerShown(on: boolean, phone: boolean): boolean {
  return on && !phone;
}

export function crewNameOf(thread: { crew?: { structure_name?: string | null } | null } | null | undefined): string {
  return thread?.crew?.structure_name || '';
}

export function seatNameOf(session: { structure_seat?: { name?: string | null } | null } | null | undefined): string {
  return session?.structure_seat?.name || '';
}

export function shownCrewName(
  thread: { crew?: { structure_name?: string | null } | null } | null | undefined,
  shown: boolean,
): string {
  return shown ? crewNameOf(thread) : '';
}

export function shownSeatName(
  session: { structure_seat?: { name?: string | null } | null } | null | undefined,
  shown: boolean,
): string {
  return shown ? seatNameOf(session) : '';
}
