// A listening list is read for one thread only: applying it to another would misread missing sessions as ended.

export type ThreadListening<T> = { threadId: number; agents: T };

export function listeningFor<T>(list: ThreadListening<T> | null, shownId: number | null): T | null {
  return list && list.threadId === shownId ? list.agents : null;
}

/** Drops late replies arriving after the screen moved to another thread. */
export function keepListening<T>(previous: ThreadListening<T> | null, askedId: number, shownId: number | null, agents: T): ThreadListening<T> | null {
  return askedId === shownId ? { threadId: askedId, agents } : previous;
}

/** Key by sessionId, or handle when absent (handles hold '@', so they never collide). */
export function participantKey(handle: string, sessionId: number | null): string {
  return sessionId != null ? String(sessionId) : handle;
}

/** Participant joined after the request and is absent from the reply: unknown, not ended. */
export function joinedSinceRead(asked: ReadonlySet<string>, key: string, listed: boolean): boolean {
  return !listed && !asked.has(key);
}
