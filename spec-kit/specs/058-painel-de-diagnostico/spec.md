# Spec: Painel de Diagnóstico

Status: READY
Feature ID: `058-painel-de-diagnostico`
Origem: pedido do responsável em 2026-12-04. Implementa a ADR 0013 (exceções pontuais às ADRs 0005 e 0006).

## 1. Objetivo

Dar ao responsável pela instalação um painel separado, discreto e protegido para acompanhar e moderar as aulas:
ver as salas ativas, quem está conectado (com IP, navegador e qualidade da conexão), o log do backend e a auditoria, e
agir sobre a sala (remover, banir e silenciar alunos, apagar mensagens, trancar a sala, pausar o chat e publicar
avisos).

O painel não aparece para o aluno nem para o professor, e ler o repositório público não revela como acessá-lo.

## 2. Contexto

Verificado em 2026-12-04 na `main` @ `4c55dcc`:

- Não há IP nem user-agent guardados: `serveWS` (`signaling/handler.go`) e `handleJoin` (`room/handler.go`) não leem
  `RemoteAddr`, `X-Forwarded-For` nem `User-Agent`.
- O hub (`signaling/hub.go`) guarda as mensagens públicas em `chatHistory` (até 200), cada uma com `message_id`
  (`hubNewID`). As privadas não são guardadas, só repassadas.
- Não há remoção de aluno nem exclusão de mensagem. A única desconexão forçada é a de sessão (`4001`/`4002`, ADR 0010).
- A spec `003-classroom-interaction` deixa banimento e silenciamento fora de escopo.
- O log usa o pacote `log`, gravado em `MLAB_LOG_FILE` (`cmd/server/lifecycle.go`), sem buffer consultável.
- Não há limite de tentativas em rotas HTTP. O chat tem limite por participante (`chatTracker`).
- O papel no JWT é `professor` ou `aluno` (`auth/model.go`). `serveWS` só confere a sala quando o papel é `aluno`.
- As rotas protegidas do professor conferem `role == professor` no handler (`room/handler.go`, `room/files.go`).
- O SPA do aluno é servido por `spaHandler` (`cmd/server/main.go`): `GET` desconhecido recebe `index.html` (200);
  outro método recebe `404`.
- O build do web (`apps/web/dist`) entra no instalador como `resources/web` (`apps/desktop/package.json`).
- A SFU (`internal/webrtc/room.go`) tem uma `PeerConnection` por aluno (`subscribers`, chave = `participant_id`) e já lê
  o RTCP que o aluno devolve.

## 3. Escopo

### Incluído

- Credencial do painel (nome, senha, PIN) guardada só como hash num arquivo local; cadastro só pelo app do professor.
- Endereço do painel aleatório por instalação; respostas indistinguíveis de uma página inexistente.
- Entrada em dois passos com bloqueio progressivo.
- Visão de salas, participantes (IP, navegador, sistema, entrada, tempo conectado, métricas), chat público, log e
  auditoria.
- Moderação: remover, banir (matrícula/IP), silenciar, apagar mensagem pública, trancar a sala, pausar o chat, aviso.
- Exportação CSV/JSON de presença, chat e auditoria.
- Tratamento dos novos eventos no web do aluno e no app do professor.

### Não incluído

- Ver ou apagar mensagens privadas (não são guardadas — 003). **Nota (`066-historico-chat-privado`):** passam a ser guardadas em
  memória, mas o painel continua sem acesso a elas (RN-6602 da 066).
- FPS recebido pelo aluno (o servidor não decodifica a mídia; o navegador não envia esse dado).
- Persistência de qualquer coisa além do arquivo de credenciais (ADR 0013 §2).
- Vários usuários do painel, papéis dentro do painel, recuperação de senha por e-mail.
- Trocar senha/PIN pelo próprio painel (só pelo atalho no app do professor).
- HTTPS próprio do painel.

## 4. Atores

- **Responsável (operador do painel):** quem cadastrou a credencial pelo app do professor.
- **Professor:** usa o app desktop; não vê o painel nem menção a ele.
- **Aluno:** assiste pelo navegador; vê só os efeitos (remoção, silêncio, mensagem apagada, aviso).
- **Atacante na LAN:** conhece o código público, mas não tem o app do professor nem a credencial.

## 5. User Stories

### US-5801 — Cadastrar a credencial pelo app do professor

Como responsável, quero cadastrar nome, senha e PIN a partir do app do professor, para que só quem está na máquina do
professor consiga criar ou trocar o acesso.

- Dado o app do professor em foco, quando aperto o atalho oculto, então abre uma janela de cadastro.
- Quando informo nome, senha e PIN válidos, então vejo uma única vez o endereço do painel, com botão de copiar.
- Dado que alguém na LAN tenta abrir qualquer endereço de cadastro, então recebe a mesma página que um endereço
  inexistente.

### US-5802 — Entrar no painel em dois passos

Como responsável, quero entrar com nome e senha e, depois, com o PIN de 4 dígitos.

- Dado o endereço do painel, quando informo nome e senha corretos, então vejo a tela do PIN.
- Quando informo o PIN correto, então vejo o painel.
- Dado que erro o PIN 3 vezes, então volto ao primeiro passo.
- Dado que um IP errou 5 vezes, então ele fica bloqueado por 15 minutos, com a mesma mensagem genérica de erro.
- Dado que faltam 5 minutos para a sessão acabar, então vejo um alerta com o tempo restante e posso informar de novo
  nome, senha e PIN ali mesmo, sem sair da tela; a sessão volta a valer 30 minutos e nada do que eu estava vendo se
  perde.
- Dado que quero renovar antes do alerta, então o cabeçalho mostra o tempo restante e um botão "Renovar sessão".
- Dado que o tempo acaba sem renovação, então volto à tela de entrada.

### US-5803 — Acompanhar as salas

Como responsável, quero ver as salas ativas e, em cada uma, os alunos conectados com IP, navegador, sistema, horário
de entrada, tempo conectado e qualidade da conexão, além do chat público, do log do backend e da auditoria da sala.

### US-5804 — Moderar alunos

Como responsável, quero remover um aluno, removê-lo e bani-lo, banir uma matrícula ou um IP, e silenciá-lo no chat.

- O aluno removido vê "Você foi removido pelo moderador da transmissão" e não reconecta sozinho.
- O aluno banido que tenta entrar de novo vê a mesma mensagem.
- O aluno silenciado vê "Você está silenciado pelo moderador da transmissão" e não consegue enviar mensagens.
- O professor vê o aluno sair da lista, como numa saída comum.

### US-5805 — Moderar o chat e a sala

Como responsável, quero apagar uma mensagem pública, pausar o chat dos alunos, trancar novas entradas e publicar um
aviso.

- A mensagem apagada vira "Mensagem apagada pelo moderador da transmissão" para todos, inclusive para quem entra depois.
- Com o chat pausado, os alunos não enviam mensagens e veem o aviso de chat pausado.
- Com a sala trancada, novas entradas são recusadas; quem já está continua.
- O aviso aparece fixado no topo do chat de todos.

### US-5806 — Exportar a aula

Como responsável, quero baixar a presença, o chat e a auditoria da sala em CSV ou JSON enquanto a sala estiver ativa,
e baixar o log do backend ou do app do professor em texto.

## 6. Requisitos Funcionais

### Cadastro e credencial

- RF-5801: o backend lê e grava a credencial no arquivo indicado por `MLAB_OPS_FILE`. O arquivo guarda só hashes
  argon2id (com sal próprio) do nome, da senha e do PIN, e o caminho do painel. Sem a variável, o painel não existe.
- RF-5802: `POST /auth/ops-token` com `X-MLab-Host-Key` válido e vindo de loopback gera um token de cadastro aleatório
  (32 bytes, base64url), de uso único, válido por 5 min, e o devolve. Um novo token invalida o anterior. Sem chave
  válida ou fora de loopback, a resposta é a do fallback (RF-5810).
- RF-5803: `GET /<token>/` (e seus recursos estáticos) serve a tela de cadastro só com token válido, não usado, não
  vencido e requisição de loopback sem `X-Forwarded-For`. Caso contrário, fallback (RF-5810).
- RF-5804: `POST /<token>/api/setup` valida nome (3 a 64 caracteres), senha (10 a 128 caracteres) e PIN (exatamente 4
  dígitos), grava o arquivo, gera um caminho de painel novo (22 caracteres base64url, ≥ 128 bits), consome o token,
  invalida sessões do painel abertas e devolve o caminho. Dados inválidos → `400` com mensagem por campo; o token segue
  válido.
- RF-5805: o app do professor, com a janela principal em foco, reage ao atalho `Ctrl+Shift+Alt+F12` pedindo o token
  (RF-5802) e abrindo uma janela própria em `http://127.0.0.1:<porta>/<token>/`, sem preload e com navegação restrita
  a essa origem. O atalho não aparece em menu, botão, tooltip ou texto.

### Entrada

- RF-5806: `POST /<painel>/api/login` com nome e senha corretos devolve um token de pré-PIN de uso único, válido por
  2 min. Erro → `401` com `{"error": "Acesso negado."}`.
- RF-5807: `POST /<painel>/api/pin` com token de pré-PIN e PIN corretos devolve um JWT `role: "admin"` válido por
  30 min. Erro → `401` com a mesma mensagem. O 3º PIN errado do mesmo token de pré-PIN o invalida.
- RF-5808: 5 falhas (login ou PIN) do mesmo IP em 15 min bloqueiam esse IP por 15 min: login e PIN respondem `429`
  com `{"error": "Acesso negado."}`, mesmo com dados corretos. Comparações em tempo constante.
- RF-5834: renovação da sessão. O painel mostra no cabeçalho o tempo restante da sessão e o botão "Renovar sessão".
  Quando faltam 5 min, mostra um alerta que não bloqueia o painel: "Sua sessão termina em M:SS. Informe suas
  credenciais para continuar." com os campos de nome e senha e, depois, o PIN. A renovação usa as mesmas rotas de
  login e PIN (RF-5806, RF-5807), com o mesmo bloqueio (RF-5808); o JWT novo substitui o anterior na memória da aba,
  sem recarregar a página nem perder o estado da tela. Fechar o alerta adia o aviso até faltar 1 min. Erro na
  renovação mantém a sessão atual até o fim do prazo. Sem renovação, ao vencer, a tela volta ao login.
- RF-5809: toda rota `/<painel>/api/*` (exceto login e PIN) exige `Authorization: Bearer <JWT admin>`. Token ausente,
  inválido, vencido ou de outro papel → fallback (RF-5810).

### Camuflagem

- RF-5810: caminho de painel errado, token de cadastro inválido, sessão inválida ou chave de host inválida recebem a
  mesma resposta do fallback do SPA para o mesmo método e caminho (status, headers e corpo).
- RF-5811: o painel é um bundle próprio (`apps/web/dist-ops`), servido só sob `/<token>/` e `/<painel>/`. O build do
  aluno (`apps/web/dist`) não contém código, rotas nem textos do painel.
- RF-5812: código, nomes de arquivo, variáveis e textos do repositório usam o termo "diagnóstico"/`ops`. Nenhum caminho
  fixo de cadastro ou de painel existe no código.

### Visão

- RF-5813: `GET /<painel>/api/rooms` lista as salas ativas: id, título, professor, status, criada em, alunos
  conectados, trancada, chat pausado.
- RF-5814: `GET /<painel>/api/rooms/{roomId}` devolve a sala com os participantes conectados: id, papel, nome,
  matrícula, IP, user-agent, navegador, sistema, entrou em, silenciado até, e métricas (RF-5815); as mensagens públicas
  (incluindo apagadas); banimentos; trancada; chat pausado; aviso atual.
- RF-5815: métricas por aluno, lidas da SFU: estado da conexão WebRTC, RTT (par ICE ativo), bitrate enviado (kbps, média
  desde a leitura anterior, mín. 1 s), perda de pacotes (fração do último Receiver Report) e jitter. Aluno sem
  `PeerConnection` → métricas vazias.
- RF-5816: o backend guarda em memória as últimas 2.000 linhas do log. `GET /<painel>/api/logs?after=<seq>` devolve as
  linhas com número maior que `seq`.
- RF-5835: o app do professor grava no `mlab-main.log` (pasta de dados, `logs/`), além do que já grava, as mensagens
  da janela principal de nível aviso ou erro e as de transmissão (prefixos `[WebRTC Publisher]` e `[Capture]`), com
  o prefixo `[Janela]`. Qualquer `token=<valor>` e o valor da chave de host são mascarados antes de gravar. O hook de
  publicação registra as mudanças de estado da conexão WebRTC e do WebSocket de sinalização.
- RF-5836: o backend lê o log do app do professor no arquivo indicado por `MLAB_APP_LOG_FILE`.
  `GET /<painel>/api/logs?source=app&after=<seq>` devolve as últimas 2.000 linhas (lidas do fim do arquivo, no máximo
  1 MiB), numeradas pela posição em bytes do início de cada linha; `source=backend` (padrão) mantém o RF-5816. Sem a variável ou sem o
  arquivo, a lista vem vazia.
- RF-5837: o painel mostra o log com a seletora "Backend | App do professor", o mesmo filtro por texto e a mesma
  atualização a cada 2 s.
- RF-5838: o painel baixa o log escolhido (backend ou app do professor) para a máquina do operador:
  `GET /<painel>/api/logs/export?source=backend|app` devolve todas as linhas guardadas (backend) ou lidas (app) em texto
  UTF-8, uma por linha, com `Content-Disposition: attachment; filename="log-<source>-<AAAAMMDD-HHMM>.txt"`. Sem
  linhas, o arquivo vem vazio.
- RF-5839: cada saída de participante entra na auditoria com o motivo: "saiu da transmissão" (o navegador fechou a
  conexão: fechou a aba, recarregou, saiu), "sem resposta do navegador (provável queda de rede)" (o servidor deixou de
  receber o ping), "conexão interrompida" (erro de rede sem fechamento), "sessão substituída por outra conexão do
  mesmo aluno" (4001), "removido pelo moderador" (4003) e "sala encerrada". O detalhe guarda também o código de
  fechamento, quando houver.
- RF-5840: as entradas recusadas no `join` entram na auditoria como `refused`, com o motivo: matrícula ou IP banidos,
  sala trancada, matrícula já conectada, sala cheia.
- RF-5841: log dos alunos. O painel mostra a linha do tempo de cada aluno da sala (entrada, conexões, saídas com o
  motivo, recusas e ações do moderador sobre ele), com filtro por aluno. `GET
  /<painel>/api/rooms/{roomId}/export?kind=students&format=csv|json` baixa esse log, ordenado por aluno e hora.
- RF-5817: auditoria em memória por sala (até 2.000 eventos, descartada quando a sala fecha): entrada (join), conexão
  e desconexão do WebSocket, recusa por ban ou tranca, e cada ação do painel, com data/hora, IP e alvo.
  `GET /<painel>/api/rooms/{roomId}/audit` a devolve.
- RF-5818: `GET /<painel>/api/rooms/{roomId}/export?kind=presence|chat|audit&format=csv|json` baixa o arquivo
  (`Content-Disposition: attachment`). CSV em UTF-8 com BOM e `;` como separador.
- RF-5819: o painel atualiza a sala aberta e o log a cada 2 s, sem recarregar a página.

### Moderação

- RF-5820: remover (`POST .../participants/{pid}/kick`, `{"ban": false}`) fecha o WebSocket do aluno com
  `4003 Removed By Moderator` e fecha a `PeerConnection` dele na SFU. Com `{"ban": true}`, também bane a matrícula.
  Só vale para `role: aluno`.
- RF-5821: banir (`POST .../bans`, `{"student_id"}` e/ou `{"ip"}`) vale até a sala fechar. Banir também remove
  (RF-5820) quem está conectado com essa matrícula ou IP. `DELETE .../bans` desfaz.
- RF-5822: `join` de matrícula ou IP banidos → `403` com `{"error": "Você foi removido pelo moderador da
  transmissão."}`, logo depois de a sala ser encontrada e não estar encerrada. WebSocket de aluno banido (token antigo) → recusado
  com `4003`, sem entrar na sala.
- RF-5823: silenciar (`POST .../participants/{pid}/mute`, `{"minutes": 5|15|60|0}`, 0 = até a sala fechar) faz o hub
  recusar `chat-message` do aluno com o erro `CHAT_MUTED` e envia `chat-muted` com `until`. `DELETE .../mute` desfaz e
  envia `chat-muted` com `muted: false`. O silêncio vale por matrícula, inclusive após reconectar.
- RF-5824: apagar (`DELETE .../messages/{messageId}`) troca, no histórico, o conteúdo da mensagem pública por vazio
  com `deleted: true`, remove a fixação e envia `chat-message-deleted` a todos. Mensagem inexistente → `404` JSON.
- RF-5825: trancar (`POST .../lock`, `{"locked"}`): com a sala trancada, `join` → `403` com `{"error": "A entrada
  nesta transmissão está fechada no momento."}`. Quem já está conectado e reconecta com o próprio token segue
  entrando.
- RF-5826: pausar o chat (`POST .../chat-pause`, `{"paused"}`): com o chat pausado, o hub recusa `chat-message` de
  aluno com `CHAT_PAUSED`; o professor segue enviando. O hub envia `chat-paused` a todos e ao novo participante no
  registro.
- RF-5827: aviso (`POST .../notice`, `{"text"}` de 1 a 300 caracteres, vazio remove): o hub guarda um aviso por sala,
  envia `moderator-notice` a todos e ao novo participante no registro. O texto passa pela mesma sanitização do chat.
- RF-5828: toda ação do painel entra na auditoria (RF-5817) e no log com o prefixo `[ops]`, sem dados de credencial.

### Clientes

- RF-5829: web do aluno: close `4003` → sem reconexão, volta à tela de entrada com "Você foi removido pelo moderador
  da transmissão"; `403` no `join` mostra a mensagem recebida (comportamento atual).
- RF-5830: web do aluno e app do professor: `chat-message-deleted` e `chat-history` com `deleted: true` mostram
  "Mensagem apagada pelo moderador da transmissão" no lugar do conteúdo; a mensagem deixa de estar fixada.
- RF-5831: web do aluno: `chat-muted` desabilita o campo do chat e mostra "Você está silenciado pelo moderador da
  transmissão" até `until` ou até `muted: false`; `chat-paused` desabilita o campo com "O chat está pausado pelo
  moderador da transmissão"; os erros `CHAT_MUTED`/`CHAT_PAUSED` mostram o mesmo texto como aviso.
- RF-5832: web do aluno e app do professor: `moderator-notice` mostra o texto fixado no topo do chat com o rótulo
  "Aviso do moderador da transmissão"; texto vazio remove. No app do professor, `chat-paused` mostra "O chat dos alunos
  está pausado", sem bloquear o campo.

### Papéis

- RF-5833: `serveWS` aceita só `role` `professor` ou `aluno`; outro papel → `403` sem upgrade. As rotas do professor e
  de arquivos recusam o JWT `admin` (comportamento atual, coberto por teste).

## 7. Requisitos Não Funcionais

- RNF-5801 — segurança: toda decisão é do servidor (Princípio II); o painel só exibe e pede.
- RNF-5802 — segredo: nenhum valor de credencial, token de cadastro, pré-PIN ou JWT vai para log, auditoria ou
  exportação; o arquivo nunca guarda texto claro; permissões `0600` onde o sistema suportar.
- RNF-5803 — concorrência: ações sobre o hub rodam na goroutine `run` (por comando enviado ao hub); leituras de outras
  goroutines usam cópias. Testes com `-race` quando disponível.
- RNF-5804 — custo: argon2id com parâmetros que levem 50–300 ms por verificação na máquina do professor; o snapshot da
  sala não bloqueia o hub por mais que a cópia do estado.
- RNF-5805 — compatibilidade: só adições em contrato (rotas, eventos, campo `deleted`, close `4003`, `403` no `join`).
- RNF-5806 — privacidade: IP e user-agent só em memória, só no painel e nas exportações, descartados com a sala.
- RNF-5807 — dependências: só `golang.org/x/crypto` promovida a direta (ADR 0013 §7). Nada novo no npm.

## 7.1 Regras de Negócio

- RN-5801: o operador do painel é um papel `admin` distinto, sem acesso às rotas do professor ou do aluno.
- RN-5802: a credencial só é criada ou trocada pela máquina do professor, com o app aberto (atalho + token + loopback).
- RN-5803: banimento, silêncio, tranca, pausa e aviso valem só enquanto a sala existir.
- RN-5804: o professor não recebe nenhum aviso de que o painel agiu, além do efeito visível (aluno sai, mensagem
  apagada, aviso, chat pausado).

## 8. Estados e Erros

| Situação | Evento | Resultado |
|---|---|---|
| sem `MLAB_OPS_FILE` | qualquer rota do painel | fallback (RF-5801, RF-5810) |
| chave de host inválida ou fora de loopback | `POST /auth/ops-token` | fallback (RF-5802) |
| token de cadastro vencido/usado/errado ou fora de loopback | `GET /<token>/` | fallback (RF-5803) |
| sem credencial cadastrada | `GET /<qualquer>/` | fallback |
| nome/senha errados | login | `401` "Acesso negado." (RF-5806) |
| 3º PIN errado | pin | `401`; pré-PIN invalidado (RF-5807) |
| 5 falhas do IP em 15 min | login/pin | `429` "Acesso negado." por 15 min (RF-5808) |
| JWT ausente/inválido/outro papel | API do painel | fallback (RF-5809) |
| faltam 5 min da sessão | painel | alerta com o tempo e o formulário de renovação (RF-5834) |
| renovação com erro | login/pin | sessão atual segue até vencer; conta para o bloqueio (RF-5834, RF-5808) |
| sessão vencida | painel | volta à tela de entrada (RF-5834) |
| matrícula ou IP banido | `join` | `403` mensagem de remoção (RF-5822) |
| sala trancada | `join` | `403` mensagem de entrada fechada (RF-5825) |
| sala trancada, aluno reconectando com o próprio token | WS | entra (RF-5825) |
| aluno removido | WS | close `4003`, sem reconexão (RF-5820, RF-5829) |
| aluno banido com token antigo | WS | recusado com `4003`, sem entrar na sala (RF-5822) |
| aluno silenciado ou chat pausado | `chat-message` | erro `CHAT_MUTED`/`CHAT_PAUSED` (RF-5823, RF-5826) |
| sala fechada | qualquer ação | `404` JSON "sala não encontrada" |
| JWT `admin` em rota do professor ou WS | — | `403` (RF-5833) |

## 9. Edge Cases

- IP compartilhado (NAT, ngrok sem `X-Forwarded-For` confiável): banir o IP afeta todos atrás dele. O painel mostra
  quantos conectados compartilham o IP antes de confirmar.
- Via ngrok, `X-Forwarded-For` só é usado quando `NGROK_URL` ou `PUBLIC_URL` está configurado (ADR 0013 §4).
- Backend reiniciado: sessões do painel caem (segredo JWT por execução); credencial e caminho continuam no arquivo.
- Arquivo corrompido ou ilegível: o painel não existe (fallback) e o log registra `[ops] credencial indisponível`, sem
  o conteúdo.
- Recadastro: gera novo caminho; o antigo vira fallback; sessões abertas são invalidadas.
- Aluno removido que abre o link de novo sem ban: pode entrar (remoção não é ban).
- Mensagem apagada que estava fixada: deixa de estar fixada para todos.
- Silenciar o professor, remover o professor ou banir sem alvo: recusado com `400`.
- Dois painéis abertos ao mesmo tempo: permitido; cada ação é auditada.

## 10. Dados/Contratos impactados

- Novo `contracts/ops-api.md`: rotas do painel, do cadastro e `POST /auth/ops-token`.
- Novo `contracts/signaling-moderation.md`: close `4003`, eventos `chat-message-deleted`, `chat-muted`, `chat-paused`,
  `moderator-notice`, erros `CHAT_MUTED`/`CHAT_PAUSED`, campo `deleted` em `chat-message`/`chat-history`.
- `001-screen-share-core/contracts/signaling.md`: close `4003` na tabela e referência ao novo contrato.
- `001-screen-share-core/contracts/room-api.md`: `403` no `join` (banido, sala trancada).
- `packages/types`: tipos dos eventos novos e do campo `deleted`.
- `docs/requirements/functionals/RF009-chat-de-texto-em-tempo-real.md`: nota sobre exclusão, silêncio e pausa (espelho).

## 11. Critérios de Sucesso

- Testes Go: arquivo de credencial (hash, verificação, arquivo inválido); token de cadastro (uso único, vencido,
  loopback, chave de host); login/PIN/bloqueio; fallback byte a byte; JWT de outro papel; snapshot com IP/UA;
  kick/ban/mute/delete/lock/pause/notice no hub; `join` 403; WS com papel `admin` → 403; log buffer; auditoria;
  exportação.
- Teste do build: o `dist` do aluno não contém marcadores do painel.
- Testes web e desktop: textos de remoção, mensagem apagada, silêncio, pausa e aviso.
- Validação manual (spec §5) num cenário com professor, dois alunos de navegadores diferentes e outro PC na LAN.

## 12. Perguntas que bloqueiam a implementação

- [x] Nenhuma. Respondidas em `clarify.md` (C-5801 a C-5818).
