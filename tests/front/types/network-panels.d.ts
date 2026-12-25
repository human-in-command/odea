
// Outside web/ so web/js/network/network-panels.js stays within its line cap.

import type {
  Apiv3PulseAgentItem, Apiv3PulseSession, UiOverviewSession, UiOverviewThread, UiOverviewWindow,
} from './api.generated.js';
import type { CockpitState } from '../../../web/js/network/network-cockpit-pure.js';
import type { relayedText } from '../../../web/js/network/network-facts.js';
import type { humLabel } from '../../../web/js/network/network-names.js';
import type { oneProposeForOne } from '../../../web/js/network/network-one-to-one.js';
import type {
  filteredOverview, getNetworkLayers, threadLiveliness,
} from '../../../web/js/network/network-view-state.js';
import type { readSessions, terminateStrip } from '../../../web/js/sessions/session-actions.js';
import type { ActionSession } from '../../../web/js/sessions/session-actions-core.js';

export type {
  ActionSession, CockpitState,
  UiOverviewSession as OverviewSession, UiOverviewThread as OverviewThread,
  UiOverviewWindow as OverviewWindow,
  Apiv3PulseAgentItem as PulseAgent, Apiv3PulseSession as PulseSession,
};

export type PulseLine = { a: Apiv3PulseAgentItem; s: Apiv3PulseSession };

export type UiSession = NonNullable<ReturnType<Awaited<ReturnType<typeof readSessions>>['parId']['get']>>;

export type StripSheet = { sid: number; el: ReturnType<typeof terminateStrip> };

export interface PanelsCtx {
  periodLabel: () => string;
  getShowTerminated: () => boolean;
  terminatedFilter: (hidden: number, shown: boolean, cls: string) => HTMLElement | null;
  recentsText: (n: number) => string | null;
  recentsMark: (n: number) => HTMLElement | null;
  humLabel: typeof humLabel;
  relayedText: typeof relayedText;
  humanHl: (handle: string | null) => void;
  hlSession: (code: string | null) => void;
  hlThread: (id: number | null) => void;
  openOvSheet: (id: number) => void;
  openOvSessionSheet: (sid: number | null | undefined) => void;
  doOpenDrawer: (what: string) => void;
  threadLiveliness: typeof threadLiveliness;
  filteredOverview: typeof filteredOverview;
  getCockpitState: () => CockpitState;
  setCockpitState: (next: CockpitState) => void;
  getNetworkLayers: typeof getNetworkLayers;
  setNetworkLayer: (key: string, value: boolean) => void;
  collapseSharingCockpit: (focusHandle?: boolean) => void;
  getOvSessSel: () => number | null;
  clearSessSel: () => void;
  getOvThreadSel: () => number | null;
  clearThreadSel: () => void;
  getOvSessUi: () => UiSession | null;
  getStripSheet: () => StripSheet | null;
  setStripSheet: (next: StripSheet | null) => void;
  redrawThreadsPanel: () => void;
  oneProposeForOne: typeof oneProposeForOne;
}
