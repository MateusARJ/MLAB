# Clarify: Entrada na Transmissão sem Matrícula

Feature: `062-entrada-sem-matricula`
Status: CLOSED

Decisões registradas em 2026-12-15 pelo responsável (MateusARJ), que aprovou o plano e a ADR 0016.

## C-6201 — Momento em que a opção vale

- **Opções:** (A) vale ao mudar, só no preparo, fixa depois de iniciar a transmissão; (B) só ao iniciar a
  transmissão; (C) pode mudar a qualquer momento, com switch também na tela ao vivo.
- **Resposta aprovada:** **A**. A sala já existe desde o Dashboard, então a opção vale no instante em que o switch
  muda. No modo reconfigurar (depois de iniciar) o switch não é renderizado. Desligar não remove quem já entrou.
- **Impacto em spec:** RF-6205; edge case §9.

## C-6202 — Campo Matrícula com a opção ligada

- **Opções:** (A) campo continua, como opcional; (B) campo some.
- **Resposta aprovada:** **A** ("as features andam juntas: com matrícula funcionam e sem matrícula também"). Rótulo
  "Matrícula (opcional)"; preenchida continua validada (046).
- **Impacto em spec:** RF-6204, RF-6207. Diverge da proposta da issue (#201), que escondia o campo.

## C-6203 — Nome repetido sem matrícula

- **Opções:** (A) permitir; (B) sessão única pelo nome normalizado.
- **Resposta aprovada:** **A**. Evita bloquear colegas digitando o nome deles (motivo da ADR 0010).
- **Impacto em spec:** RF-6208.

## C-6204 — Banimento sem matrícula

- **Opções:** (A) banir o IP; (B) só remover; (C) banir pelo nome.
- **Resposta aprovada:** **A**, com a confirmação mostrando o IP e a contagem de alunos nele.
- **Impacto em spec:** RF-6209.

## C-6205 — Presença e log dos alunos

- **Opções:** (A) agrupar pelo nome normalizado; (B) uma linha por participante.
- **Resposta aprovada:** **A**.
- **Impacto em spec:** RF-6210.

## C-6206 — Contrato da opção

- **Resposta aprovada:** rota protegida `PUT /rooms/{roomId}/join-policy` com `{"student_id_required": bool}`;
  `info` devolve `student_id_required`. No servidor o campo é `AllowWithoutStudentID` (o valor zero exige matrícula).
  O `POST /rooms` não muda: a recriação da sala (053) reaplica a opção pela rota nova.
- **Impacto em spec:** RF-6201, RF-6202, RF-6206.

## C-6207 — Página aberta antes de a opção mudar

- **Resposta aprovada:** fail-closed. Sem `info`, o campo é obrigatório. `400` num `join` sem matrícula faz a página
  refazer o `info` e voltar a exigir o campo.
- **Impacto em spec:** RF-6207.

## C-6208 — Histórico privado (#184)

- **Resposta aprovada:** fora desta feature; a ADR 0016 registra que, sem matrícula, a conversa é do participante.

## C-6209 — Entrega, faixa de IDs e versão

- **Entrega:** uma feature e um PR para a `main`, branch `feat/entrada-sem-matricula` (ADR 0011).
- **Faixa de IDs:** `US-620x`, `RF-62xx`, `RNF-620x`, `C-620x` e `T620x`.
- **Impacto de versão:** **MINOR** (`docs/versionamento.md` §2): funcionalidade nova e adição compatível em contrato
  (campo novo no `info`, rota nova, `student_id` opcional só com a opção liberada).

## Resultado

CLOSED: C-6201 a C-6209 respondidas, sem ambiguidade em aberto.
