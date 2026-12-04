# Analyze: Cliques Travados depois de Minimizar a Barra Flutuante

Feature: `057-barra-minimizada-trava-cliques`
Mode: READ-ONLY
Status: PASS

## 1. Inconsistências

Nenhuma entre os artefatos da feature.

- Spec, clarify (C-5701, C-5702) e plan concordam: correção só no renderer do overlay, hover pela posição do
  ponteiro, PATCH.
- 026 (RF-2601 a RF-2606) e 009 (RF-901, RF-902, RNF-901) não mudam.

## 2. Cobertura

| Requisito | Task |
|---|---|
| RF-5701 a RF-5703 | T5701 |
| RNF-5701 | T5701 (testes existentes) |
| RNF-5702 | T5701 |
| RNF-5703 | T5701 (sem dependência nova) |

## 3. Contratos

- Nenhum contrato muda; o IPC `annotation-overlay:set-ignore-mouse` continua o mesmo.

## 4. Tarefas fora do Scope Lock

Nenhuma. A T5701 toca só o componente do overlay e seu teste; a T5702 só documentos da feature; a T5703 só os
manifests, via `npm run bump`.

## 5. Riscos

- Arraste, IPC a cada movimento e falta de layout no jsdom: mitigados no plan §3.

## 6. Resultado

- [ ] FAIL
- [x] PASS: a próxima execução é a T5701.
