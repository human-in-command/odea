// Node loader hook for the node tests of web/ modules: the page's absolute imports
// ("/static/js/...") are read from web/, as the server serves them.
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const WEB = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../../web');

export async function resolve(specifier, context, next) {
  if (specifier.startsWith('/static/')) {
    return next(pathToFileURL(path.join(WEB, specifier.slice('/static/'.length))).href, context);
  }
  return next(specifier, context);
}
