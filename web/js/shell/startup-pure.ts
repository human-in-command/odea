export type SessionAnswer = {
  authenticated?: boolean;
};

export function leave(
  readSession: () => Promise<SessionAnswer>,
  readForYou: () => Promise<unknown>,
): { session: Promise<SessionAnswer>; pourToi: Promise<unknown> } {
  const forYou = readForYou();
  const session = readSession();
  // Prevent unhandled rejection if session fails first (401).
  forYou.catch(() => {});
  return { session, pourToi: forYou };
}

export async function startUp(
  readSession: () => Promise<SessionAnswer>,
  readForYou: () => Promise<unknown>,
  open?: ((answer: SessionAnswer, pourToi: Promise<unknown>) => void) | null,
): Promise<SessionAnswer> {
  const { session, pourToi: forYou } = leave(readSession, readForYou);
  const answer = await session;
  if (answer.authenticated && open) open(answer, forYou);
  return answer;
}
