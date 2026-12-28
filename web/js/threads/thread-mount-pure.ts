type MountedThreadContext = {
  mountedTid: string|null|undefined;
  prevView: string|null|undefined;
  prevThreadId: number|string|null|undefined;
  nextThreadId: number|null;
};

export function shouldReloadMountedThread(c: MountedThreadContext): boolean {
  if (c.nextThreadId === null || c.nextThreadId === undefined) return true;
  const next = String(c.nextThreadId);
  const prev = c.prevThreadId === null || c.prevThreadId === undefined ? null : String(c.prevThreadId);
  const mounted = c.mountedTid === null || c.mountedTid === undefined ? null : String(c.mountedTid);
  return !(c.prevView === 'threads' && prev === next && mounted === next);
}
