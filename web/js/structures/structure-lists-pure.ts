import { tn, tp } from '../i18n/i18n-pure.ts';
import { formatDateTime, formatHourMinute } from '../core/formats-pure.ts';
import type { WaitingChange } from './structure-waiting-pure.ts';
import type {
  StructureCrewJSON, StructuresStructureHistoryEntryJSON,
} from '../../../tests/front/types/api.generated.js';

export interface SeatedSession { id: number; code: string; display_name: string; repo: string; machine: string; state: string }
export type Crew = StructureCrewJSON & {
  waiting_change?: WaitingChange;
  seated?: Record<string, SeatedSession[] | null> | null;
  empty_seats?: number;
};
export type VersionEntry = StructuresStructureHistoryEntryJSON;

export const chosenCrew = (crews: readonly Crew[], id: number | null): Crew | undefined =>
  crews.find((crew) => crew.id === id) || crews[0];

export const newestFirst = (versions: readonly VersionEntry[]): VersionEntry[] =>
  [...versions].sort((one, other) => other.number - one.number);

export const agentCount = (crew: Crew): number => Object.values(crew.holders || {}).reduce((total, held) => total + held, 0);

export function writtenAt(createdAt: string, now: Date): string {
  const date = new Date(createdAt);
  return date.toDateString() === now.toDateString()
    ? tp('structures.today', { time: formatHourMinute(date) })
    : formatDateTime(date);
}

export function authorName(entry: VersionEntry): string {
  const { author } = entry;
  if (!author) return tp('structures.party_owner');
  return author.role ? `${author.agent}, ${author.role}` : author.agent;
}

export function listed(names: readonly string[]): string {
  const last = names[names.length - 1] || '';
  return names.length > 1 ? tp('structures.listed_and', { first: names.slice(0, -1).join(', '), last }) : last;
}

export function followedBy(version: number, crews: readonly Crew[]): string {
  const names = crews.filter((crew) => crew.version === version).map((crew) => crew.name);
  return names.length ? tp('structures.followed_by', { names: listed(names) }) : '';
}

export function crewLines(crew: Crew, repositories: Readonly<Record<number, string>>): string[] {
  const repository = crew.repository_id === undefined ? tp('structures.no_repository')
    : tp('structures.repository', { name: repositories[crew.repository_id] || '…' });
  return [
    `${tp('structures.version_line', { number: crew.version })} · ${repository}`,
    tn('structures.in_place', agentCount(crew)),
  ];
}
