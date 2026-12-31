// Runs every scn_<screen>.mjs in each size, theme and language. See lib.mjs.
import { run } from './lib.mjs';

process.exit(await run());
