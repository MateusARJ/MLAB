# Checklist de Requisitos: Entrada na Transmissão sem Matrícula

Feature: `062-entrada-sem-matricula`
Status: APPROVED

## Completude

- [x] Cada requisito (RF-6201 a RF-6211, RNF-6201 a RNF-6204) tem task (ver `analyze.md` §2).
- [x] Ambiguidades fechadas (C-6201 a C-6209): vigência, campo opcional, homônimos, ban, presença, contrato, página
  desatualizada, #184, entrega e versão.
- [x] Evidência registrada com arquivos e linhas (spec §2).
- [x] Casos de `join` e da rota nova listados (spec §8) e edge cases (spec §9).

## Coerência

- [x] ADR 0016 aprovada; notas de exceção nas ADRs 0010 e 0013; `AGENTS.md` §9 atualizado.
- [x] RF-11, RN-02 e RN-04 da 001 anotados; espelhos `RF011` e `RN004` em `docs/requirements/` atualizados.
- [x] Divergência com a issue (campo escondido) registrada em C-6202.
- [x] Contrato `room-api.md` e `packages/types` atualizados na T6201, antes do código.
- [x] IDs da faixa `62xx` não colidem (busca por `RF-62`, `C-62`, `T62` sem resultado fora da 062).

## Segurança

- [x] Obrigatoriedade decidida no servidor; vazio com a opção desligada recebe `400` em chamada direta (RF-6203).
- [x] Rota nova restrita ao professor dono (RF-6202).
- [x] Risco de identidade não verificável e de ban por IP registrado na ADR 0016.

## Viabilidade

- [x] Hub, JWT e store já aceitam matrícula vazia (spec §2); nenhuma dependência nova.

## Resultado

APPROVED
