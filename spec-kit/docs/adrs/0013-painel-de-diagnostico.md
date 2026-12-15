# ADR 0013 — Painel de diagnóstico com credencial própria, endereço por instalação e moderação

Status: APROVADA
Data: 2026-12-04
Feature impactada: `058-painel-de-diagnostico` (nova); exceções pontuais às ADRs 0005 e 0006; complementa a ADR 0004.
Exceção: ADR 0016 (2026-12-15) — para aluno sem matrícula, "Remover e banir" bane o IP dele; presença e log dos alunos agrupam pelo nome quando falta a matrícula.

## Contexto

O responsável pela instalação do MLab precisa acompanhar e moderar as aulas sem depender da tela do professor:

- ver as salas ativas, os alunos conectados, o IP e o navegador de cada um;
- ver o log do backend ao vivo;
- remover e banir alunos, silenciá-los no chat e apagar mensagens;
- trancar a sala, pausar o chat e publicar avisos;
- ver métricas de mídia por aluno e exportar a auditoria da aula.

Nada disso existe hoje (levantamento da feature 058):

- o backend não guarda IP nem user-agent (`signaling/handler.go`, `room/handler.go`);
- não há remoção de aluno nem exclusão de mensagem; a única desconexão forçada é a de sessão duplicada (`4001`/`4002`,
  ADR 0010), e a própria ADR 0010 deixou a remoção de aluno como follow-up;
- a spec `003-classroom-interaction` declara banimento e silenciamento fora de escopo;
- o log é texto em `MLAB_LOG_FILE`, sem buffer consultável;
- não há limite de tentativas em rotas HTTP.

Três decisões vigentes são afetadas:

- **ADR 0006**: o MLab não tem login; o professor entra só com o nome, protegido pela chave de host.
- **ADR 0005**: estado em memória, sem persistência.
- **ADR 0004**: papéis distintos, autorização sempre no servidor.

**O repositório é público.** Qualquer pessoa lê o código, as specs e esta ADR. O acesso ao painel não pode depender de
nada que esteja no repositório.

## Problema

Como dar ao responsável um acesso de moderação forte e discreto, sem:

1. criar login para o professor ou para o aluno (ADR 0006);
2. criar um banco de dados (ADR 0005);
3. pôr no código qualquer caminho, chave ou senha que torne o acesso descobrível;
4. deixar que um aluno na mesma LAN cadastre ou adivinhe a credencial?

## Opções consideradas

### Opção A — Ações de moderação na tela do professor

- Reaproveita a sessão do professor (chave de host), sem credencial nova nem persistência.
- Não atende: o pedido é um acesso separado, que o professor não vê, com IPs e logs, e que funcione de outro PC.

### Opção B — Painel com credencial em variável de ambiente

- Hashes em `MLAB_ADMIN_*`, sem tela de cadastro.
- O app é instalado por usuários comuns, sem acesso a variáveis de ambiente; trocar a senha exige editar o ambiente.

### Opção C — Painel com credencial própria em arquivo local, endereço aleatório por instalação e cadastro só pelo app do professor

- Credencial (nome, senha, PIN) guardada apenas como hash num arquivo local da instalação.
- Endereço do painel aleatório, gerado no cadastro e guardado no mesmo arquivo.
- Cadastro liberado só por um token de uso único criado pelo processo main do app desktop.

## Decisão

**Opção C**, com as regras abaixo.

### 1. Papel `admin` e credencial própria (exceção à ADR 0006)

- Novo papel `admin` no JWT, distinto de `professor` e `aluno`, verificado no servidor em toda rota e evento do painel
  (`auth.RequireRole`). Tokens de professor e de aluno nunca valem no painel, e o token `admin` não vale nas rotas do
  professor nem do aluno.
- Entrada em dois passos:
  1. nome e senha geram um token de pré-PIN de uso único, válido por 2 min;
  2. o PIN de 4 dígitos troca esse token por um JWT `admin` de 30 min, guardado só em memória na aba.
- O professor e o aluno continuam sem login. A ADR 0006 segue valendo para eles.
- O JWT `admin` usa o mesmo segredo aleatório por execução (ADR 0006): reiniciar o backend encerra a sessão.

### 2. Arquivo de credenciais (exceção à ADR 0005)

- Único dado persistido pelo MLab: um arquivo JSON na pasta de dados do app desktop (`userData`), cujo caminho chega ao
  backend por `MLAB_ADMIN_FILE`.
- Conteúdo: hash argon2id do nome, da senha e do PIN, cada um com sal próprio, e o endereço do painel. Nenhum valor em
  texto claro.
- Salas, chat, participantes, banimentos, auditoria e log continuam só em memória e somem quando a sala ou o backend
  encerra.
- Qualquer outra persistência continua exigindo nova spec e nova ADR.

### 3. Nada descobrível no repositório

- **Cadastro:**
  1. Um atalho de teclado oculto no app desktop (sem menu, botão ou texto) faz o processo main gerar um token aleatório
     de 32 bytes.
  2. O processo main entrega o token ao backend por uma rota local protegida pela chave de host (`X-MLab-Host-Key`).
  3. O app abre a tela de cadastro numa janela própria, em `/<token>/`.
  4. O backend aceita esse endereço só se o token conferir, a requisição vier de `127.0.0.1` ou `::1` sem proxy e o
     token tiver menos de 5 min. Depois do uso, o token é descartado.
  - O mesmo fluxo serve para trocar nome, senha, PIN e endereço.
- **Endereço do painel:** aleatório (22 caracteres, ≥ 128 bits), gerado no cadastro, mostrado uma vez e guardado no
  arquivo. Muda a cada cadastro ou troca. Acessível de qualquer PC da LAN.
- **Resposta indistinguível:** endereço errado, token inválido, sessão inválida ou papel errado recebem exatamente a
  resposta do fallback do SPA (mesmo status, headers e corpo).
- **Bundle separado:** o painel é uma entrada Vite própria; o bundle do aluno não contém rotas nem textos do painel. Um
  teste automatizado garante isso.
- **Nomes neutros:** código e specs usam "diagnóstico"/`ops`. Isso só evita chamar atenção; a segurança está nos itens
  acima e no item 4.

### 4. Proteção contra tentativas

- Comparações em tempo constante; mensagem de erro genérica em todo passo.
- 3 PINs errados invalidam o token de pré-PIN.
- 5 falhas por IP (em qualquer passo) bloqueiam o IP por 15 min.
- `X-Forwarded-For` só é considerado quando `NGROK_URL` ou `PUBLIC_URL` está configurado; senão vale `RemoteAddr`.

### 5. Coleta de IP e user-agent

- O backend passa a registrar o IP e o user-agent de cada aluno no `join` e no WebSocket, só em memória, visíveis apenas
  no painel. Somem quando a sala fecha.

### 6. Moderação

- **Remover aluno:** close WebSocket com o novo código `4003`. O aluno vê "Você foi removido pelo moderador da
  transmissão" e não reconecta sozinho.
- **Banir** matrícula e/ou IP até a sala fechar: o `join` responde `403` e o aluno vê a mesma mensagem.
- **Apagar mensagem:** sai do histórico e das fixadas; para todos vira "Mensagem apagada pelo moderador da transmissão".
- **Silenciar** aluno no chat por tempo definido; **trancar** novas entradas; **pausar** o chat; **aviso** do moderador
  fixado no chat.
- O professor vê o aluno sair da lista como numa saída comum, sem menção ao painel.

### 7. Dependência

- `golang.org/x/crypto` passa de indireta a direta, para o argon2id.

## Consequências

### Positivas

- Moderação real (remover, banir, silenciar, apagar), pedida desde a ADR 0010.
- Diagnóstico de aula (IP, navegador, métricas, log) sem acesso à máquina do professor.
- Ler o repositório não dá acesso: o cadastro depende do app desktop na própria máquina, e o endereço e a credencial
  são aleatórios por instalação.

### Negativas

- Primeira persistência do MLab, ainda que só de hashes (exceção à ADR 0005).
- Sem HTTPS na LAN, nome, senha e PIN trafegam em texto claro na rede local. Risco aceito, mitigado pelo PIN, pelo
  bloqueio por IP e pelo endereço aleatório. Fica resolvido onde houver HTTPS (ngrok ou a edição HTTPS).
- Quem tem acesso à máquina do professor, com o app aberto, consegue refazer o cadastro e trocar a credencial.
- IP e user-agent são dados pessoais: ficam só em memória, só no painel, e só pela duração da sala.
- Aumenta a superfície de ataque do backend (novas rotas e um WebSocket de painel), coberta pelos testes de segurança da
  ADR 0004.

## Impacto em specs/contracts/tasks

- Nova feature `spec-kit/specs/058-painel-de-diagnostico/` (spec, clarify, plan com Scope Lock, contracts, checklists,
  tasks, analyze).
- `spec-kit/specs/058-painel-de-diagnostico/contracts/`: rotas do painel, rota local de token, eventos WS novos
  (`chat-message-deleted`, `chat-muted`, `chat-paused`, `moderator-notice`), close `4003` e `403` no `join`.
- `spec-kit/specs/003-classroom-interaction/spec.md`: nota cruzada, pois banimento e silenciamento passam a ser cobertos
  pela 058.
- `spec-kit/specs/001-screen-share-core/contracts/`: close `4003` e `403` no `join`.
- `spec-kit/docs/adrs/0004-arquitetura-de-seguranca-e-testes-de-seguranca.md`: nota apontando os testes do painel.
- `spec-kit/docs/adrs/0005-operacao-lan-offline.md` e `0006-descontinuacao-do-login-e-sessao-local.md`: nota de exceção
  apontando para esta ADR.
- `docs/requirements/**`: espelho dos RF/RNF/RN novos.
- `AGENTS.md` §9: incluir esta ADR na lista de ADRs aprovadas.
- Versão: MINOR (`docs/versionamento.md` §2): funcionalidade nova e adições compatíveis em contrato, sem remover campo,
  rota ou evento.

## Aprovação humana

- Responsável: MateusARJ
- Data: 2026-12-04
