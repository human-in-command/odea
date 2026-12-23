// @ts-check
// The request of the 1-1 thread a double click on a session opens (DOM-free). The thread
// invites the session itself through `participants`, by its address: `handle#code`, or the
// handle when the session has no code. The server does not read an `agent` field here.

/**
 * The body of `POST /api/v3/ui/threads` for a 1-1 thread with one session.
 * @param {string} subject
 * @param {string} address the session's address (`handle#code`, or the handle without code)
 * @returns {{ subject: string, participants: string[] }}
 */
export function oneToOneRequest(subject, address) {
  return { subject: subject, participants: [address] };
}
