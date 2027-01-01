import { tn, tp } from '../i18n/i18n-pure.ts';
import { formatDateTime, formatHourMinute } from '../core/formats-pure.ts';
import type {
  StructuresStructureCrewJSON, StructuresStructureHistoryEntryJSON,
} from '../../../tests/front/types/api.generated.js';

export type Crew = StructuresStructureCrewJSON;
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

export function followedBy(version: number, crews: readonly Crew[]): string {
  const names = crews.filter((crew) => crew.version === version).map((crew) => crew.name);
  const last = names.pop();
  if (last === undefined) return '';
  const listed = names.length ? tp('structures.listed_and', { first: names.join(', '), last }) : last;
  return tp('structures.followed_by', { names: listed });
}

export function crewLines(crew: Crew, repositories: Readonly<Record<number, string>>): string[] {
  const repository = crew.repository_id === undefined ? tp('structures.no_repository')
    : tp('structures.repository', { name: repositories[crew.repository_id] || '…' });
  return [
    `${tp('structures.version_line', { number: crew.version })} · ${repository}`,
    tn('structures.in_place', agentCount(crew)),
  ];
}
