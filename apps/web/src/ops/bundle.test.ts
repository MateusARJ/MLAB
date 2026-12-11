import { describe, it, expect } from 'vitest';
import { existsSync, readdirSync, readFileSync, statSync } from 'fs';
import { join, relative, resolve } from 'path';

// 058/RF-5811: o painel de diagnóstico nunca entra no app do aluno.
const webRoot = resolve(__dirname, '../..');
const srcRoot = resolve(webRoot, 'src');
const opsRoot = resolve(srcRoot, 'ops');

// Marcas que só existem no código do painel.
const MARKERS = ['api/setup', 'api/pin', 'pre_token', 'Renovar sessão', 'Cadastro de acesso', '/chat-pause'];

function walk(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const full = join(dir, name);
    return statSync(full).isDirectory() ? walk(full) : [full];
  });
}

describe('separação entre o app do aluno e o painel (058/RF-5811)', () => {
  it('nenhum arquivo do app do aluno importa o painel', () => {
    const offenders = walk(srcRoot)
      .filter((f) => !f.startsWith(opsRoot) && /\.(tsx?|jsx?)$/.test(f))
      .filter((f) => /from\s+['"][^'"]*\/ops(\/|['"])/.test(readFileSync(f, 'utf8')));
    expect(offenders.map((f) => relative(webRoot, f))).toEqual([]);
  });

  it('o index.html do aluno não aponta para o painel e o painel tem saída própria', () => {
    expect(readFileSync(join(webRoot, 'index.html'), 'utf8')).not.toMatch(/ops/);
    expect(readFileSync(join(webRoot, 'vite.ops.config.ts'), 'utf8')).toMatch(/outDir:\s*'dist-ops'/);
    expect(readFileSync(join(webRoot, 'vite.config.ts'), 'utf8')).toMatch(/outDir:\s*'dist'/);
  });

  it('o build do aluno (dist/), quando existe, não contém o painel', () => {
    const dist = join(webRoot, 'dist');
    if (!existsSync(dist)) return;
    const files = walk(dist).filter((f) => /\.(html|js|css|map)$/.test(f));
    expect(files.some((f) => /ops\.html$/.test(f))).toBe(false);
    for (const f of files) {
      const text = readFileSync(f, 'utf8');
      for (const marker of MARKERS) {
        expect(text.includes(marker), `${relative(webRoot, f)} contém "${marker}"`).toBe(false);
      }
    }
  });
});
