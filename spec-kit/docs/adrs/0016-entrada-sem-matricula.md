# ADR 0016 — Entrada na transmissão sem matrícula, liberada pelo professor

Status: APROVADA
Data: 2026-12-15
Feature impactada: `062-entrada-sem-matricula` (issue #201); exceções pontuais às ADRs 0010 e 0013

## Contexto

O aluno entra na transmissão informando Nome Completo **e** Matrícula no formato `2025116TADS0000` (RF-11 da
`001-screen-share-core`, RF-4601 a RF-4603 da `046-formato-matricula`). O backend recusa com `400` o `join` sem
matrícula ou fora do formato.

A matrícula é hoje a chave de identidade do aluno:

- **Sessão única** (RN-04, ADR 0010): a matrícula com WebSocket ativo recusa a nova entrada (`409` no `join`,
  close `4002` no hub). A chave é `normalizeStudentID` (`signaling/hub.go`).
- **Reentrada** (`room/store.go`, `AddParticipant`/`HasStudent`): a mesma matrícula substitui o registro anterior e
  não ocupa vaga nova.
- **Banimento** (ADR 0013, `signaling/moderation.go`): por matrícula e/ou IP; "Remover e banir" no painel bane a
  matrícula do aluno.
- **Presença e log dos alunos** (058, `ops/export.go` e `apps/web/src/ops/RoomView.tsx`): agrupados por matrícula;
  eventos sem matrícula são descartados.

## Problema

Em oficinas, palestras e aulas com convidados, parte do público não tem matrícula e não consegue entrar. O professor
não tem como liberar a entrada só com o nome.

Sem matrícula, as regras acima ficam sem chave: o código atual já ignora a sessão única e a reentrada quando a
matrícula é vazia, mas o "Remover e banir" do painel remove o aluno e depois falha (`ErrEmptyBan`), e a presença junta
todos os alunos sem matrícula numa linha só ou os descarta.

## Opções consideradas

### Opção A — Manter a matrícula obrigatória

- Sem mudança. Convidados continuam sem acesso; o professor teria de inventar matrículas para eles.

### Opção B — Opção por sala, desligada por padrão, que torna a matrícula opcional

- O professor liga no preparo da aula; o servidor guarda a opção na sala (em memória, ADR 0005) e passa a aceitar o
  `join` sem matrícula. Quem tem matrícula continua informando e mantém todas as regras atuais.
- Sem matrícula, a identidade é só o participante (token) e o nome, que não é único nem secreto.

### Opção C — Opção por sala que esconde a matrícula e faz todos entrarem só com o nome

- Mais simples para convidados, mas tira de quem tem matrícula a sessão única e o banimento por matrícula, e não deixa
  alunos com e sem matrícula conviverem na mesma sala.

## Decisão

**Opção B**, com estas regras:

1. **Opção da sala.** A sala guarda "matrícula exigida", **ligada por padrão** (o valor zero no servidor exige a
   matrícula). O `GET /rooms/{id}/info` (e a variante por caminho) informa `student_id_required`. Só o professor dono
   da sala muda a opção, por rota protegida nova (`PUT /rooms/{roomId}/join-policy`); a autorização fica no servidor.
2. **Vigência.** O switch fica só na tela de preparo do app do professor e vale no instante em que muda (a sala já
   existe desde o Dashboard). Depois de iniciar a transmissão a opção fica fixa na interface (o switch some); o
   servidor aceita a mudança do professor dono a qualquer momento, o que mantém segura a reaplicação do item seguinte
   (clarify C-6210 da 062). Desligar a opção não remove quem já
   entrou sem matrícula. Quando o backend embarcado reinicia e o app recria a sala (053), o app reaplica a opção.
3. **Entrada.** Com a matrícula exigida, tudo como hoje, na UI e na API (`student_id` vazio → `400`). Com a opção
   liberada, o campo aparece como "Matrícula (opcional)"; matrícula informada continua validada no formato e
   normalizada (RF-4601/4602); vazia é aceita e só o nome é validado.
4. **Sessão única (exceção à ADR 0010).** Vale só para quem informa matrícula. Alunos sem matrícula com o mesmo nome
   são participantes distintos e podem estar conectados juntos; a reconexão do mesmo participante (mesmo token, F5)
   continua encerrando a conexão anterior com `4001`. Usar o nome como chave deixaria qualquer um bloquear um colega
   digitando o nome dele, o problema que motivou a ADR 0010.
5. **Banimento (exceção à ADR 0013).** Para aluno sem matrícula, "Remover e banir" bane o **IP** dele; a confirmação no
   painel avisa quantos alunos usam o mesmo IP, como o "Banir IP" que já existe. Com matrícula, nada muda.
6. **Presença e log dos alunos.** A chave é a matrícula; sem matrícula, o nome normalizado (sem espaços nas pontas e
   sem diferenciar maiúsculas), com a coluna `matricula` vazia nas exportações. Reentradas da mesma pessoa somam numa
   linha; homônimos sem matrícula também.
7. **Interface.** Sem design novo: onde a matrícula aparece, a linha ou o trecho não é renderizado quando ela falta
   (sem "Não informada", `()` vazio nem linha em branco), nos estilos atuais.
8. **Histórico do chat privado (#184).** Quando for implementado, a conversa de aluno sem matrícula é identificada pelo
   participante e se perde num novo `join`; com matrícula, segue a proposta da #184.
   **Emenda (2026-12-26, aprovada por MateusARJ; C-6601 da `066-historico-chat-privado`):** a conversa é do participante também
   para quem tem matrícula. Sem login, a matrícula daria a conversa a quem entrasse com ela depois da saída do aluno.

## Consequências

### Positivas

- Convidados entram só com o nome, sem afetar quem tem matrícula, inclusive na mesma sala.
- Com a opção desligada (padrão) o comportamento e a API ficam idênticos aos atuais.
- Corrige o "Remover e banir" de aluno sem matrícula, que hoje remove e falha.

### Negativas

- Sem matrícula não há identidade verificável: qualquer um entra com qualquer nome enquanto a opção estiver liberada.
  O professor aceita esse risco ao ligar a opção; a sala trancada (058) e o banimento por IP continuam disponíveis.
- Banir por IP atinge todos os alunos atrás do mesmo IP (NAT, ngrok); o painel mostra a contagem antes de confirmar.
- A presença por nome junta homônimos sem matrícula numa linha.

## Impacto em specs/contracts/tasks

- `spec-kit/docs/adrs/0010-sessao-unica-recusa-nova-entrada.md` e `0013-painel-de-diagnostico.md`: nota apontando
  para esta ADR.
- `AGENTS.md` §9: incluir esta ADR na lista de ADRs aprovadas.
- `spec-kit/specs/001-screen-share-core/spec.md`: RF-11 e RN-04 com a exceção.
- `spec-kit/specs/001-screen-share-core/contracts/room-api.md`: `student_id_required` no `info`, rota
  `PUT /rooms/{roomId}/join-policy`, `student_id` opcional no `join` só com a opção liberada.
- `packages/types`: `RoomInfo` e DTOs da rota nova.
- Espelhos `docs/requirements/functionals/RF011-...md` e `docs/requirements/business-rules/RN004-...md`.
- Nova feature `spec-kit/specs/062-entrada-sem-matricula/`: backend (`room`, `ops`), app do professor (preparo e cards),
  web dos alunos (entrada) e painel de diagnóstico.
- Versão: MINOR (`docs/versionamento.md` §2): funcionalidade nova e adição compatível em contrato.

## Aprovação humana

- Responsável: MateusARJ
- Data: 2026-12-15
