import type { Ground, Seat } from './network-circuit-places-pure.ts';
import { NO_REPOSITORY } from './network-g5-measures-pure.ts';
import type { Rim } from './network-g5-measures-pure.ts';

type Point = { x: number; y: number; z: number };
type Seats = Map<string, Ground>;

export interface CarriedView {
  seats?: Seats | null;
  rim?: Rim | null;
  camera?: { position: Point; target: Point; userMoved: boolean } | null;
  filter: string[];
  cut: number | null;
}

export interface Translation {
  project: (name: string) => string | null;
  key: (name: string) => string | null;
  person: (name: string) => string | null;
}

export type PackedView = Pick<CarriedView, 'camera' | 'filter' | 'cut'> & {
  seats: [string, Omit<Ground, 'seats'> & { seats: [string, Seat][] }][] | null;
  rim: { circle: number; faced: boolean; teams: [number | null, number][]; peers: [string, number][] } | null;
};

function renamed<V, W>(entries: Iterable<[string, V]>, name: (key: string) => string | null, change: (value: V) => W): [string, W][] {
  return [...entries].flatMap(([key, value]) => {
    const next = name(key);
    return next === null ? [] : [[next, change(value)] as [string, W]];
  });
}

export function packView(view: CarriedView, { project, key, person }: Translation): PackedView {
  const { rim } = view;
  return {
    camera: view.camera ?? null, filter: view.filter, cut: view.cut,
    seats: view.seats ? renamed(view.seats, (repo) => (repo === NO_REPOSITORY ? repo : project(repo)), (ground) => ({
      ...ground, seats: renamed(ground.seats, key, (seat) => ({ ...seat, team: key(seat.team) ?? '', tree: key(seat.tree) ?? '' })),
    })) : null,
    rim: rim ? { circle: rim.circle, faced: rim.faced, teams: [...rim.teams], peers: renamed(rim.peers, person, (angle) => angle) } : null,
  };
}

export function unpackView(packed: PackedView): CarriedView {
  const { rim } = packed;
  return {
    ...packed,
    seats: packed.seats && new Map(packed.seats.map(([repo, ground]) => [repo, { ...ground, seats: new Map(ground.seats) }])),
    rim: rim && { ...rim, teams: new Map(rim.teams), peers: new Map(rim.peers) },
  };
}
