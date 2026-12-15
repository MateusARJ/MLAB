# Converge: Entrada na Transmissão sem Matrícula

Feature: `062-entrada-sem-matricula`
Status: DONE
Branch: `feat/entrada-sem-matricula`, a partir da `main` @ `e9f019f` (2.7.0)

## 1. Evidências

Ambiente local: Windows 11, Node 26, Go 1.27.5, Vitest 2.1.9, Playwright 1.49.1 (Chromium).

- T6201: `room-api.md` e `@mlab/types` atualizados antes do código; `npm run lint` verde.
- T6202: `go test ./...` em `apps/backend` verde, com `TestJoinPolicyRota`, `TestJoinPolicySalaEncerrada` e
  `TestJoinSemMatricula` novos. O `TestJoinValidation` passou a criar a sala `room-123`: a obrigatoriedade da
  matrícula agora é conferida depois da busca da sala, e o caso `"   "` numa sala inexistente daria `404`.
- T6203: `go test ./...` verde, com `TestService_KickBanSemMatriculaBaneIP`, `TestService_PresencaELogSemMatricula` e
  `TestHub_SessaoUnica_SemMatriculaHomonimosConvivem` novos; `go vet ./...` sem aviso.
- T6204: o check pedia testar o PUT do `setJoinPolicy`, mas `services/room.test.ts` não estava nos paths; o plan e a
  task foram corrigidos antes (`68b5b9f`). 4 testes novos no `Room.test.tsx` e 2 no `room.test.ts`.
- T6205: teste novo no `RoomHandRaise.test.tsx` com uma convidada e uma aluna com matrícula: cards, chat público,
  seletor privado e "Respondendo em privado" sem "Não informada" nem "()".
- T6206: 5 testes novos no `Join.test.tsx`.
- T6207: 2 testes novos no `ops.test.tsx`.
- T6208: cenário `A62` no `aluno.e2e.ts`.
- T6210 (revisão do PR #202): `TestModeracao_SilencioDeConvidadoSoParaEle` falhou antes da correção (o convidado
  silenciado não aparecia como silenciado no snapshot, porque a chave do silêncio era a matrícula vazia) e passou
  depois da `muteKey`; `go test ./...` e `go vet ./...` verdes.
- Revisão do PR #202 (C-6210): o congelamento da opção depois de começar a transmissão fica na interface; o servidor
  aceita a mudança do professor dono a qualquer momento, o que mantém segura a reaplicação da RF-6206.
- Suítes finais: `apps/web` com 123/123 testes Vitest; `apps/desktop` com 47 arquivos e 550/550 testes;
  `npx playwright test` com 17/17 cenários (13 desktop, 4 mobile); `npm run lint` verde (com o Go no PATH).

## 2. Requisitos

| Requisito | Evidência |
|---|---|
| RF-6201 | `Room.AllowWithoutStudentID`, `RoomInfoResponse.StudentIDRequired`; `TestJoinPolicyRota` (padrão exigida, info reflete o valor) |
| RF-6202 | `setJoinPolicy` no `handler.go`, `SetJoinPolicy` no store; `TestJoinPolicyRota` (`401`, `403` aluno e outro professor, `400`, `404`) e `TestJoinPolicySalaEncerrada` (`409`) |
| RF-6203 | `errStudentIDRequired` no `handleJoin`; `TestJoinSemMatricula` (vazio → `400`, também depois de religar); `A62` chamada direta → `400` |
| RF-6204 | `TestJoinSemMatricula` (vazio aceito com a claim vazia, minúsculas normalizadas, formato inválido → `400`); `Join.test.tsx` |
| RF-6205 | switch no `Room.tsx` abaixo do de gravação, mesmo `label.ml-switch`; `Room.test.tsx` (posição, padrão, PUT, falha volta, some depois de começar) |
| RF-6206 | efeito em `room.id` no `Room.tsx`; teste de reaplicação no `Room.test.tsx` |
| RF-6207 | `Join.tsx` (fail-closed, rótulo opcional, refaz o `info` no erro); `Join.test.tsx`; `A62` |
| RF-6208 | sem mudança no hub; `TestHub_SessaoUnica_SemMatriculaHomonimosConvivem`; homônimo e `409` com matrícula em `TestJoinSemMatricula` |
| RF-6209 | `kick` com `ban` usa o IP sem matrícula; `TestService_KickBanSemMatriculaBaneIP`; confirmação com IP e contagem no `ops.test.tsx` |
| RF-6210 | `alunoKey` no `export.go` e `studentKey` no `RoomView.tsx`; `TestService_PresencaELogSemMatricula`; filtro por nome no `ops.test.tsx` |
| RF-6211 | linha da matrícula condicional no desktop e no painel; `RoomHandRaise.test.tsx` e `ops.test.tsx` |
| RF-6212 | `muteKey` no `moderation.go` (matrícula ou participante; vazia para o professor); `TestModeracao_SilencioDeConvidadoSoParaEle` |
| RNF-6201 | nenhuma dependência nova (`git diff main -- '**/package.json' package-lock.json` só com o bump da versão) |
| RNF-6202 | `TestJoinSemMatricula` e `A62` chamam a API direto |
| RNF-6203 | só texto e renderização condicional; o switch reusa `ml-switch` e nenhum estilo foi criado |
| RNF-6204 | a opção é campo da sala em memória e some com ela |

## 3. Desvios registrados

- Nenhum. Observações de ambiente, sem relação com o repositório: o Go está instalado em `C:\Program Files\Go\bin`
  mas fora do PATH do shell; o `gofmt -l` lista arquivos com CRLF por causa do `core.autocrlf=true` do checkout.

## 4. Trabalho restante

- Nenhum nesta feature. Fecha a issue #201.
- A #184 (histórico do chat privado) deve seguir a regra registrada na ADR 0016 §8 para alunos sem matrícula.

## 5. Impacto de versão

**MINOR** (C-6209), 2.7.0 → 2.8.0: funcionalidade nova (entrada sem matrícula liberada pelo professor) e adição
compatível em contrato (campo `student_id_required` no `info`, rota `PUT /rooms/{roomId}/join-policy`, `student_id`
opcional só com a opção liberada). Com a opção desligada (padrão), o comportamento e a API ficam iguais aos da 2.7.0
(`docs/versionamento.md` §2).
