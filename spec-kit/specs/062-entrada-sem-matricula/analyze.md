# Analyze: Entrada na Transmissão sem Matrícula

Feature: `062-entrada-sem-matricula`
Mode: READ-ONLY
Status: PASS

## 1. Inconsistências

Nenhuma entre os artefatos da feature.

- Spec, clarify (C-6201 a C-6209), plan e ADR 0016 concordam: opção por sala, padrão exigida, rota `PUT join-policy`
  só do dono, campo opcional, sessão única só com matrícula, ban por IP e presença por nome sem matrícula, MINOR.
- A divergência com a issue #201 (campo escondido) é intencional e registrada em C-6202.
- A emenda a RF-11/RN-02/RN-04 da 001 e ao RF-4601 da 046 está anotada na spec da 001 e nos espelhos.

## 2. Cobertura

| Requisito | Task |
|---|---|
| RF-6201 | T6201, T6202 |
| RF-6202 | T6201, T6202, T6204 |
| RF-6203 | T6201, T6202, T6208 |
| RF-6204 | T6201, T6202, T6206, T6208 |
| RF-6205 | T6204 |
| RF-6206 | T6204 |
| RF-6207 | T6206 |
| RF-6208 | T6202, T6203 |
| RF-6209 | T6203, T6207 |
| RF-6210 | T6203, T6207 |
| RF-6211 | T6205, T6207 |
| RF-6212 | T6210 |
| RNF-6201 | todas (sem dependência nova) |
| RNF-6202 | T6202 (teste de chamada direta), T6208 |
| RNF-6203 | T6204, T6205, T6206, T6207 |
| RNF-6204 | T6202 |

## 3. Contratos

- `room-api.md`: campo novo no `info`, rota nova e `student_id` condicional no `join`; nenhum campo removido. Feito na
  T6201, antes do código.

## 4. Tarefas fora do Scope Lock

Nenhuma. Cada task lista paths contidos nos Allowed Paths do plan. O `chore(release)` toca só os
`package.json`/`package-lock.json` pelo `npm run bump`.

## 5. Riscos

- Ordem dos erros do `join` ao buscar a sala antes da obrigatoriedade: mitigada no plan §3 e verificada pelo
  `TestJoinValidation` existente na T6202.
- Ban por IP atinge outros alunos: confirmação com contagem (T6207).
- Revisão do PR #202: o silêncio sem matrícula usava a chave vazia (corrigido pela T6210, C-6211); o congelamento da
  opção fica na interface (C-6210). Artefatos revalidados depois da mudança.

## 6. Resultado

- [ ] FAIL
- [x] PASS: a próxima execução é a T6201.
