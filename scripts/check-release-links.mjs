#!/usr/bin/env node
/**
 * Confere os links diretos de download nas notas de release (docs/releases/vX.Y.Z.md).
 *
 * Cada nota deve linkar, na tabela "Downloads", os cinco arquivos da release:
 *   MLab-Setup-X.exe, MLab-Mac-X.dmg, MLab-Mac-X.zip, MLab-Linux-X.AppImage e MLab-Linux-X.deb,
 * em https://github.com/MateusARJ/MLAB/releases/download/vX/<arquivo>.
 *
 * Só confere o texto (sem rede). Releases até a 2.3.0 foram apagadas do GitHub (ADR 0012): ficam de fora.
 *
 * Uso: npm run releases:check
 */
import { readdirSync, readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');
const dir = join(root, 'docs', 'releases');
const BASE = 'https://github.com/MateusARJ/MLAB/releases/download';
const FIRST_PUBLISHED = [2, 3, 1];

const parse = (v) => v.split('.').map(Number);
const isOlder = (a, b) => {
  for (let i = 0; i < 3; i++) if (a[i] !== b[i]) return a[i] < b[i];
  return false;
};

let failed = 0;
for (const name of readdirSync(dir).sort()) {
  const m = /^v(\d+\.\d+\.\d+)\.md$/.exec(name);
  if (!m) continue;
  const v = m[1];
  if (isOlder(parse(v), FIRST_PUBLISHED)) continue;

  const text = readFileSync(join(dir, name), 'utf8');
  const start = text.indexOf('## Downloads');
  const next = start < 0 ? -1 : text.indexOf('\n## ', start + 1);
  const section = start < 0 ? '' : text.slice(start, next < 0 ? undefined : next);
  const files = [
    `MLab-Setup-${v}.exe`,
    `MLab-Mac-${v}.dmg`,
    `MLab-Mac-${v}.zip`,
    `MLab-Linux-${v}.AppImage`,
    `MLab-Linux-${v}.deb`,
  ];
  const missing = files.filter((f) => !section.includes(`(${BASE}/v${v}/${f})`));
  if (missing.length > 0) {
    failed++;
    console.error(`FAIL: ${name}: sem link direto para ${missing.join(', ')}`);
  } else {
    console.log(`PASS: ${name}`);
  }
}
process.exit(failed === 0 ? 0 : 1);
