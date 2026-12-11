// Writes brotli and gzip copies of the built JS and CSS next to them in
// admin/dist, at the highest levels: the panel serves the copy the browser
// accepts, so no request spends time compressing. Both formats come out
// byte for byte the same on every build, so CI's dist check stays stable.

import { readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { brotliCompressSync, constants, gzipSync } from 'node:zlib';

const dist = join(import.meta.dirname, '..', 'dist');
for (const name of readdirSync(dist)) {
    if (name.endsWith('.br') || name.endsWith('.gz')) rmSync(join(dist, name));
}
for (const name of readdirSync(dist)) {
    if (!/\.(js|css)$/.test(name)) continue;
    const data = readFileSync(join(dist, name));
    writeFileSync(join(dist, `${name}.br`), brotliCompressSync(data, { params: { [constants.BROTLI_PARAM_QUALITY]: 11, [constants.BROTLI_PARAM_SIZE_HINT]: data.length } }));
    // The gzip header names the OS that wrote the file (byte 9): Windows and
    // Linux differ, so it is set to "unknown" to match on every machine.
    const gz = gzipSync(data, { level: 9 });
    gz[9] = 255;
    writeFileSync(join(dist, `${name}.gz`), gz);
}
