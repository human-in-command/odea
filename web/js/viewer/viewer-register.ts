import { doSessionName } from '../core/core.ts';
import { mergeImages } from './viewer-pure.ts';
import type { ViewerImage } from './viewer-pure.ts';
import type { Identity } from '../core/core-ident.ts';

const register: Map<number | string, ViewerImage[]> = new Map();

export function imageAuthor(p: ViewerImage): string {
  return p.auteur ? doSessionName(p.auteur as Identity | string) : '';
}

export function recordImages(tid: number | string, attachments: Array<Partial<ViewerImage>>): void {
  register.set(tid, mergeImages(register.get(tid), attachments));
}

export function knownImages(tid: number | string): ViewerImage[] | undefined {
  return register.get(tid);
}
