export interface DeferFrame {
  due: boolean;
  userMoved: boolean;
}

// #2566: while a search holds no layout yet, nothing may draw; a framing skipped
// because the search will change the placement is due at arrival, done once,
// unless the user moved the camera between the mark and the arrival.
export const hostHiddenDuringSearch = (pending: boolean, hasLayout: boolean): boolean =>
  pending && !hasLayout;

export const markFramingDue = (userMoved: boolean): DeferFrame => ({ due: true, userMoved });

export const takeFramingDue = (frame: DeferFrame | null | undefined, userMovedNow: boolean): boolean =>
  !!frame && frame.due && frame.userMoved === userMovedNow;
