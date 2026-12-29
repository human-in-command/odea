// Minimal browser-global surfaces for pure modules so tsconfig stays ES2022-only without DOM lib.
declare class URLSearchParams {
  constructor(init?: Record<string, string> | string);
  set(name: string, value: string): void;
  toString(): string;
}

declare function setTimeout(handler: () => void, timeout?: number): number;

declare function setInterval(handler: () => void, timeout?: number): number;
declare function clearInterval(handle?: unknown): void;

declare const performance: { now(): number };

declare class AbortController {
  constructor();
  signal: { aborted: boolean };
  abort(): void;
}

declare function clearTimeout(handle?: number | null): void;

declare class TextEncoder {
  constructor();
  encode(text: string): Uint8Array;
}
declare class TextDecoder {
  constructor(label?: string);
  decode(bytes: Uint8Array): string;
}

declare class URL {
  constructor(url: string);
  origin: string;
  pathname: string;
  search: string;
  hash: string;
}

declare function atob(data: string): string;
declare function btoa(data: string): string;
