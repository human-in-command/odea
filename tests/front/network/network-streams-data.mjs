// The island used by the streams, tiers and stability tests, copied here so they depend on nothing
// outside the repository. Session 0 launched the sessions 1, 2, 4 and 5; 1-2-3 and 4-5 are two
// streams of local pairs; 6 sits in two wide threads across both streams; 7 only speaks with a human.
export const SESSIONS = [
  { id: 0, code: 'r0', spawnParentCode: null },
  { id: 1, code: 'a1', spawnParentCode: 'r0' },
  { id: 2, code: 'a2', spawnParentCode: 'r0' },
  { id: 3, code: 'a3', spawnParentCode: 'a2' },
  { id: 4, code: 'b1', spawnParentCode: 'r0' },
  { id: 5, code: 'b2', spawnParentCode: 'r0' },
  { id: 6, code: 'x1', spawnParentCode: null },
  { id: 7, code: 'h1', spawnParentCode: null },
];

export const THREADS = [
  { id: 't1', memberIds: [1, 2] },
  { id: 't2', memberIds: [2, 3] },
  { id: 't3', memberIds: [4, 5] },
  { id: 't4', memberIds: [0, 6, 3, 4] },
  { id: 't5', memberIds: [0, 6, 5, 1] },
  { id: 't6', memberIds: [0, 1, 2, 3, 4, 5, 6] },
  { id: 't7', memberIds: [7], humanCount: 1 },
];
