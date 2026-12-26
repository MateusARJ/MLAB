# Analyze: Histórico do Chat Privado e Contador de Não Lidas

Feature: `066-historico-chat-privado`
Mode: READ-ONLY
Status: PASS

## 1. Inconsistências

Nenhuma entre os artefatos. As divergências com a issue #184 são intencionais: conversa do participante (C-6601) e
recarga da janela do professor fora do escopo (C-6603).

## 2. Cobertura

| Requisito | Task |
|---|---|
| RF-6601, RF-6602, RF-6603, RF-6605, RF-6610 | T6602 |
| RF-6604 | T6601, T6602 |
| RF-6606, RF-6607, RF-6608, RF-6609 | T6603, T6604 |
| RNF-6601, RNF-6602 | T6602 |
| RNF-6603 | T6603, T6604 |
| RNF-6604 | todas |
| RN-6601, RN-6602 | T6602 |

## 3. Contratos

- `private-chat-history` é adição compatível; cliente antigo ignora o evento.

## 4. Tarefas fora do Scope Lock

Nenhuma.

## 5. Riscos

- Vazamento entre alunos e tamanho do histórico do professor: mitigados no plan §3 e verificados na T6602.

## 6. Resultado

- [ ] FAIL
- [x] PASS: a próxima execução é a T6601.
