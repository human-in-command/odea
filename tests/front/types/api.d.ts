
// Outside web/ so shipped ES modules stay bundler-free; sync with server/api/openapi.v3.yaml.

// Minimal browser-global surfaces for pure modules so tsconfig stays ES2022-only without DOM lib.
declare global {
  class URLSearchParams {
    constructor(init?: Record<string, string> | string);
    set(name: string, value: string): void;
    toString(): string;
  }

  function setTimeout(handler: () => void, timeout?: number): number;

  function setInterval(handler: () => void, timeout?: number): number;
  function clearInterval(handle?: unknown): void;

  const performance: { now(): number };

  class AbortController {
    constructor();
    signal: { aborted: boolean };
    abort(): void;
  }

  function clearTimeout(handle?: number | null): void;

  class TextEncoder {
    constructor();
    encode(text: string): Uint8Array;
  }
  class TextDecoder {
    constructor(label?: string);
    decode(bytes: Uint8Array): string;
  }

  class URL {
    constructor(url: string);
    origin: string;
    pathname: string;
    search: string;
    hash: string;
  }

  function atob(data: string): string;
  function btoa(data: string): string;
}

export interface PendingFile {
  file: File;
  name: string;
  isSketch?: boolean;
}

export type BillingTier = 'free' | 'paid' | 'local';

/** Canonical reasons a quota measure cannot be read (mirrors shared/apiv3/quota_read.go). */
export type QuotaReadCode =
  | 'unmeasured'
  | 'no_endpoint'
  | 'no_recent_rate_limit'
  | 'no_machine'
  | 'rate_limited'
  | 'auth_failed'
  | 'read_failed';

export interface QuotaReadable {
  state: 'yes' | 'no';
  code?: QuotaReadCode | null;
  reason?: string | null;
}

export interface QuotaMachine {
  id?: number | null;
  name?: string | null;
  seen_at?: string | null;
  error_code?: string | null;
  error?: string | null;
}

export interface QuotaWindow {
  level?: 'open' | 'warm' | 'warn' | 'blocked' | null;
  outdated?: boolean;
  scope: string;
  window: string;
  utilization: number | null;
  used: number | null;
  limit: number | null;
  unit: string;
  measured_at: string | null;
  resets_at: string | null;
}

export interface QuotaAccount {
  id: number;
  provider: string;
  label: string | null;
  billing_tier: BillingTier;
  primary_scope: string | null;
  suspended?: boolean;
  manual_only?: boolean;
  quota_readable: QuotaReadable | null;
  machines: QuotaMachine[];
  quotas: QuotaWindow[];
}

export interface UISessionUsage {
  input: number | null;
  output: number | null;
  cache_read: number | null;
  cache_write: number | null;
  tokens: number | null;
  requests: number | null;
  estimated_cost_usd?: number | null;
}

export type UISessionMetrics = import('./api.generated.js').Apiv3SessionMetricsView;

export type UISessionRow = import('./api.generated.js').SessionUiSessionItem;

// Aliases over generated Go types (api.generated.d.ts via odea-webcontract) kept for existing imports.
type Generated = import('./api.generated.js').Routes;

export type UsagePayload = Generated['GET /api/v3/ui/usage'];

export type UIUsageSessionRow = UsagePayload['sessions'][number];

export type QuotaDelta = import('./api.generated.js').DomainAccountQuotaDelta;

export type CacheGapBucket = import('./api.generated.js').DomainCacheGapBucket;

export type SessionCacheEfficiency = import('./api.generated.js').DomainSessionCacheEfficiency;

export type ToolCacheEfficiency = import('./api.generated.js').DomainToolCacheEfficiency;

export type WarmHibernateSettings = Generated['GET /api/v3/ui/settings/auto-handoff'];

export interface ConductTotals {
  reminded: number;
  followed: number;
  ignored: number;
  blocked: number;
  follow_rate: number | null;
}

export interface ConductRuleStats extends ConductTotals {
  rule: string;
}

export interface ConductAgentStats extends ConductTotals {
  agent_id: number;
  agent_handle: string;
}

export interface ConductWindowReport {
  days: number;
  totals: ConductTotals;
  by_rule: ConductRuleStats[];
  by_agent: ConductAgentStats[];
}

export interface AdminConductTelemetry {
  window_7d: ConductWindowReport;
  window_30d: ConductWindowReport;
}

/** Command usage counters by outcome: a refusal is neither a failure nor a success. */
export interface CommandUsageTotals {
  uses: number;
  refused: number;
  errors: number;
  failure_rate: number | null;
}

export interface CommandError {
  error: string;
  uses: number;
}

/** One command over a window; the durations cover the runs that worked. */
export interface CommandStats extends CommandUsageTotals {
  command: string;
  top_errors: CommandError[];
  p50_ms: number | null;
  p95_ms: number | null;
}

export interface CommandAgentStats extends CommandUsageTotals {
  agent_id: number;
  agent_handle: string;
}

export interface CommandUsageWindow {
  days: number;
  totals: CommandUsageTotals;
  by_command: CommandStats[];
  by_agent: CommandAgentStats[];
}

export interface AdminCommandsTelemetry {
  window_7d: CommandUsageWindow;
  window_30d: CommandUsageWindow;
}

export interface CapabilityDeclaration {
  kind?: string | null;
  state?: string | null;
  reason?: string | null;
  reason_code?: string | null;
}

export interface MachineRepository {
  key?: string | null;
  name?: string | null;
  path?: string | null;
  tools?: string[];
  checked?: boolean;
  ignored?: boolean;
}

export interface MachineChoiceBody {
  kind: 'tool' | 'root' | 'repository';
  key: string;
}
