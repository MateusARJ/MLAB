# Spec: Entrada na Transmissão sem Matrícula

Status: READY
Feature ID: `062-entrada-sem-matricula`
Origem: issue #201. ADR 0016 (aprovada em 2026-12-15), com exceções pontuais às ADRs 0010 e 0013. Emenda RF-11, RN-02 e
RN-04 da `001-screen-share-core` e o RF-4601 da `046-formato-matricula` (matrícula passa a ser opcional só com a
opção liberada).

## 1. Objetivo

Permitir que o professor libere, no preparo da aula, a entrada de alunos que não têm matrícula (convidados de
oficinas e palestras), sem mudar nada para quem tem matrícula e com tudo funcionando para os dois tipos de aluno,
inclusive juntos na mesma sala.

## 2. Contexto

Verificado em 2026-12-15 na `main` @ `e9f019f`:

- `apps/backend/internal/room/handler.go` (`handleJoin`, linhas 438-448): `400` para `student_id` vazio e regex
  obrigatória; não há rota para o professor alterar a sala depois de criada (só `POST /rooms`, `link`, `close`).
- `room/model.go`: `Room` e `RoomInfoResponse` não têm campo de política de entrada.
- `auth/jwt.go` (`StudentMapClaims`) e `signaling/handler.go` aceitam `student_id` vazio.
- `signaling/hub.go` (`studentKey`, `HasConnectedStudent`) já pula a sessão única quando a matrícula é vazia;
  `room/store.go` (`AddParticipant`, `HasStudent`) não substitui nem reconhece reentrada sem matrícula.
- `signaling/moderation.go` (`Ban`): matrícula e IP vazios devolvem `ErrEmptyBan`; `ops/service.go` (`kick` com
  `ban`) remove o aluno e depois falha ao banir quem não tem matrícula.
- `ops/export.go` (`buildStudentLog`, `buildPresence`) e `apps/web/src/ops/RoomView.tsx` (`studentLog`) descartam
  eventos sem matrícula; a presença junta todos os alunos sem matrícula na chave `""`.
- `apps/desktop/src/renderer/pages/Room.tsx`: cards de mãos levantadas (~3121) e de alunos presentes (~3184) mostram
  "Matrícula: Não informada"; seletor e mensagens do chat (~2703, ~2831, ~2897, ~2971, ~3054) já são condicionais.
- `apps/web/src/pages/Room.tsx` (~1268, ~1377): selo da matrícula no chat já é condicional.
- `apps/web/src/ops/RoomView.tsx`: linha da matrícula vazia (~220) e `()` vazio nas confirmações (~124-125).
- `apps/desktop/src/renderer/hooks/useBackendRecovery.ts` recria a sala sem política de entrada.
- O F5 do aluno reaproveita o token guardado na aba (`apps/web/src/App.tsx`), sem novo `join`.

## 3. Escopo

### Incluído

- Opção por sala no servidor, rota protegida para alterá-la e campo no `info`.
- `join` com matrícula opcional quando liberado.
- Switch no preparo do app do professor e reaplicação após a recriação da sala.
- Formulário do aluno com o campo opcional.
- Banimento por IP, presença e log por nome para quem não tem matrícula.
- Ajuste dos pontos de interface que supõem matrícula (sem design novo).

### Não incluído

- Mudar a opção com a transmissão em andamento.
- Histórico do chat privado (#184).
- Qualquer outra forma de identificar convidados (e-mail, código, cadastro).

## 4. Atores

- **Professor:** liga ou desliga a entrada sem matrícula no preparo da aula.
- **Aluno com matrícula:** entra como hoje.
- **Aluno sem matrícula (convidado):** entra só com o nome quando o professor libera.
- **Moderador (painel, ADR 0013):** remove, bane e exporta presença de ambos.

## 5. User Stories

### US-6201 — Liberar convidados

Como professor, quero liberar a entrada sem matrícula no preparo da aula, para receber convidados sem matrícula.

- Dado o preparo aberto, então o switch "Permitir entrada sem matrícula (o aluno informa só o nome)" aparece logo
  abaixo de "Gravar a aula neste computador", desligado.
- Dado que ligo o switch, então novos alunos entram sem matrícula a partir desse instante.
- Dado que iniciei a transmissão, então o switch não aparece mais (a opção fica fixa).

### US-6202 — Entrar só com o nome

Como convidado, quero entrar informando só o nome.

- Dado a opção liberada, então vejo o campo "Matrícula (opcional)" e entro deixando-o vazio.
- Dado a opção desligada, então a entrada exige nome e matrícula como hoje.

### US-6203 — Conviver com e sem matrícula

Como professor e como moderador, quero que chat, chat privado, mão levantada, lista de presentes, moderação e
exportações funcionem para alunos com e sem matrícula na mesma sala.

## 6. Requisitos Funcionais

- RF-6201: a sala guarda em memória se a matrícula é exigida; o padrão é exigida. `GET /rooms/{id}/info` (e
  `/{sala}/{prof}/info`) devolve `student_id_required` (boolean, sempre presente).
- RF-6202: `PUT /rooms/{roomId}/join-policy` com body `{"student_id_required": bool}` altera a opção e devolve `200`
  com o valor gravado. Só o professor dono da sala (`403` para outro papel ou outro professor); `404` sala
  inexistente; `409` sala encerrada; `400` body inválido ou sem o campo.
- RF-6203: com a matrícula exigida, o `join` se comporta exatamente como hoje: `student_id` vazio recebe `400`, inclusive
  em chamada direta à API.
- RF-6204: com a matrícula liberada, o `join` exige só o nome; `student_id` vazio é aceito e gera token com a claim
  `student_id` vazia; `student_id` preenchido continua normalizado e validado no formato da 046 (`400` se inválido).
- RF-6205: no preparo do app do professor, o switch fica logo abaixo de "Gravar a aula neste computador", com o mesmo
  componente (`label.ml-switch` + `input[type=checkbox][role=switch]`), texto "Permitir entrada sem matrícula (o
  aluno informa só o nome)", desligado ao abrir a sala. Cada mudança chama a rota da RF-6202; se a chamada falhar, o
  switch volta ao valor anterior. Depois de iniciar a transmissão, o switch não é renderizado (modo reconfigurar). O
  congelamento é da interface: o servidor aceita a mudança do professor dono a qualquer momento (C-6210).
- RF-6206: quando a sala é recriada depois de um reinício do backend (053), o app reaplica a opção vigente na sala
  nova.
- RF-6207: na página de entrada do aluno, enquanto o `info` não chega ou falha, o campo Matrícula é obrigatório. Com
  `student_id_required: false`, o rótulo é "Matrícula (opcional)", o campo não é obrigatório, a validação de formato
  só ocorre se preenchido e o envio leva `student_id: ""` quando vazio. Se o `join` sem matrícula devolver `400`
  (opção desligada depois do carregamento), a página refaz o `info`, volta a exigir o campo e mostra o erro.
- RF-6208: a sessão única (RN-04, ADR 0010) vale só para quem informa matrícula; entradas sem matrícula com o mesmo nome
  são participantes distintos. Matrícula já conectada continua recebendo `409` com a opção liberada.
- RF-6209: no painel, "Remover e banir" de aluno sem matrícula bane o IP dele; a confirmação mostra o IP e quantos
  alunos conectados o usam. A auditoria registra o ban com detalhe "IP".
- RF-6210: o log dos alunos e as exportações de presença agrupam pela matrícula; sem matrícula, pelo nome normalizado
  (sem espaços nas pontas, sem diferenciar maiúsculas), com a coluna `matricula` vazia.
- RF-6211: sem matrícula, a linha ou o trecho da matrícula não é renderizado (cards de mãos levantadas e de alunos
  presentes no desktop; linha do participante e confirmações no painel), sem "Não informada", `()` vazio nem linha em
  branco.
- RF-6212: sem matrícula, o silêncio do painel (058/RF-5823) vale só para o participante silenciado (mesmo token,
  inclusive após o F5): outro aluno sem matrícula e o professor não ficam silenciados nem recebem `chat-muted`; o
  painel mostra o aluno silenciado e "desfazer silêncio" libera só ele. Com matrícula, o silêncio segue a matrícula
  como hoje.

## 7. Requisitos Não Funcionais

- RNF-6201 — dependências: nenhuma nova.
- RNF-6202 — segurança: a obrigatoriedade é decidida no servidor; a UI só reflete (AGENTS.md §8).
- RNF-6203 — interface: nenhum estilo, cor, componente, seção ou layout novo; só texto e renderização condicional.
- RNF-6204 — estado: a opção vive em memória e some com a sala (ADR 0005).

## 8. Estados e Erros

| Opção | `student_id` | Resultado do `join` |
|---|---|---|
| exigida (padrão) | vazio | `400` "name e student_id são obrigatórios" |
| exigida | `2025116TADS0000` | `200` |
| exigida | `2025116TADS0` | `400` formato |
| liberada | vazio | `200`, claim `student_id` vazia |
| liberada | `2025116tads0000` | `200`, matrícula `2025116TADS0000` |
| liberada | `2025116TADS0` | `400` formato |
| liberada | matrícula já conectada | `409` |
| liberada | vazio, nome igual a aluno conectado | `200` |

| Rota `join-policy` | Resultado |
|---|---|
| professor dono, body válido | `200` |
| outro professor ou aluno | `403` |
| sala inexistente | `404` |
| sala encerrada | `409` |
| body inválido | `400` |

## 9. Edge Cases

- Professor desliga a opção com alunos sem matrícula na sala: eles continuam conectados; só novos `join` exigem
  matrícula.
- Aluno abriu a página com a opção liberada e o professor desligou: o `join` vazio recebe `400`; a página volta a
  exigir o campo (RF-6207).
- Backend reinicia: o token antigo deixa de valer (segredo por execução, ADR 0006); a sala é recriada com a opção
  reaplicada (RF-6206).
- Sala cheia: aluno sem matrícula não tem reentrada reconhecida e recebe `429` como qualquer novo participante.
- Sala trancada (058) e IP banido valem para todos.

## 10. Dados/Contratos impactados

- `001-screen-share-core/contracts/room-api.md`: `info`, `join`, rota `PUT /rooms/{roomId}/join-policy`, tabela de
  autorização.
- `packages/types/src/index.ts`: `RoomInfo` e DTOs da rota nova.

## 11. Critérios de Sucesso

- Testes Go cobrem a §8, o ban por IP e a presença por nome; Vitest cobre o switch, o formulário e os cards; E2E cobre
  um aluno entrando só com o nome.

## 12. Perguntas que bloqueiam a implementação

- [x] Nenhuma. Respondidas em `clarify.md` (C-6201 a C-6211).
