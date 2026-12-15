# Analyze: Storage do jsdom nos Testes com Node 25+

Feature: `061-testes-storage-node-26`
Mode: READ-ONLY
Status: PASS

## 1. Inconsistências

Nenhuma. Spec, clarify e plan concordam: reposição dos três globais de storage do jsdom no setup dos dois apps,
testes existentes inalterados, sem incremento de versão.

## 2. Cobertura

| Requisito | Task |
|---|---|
| RF-6101 | T6101 (web), T6102 (desktop) |
| RF-6102 | T6101, T6102 |
| RNF-6101 | T6101, T6102 (nenhuma dependência) |
| RNF-6102 | T6101, T6102, T6103 (`turbo run test`) |

## 3. Contratos

- Nenhum contrato muda.

## 4. Tarefas fora do Scope Lock

Nenhuma. A T6101 e a T6102 tocam só o `setup.ts` do seu app; a T6103 só documentos da feature.

## 5. Riscos

- Vitest deixar de expor `globalThis.jsdom` e mistura de realms no `Storage`: mitigados no plan §3.

## 6. Resultado

- [ ] FAIL
- [x] PASS: a próxima execução é a T6101.
