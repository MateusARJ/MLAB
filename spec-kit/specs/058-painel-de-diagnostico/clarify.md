# Clarify: Painel de Diagnóstico

Feature: `058-painel-de-diagnostico`
Status: CLOSED

Decisões do responsável em 2026-12-04 (perguntas do plano e aprovação da ADR 0013), mais as decisões técnicas
registradas abaixo, levadas ao responsável no fechamento do `analyze.md`.

## C-5801 — Onde o painel abre

- **Opções:** (A) rota oculta no navegador; (B) atalho no app desktop; (C) os dois.
- **Resposta aprovada:** **A**. Endereço servido pelo backend, sem link, botão ou menção em nenhuma tela.
- **Impacto em spec:** RF-5809 a RF-5811.

## C-5802 — Onde fica a credencial

- **Opções:** (A) arquivo local com hash; (B) variável de ambiente; (C) embutida no build.
- **Resposta aprovada:** **A**, argon2id, na pasta de dados do app desktop (ADR 0013 §2).
- **Impacto em spec:** RF-5801, RNF-5802.

## C-5803 — Como a credencial é criada

- **Opções:** (A) rota oculta só de localhost; (B) tela escondida no desktop; (C) comando no terminal.
- **Resposta aprovada:** **A**, reforçada pelo responsável: "o repositório é público; só quem está no app do professor
  pode ter acesso à URL de cadastro". Resultado: atalho oculto no app do professor + token de uso único criado com a
  chave de host + loopback. Nenhum caminho de cadastro fixo no código.
- **Impacto em spec:** RF-5802 a RF-5805, RF-5812, RN-5802.

## C-5804 — Quais salas

- **Resposta aprovada:** todas as salas ativas do backend.
- **Impacto em spec:** RF-5813.

## C-5805 — O que aluno e professor veem

- **Resposta aprovada (texto do responsável):**
  - aluno removido ou banido: "Você foi removido pelo moderador da transmissão";
  - mensagem apagada: "Mensagem apagada pelo moderador da transmissão", para todos;
  - professor: só vê o aluno sair da lista, sem menção ao painel.
- **Derivados (mesmo padrão):** "Você está silenciado pelo moderador da transmissão", "O chat está pausado pelo
  moderador da transmissão", "Aviso do moderador da transmissão", "A entrada nesta transmissão está fechada no
  momento.".
- **Impacto em spec:** RF-5820 a RF-5832, RN-5804.

## C-5806 — Duração do banimento

- **Resposta aprovada:** até a sala fechar, em memória.
- **Impacto em spec:** RF-5821, RN-5803.

## C-5807 — Proteção contra tentativas

- **Resposta aprovada:** bloqueio progressivo: 3 PINs errados invalidam o 1º passo; 5 falhas por IP bloqueiam por
  15 min; sessão de 30 min; respostas iguais a página inexistente.
- **Impacto em spec:** RF-5806 a RF-5810.

## C-5808 — Funções extras

- **Resposta aprovada:** banir e silenciar; controle da sala (trancar, pausar chat, aviso); métricas ao vivo; auditoria
  e exportação.
- **Impacto em spec:** RF-5815 a RF-5827.

## C-5809 — Métricas: o que o servidor consegue medir

- **Contexto:** a SFU encaminha RTP sem decodificar (AGENTS §2). FPS recebido só existe no navegador, que hoje não
  envia estatísticas ao servidor.
- **Decisão técnica:** o painel mostra estado da conexão, RTT, bitrate enviado, perda e jitter, lidos da SFU. FPS fica
  fora; pedir estatísticas ao navegador seria contrato novo e outra feature.
- **Impacto em spec:** RF-5815, §3 Não incluído.

## C-5810 — Mensagens privadas

- **Contexto:** o hub não guarda mensagens privadas (003, "histórico de mensagens privadas" fora de escopo).
- **Decisão técnica:** o painel vê e apaga só mensagens públicas. Guardar privadas para o painel mudaria a regra da 003
  e o caráter privado da conversa.
- **Impacto em spec:** RF-5814, RF-5824, §3 Não incluído.

## C-5811 — Remover × banir

- **Decisão técnica:** "remover" desconecta (o aluno pode entrar de novo pelo link); "remover e banir" também impede a
  volta. O painel oferece as duas ações e o ban por IP mostra quantos conectados compartilham o IP.
- **Impacto em spec:** RF-5820, RF-5821, §9.

## C-5812 — Atualização do painel

- **Contexto:** o plano previa um WebSocket próprio do painel.
- **Decisão técnica:** consulta HTTP a cada 2 s (sala aberta e log). Atende "ao vivo" para um único operador, sem um
  segundo protocolo nem conexão longa exposta (Princípio VII).
- **Impacto em spec:** RF-5816, RF-5819.

## C-5813 — Atalho e janela de cadastro

- **Decisão técnica:** `Ctrl+Shift+Alt+F12`, só com a janela principal do app em foco (`before-input-event`, não
  `globalShortcut`), para não capturar a combinação no sistema todo. Janela própria, sem preload, sandbox, navegação
  restrita à origem do backend.
- **Impacto em spec:** RF-5805.

## C-5814 — Nomes, IDs, versão

- **Nomes:** "diagnóstico"/`ops` no código, arquivos, variáveis (`MLAB_OPS_FILE`) e specs (ADR 0013 §3).
- **Faixa de IDs:** `US-580x`, `RF-58xx`, `RNF-580x`, `RN-580x`, `C-58xx`, `T58xx`.
- **ADR:** 0013, aprovada em 2026-12-04.
- **Impacto de versão:** **MINOR** (funcionalidade nova, adições compatíveis em contrato — `docs/versionamento.md` §2).

## C-5815 — Renovar a sessão antes de vencer

- **Pedido do responsável (2026-12-04):** "o moderador pode fazer login novamente antes do tempo acabar; deve ser
  exibido um alerta de que o tempo está acabando e de que ele pode recolocar as credenciais".
- **Decisão:** alerta quando faltam 5 min, sem bloquear o painel, com nome, senha e PIN; botão "Renovar sessão" no
  cabeçalho a qualquer momento; sem rota nova (mesmo login e PIN, mesmo bloqueio); o JWT novo substitui o antigo na
  memória da aba. Fechar o alerta adia para 1 min antes. Não há renovação silenciosa: a credencial é sempre pedida de
  novo, como no pedido.
- **Impacto em spec:** US-5802, RF-5834, spec §8.

## C-5816 — Log da transmissão do lado do professor

- **Pedido do responsável (2026-12-04):** "o painel tem o log da transmissão e do backend? preciso que o moderador
  tenha acesso".
- **Contexto:** o painel já mostra o log do backend (sinalização, SFU, ações do painel) e a auditoria por sala. Os
  eventos da transmissão do lado do professor (conexão WebRTC, captura, erros) ficam só no console da janela; o
  `mlab-main.log` registra só o processo principal.
- **Opções:** (A) app + transmissão; (B) só o `mlab-main.log` atual; (C) só o backend.
- **Resposta aprovada:** **A**. O app grava os avisos, erros e eventos de transmissão da janela no `mlab-main.log`,
  com tokens mascarados, e o painel mostra esse arquivo ao lado do log do backend.
- **Impacto em spec:** RF-5835 a RF-5837.

## C-5817 — Exportar o log

- **Pedido do responsável (2026-12-04):** "deve ser possível exportar o log também (baixar ele na máquina)".
- **Decisão:** botão "Baixar log" no painel, para a fonte selecionada (backend ou app do professor), gerando um
  `.txt` em UTF-8 com as linhas que o painel tem naquele momento (até 2.000 do backend; até 2.000 linhas / 1 MiB do
  app). O log não depende de sala, então não entra na exportação por sala.
- **Impacto em spec:** RF-5838, US-5806.

## C-5818 — Log separado dos alunos

- **Pedido do responsável (2026-12-04):** "queria o log separado dos alunos também, para ter o controle do que
  aconteceu e se algum saiu ou foi removido da transmissão por bug etc.; também deve ser exportável".
- **Contexto:** a auditoria registra conexões e desconexões, mas sem o motivo, e não registra as entradas recusadas.
- **Decisão:** o servidor registra o motivo de cada saída (lido do fechamento do WebSocket, do tempo esgotado do ping
  ou da ação que a causou) e as recusas do `join`; o painel monta a linha do tempo por aluno, com filtro, e a
  exporta em CSV/JSON (`kind=students`). Só dados que o servidor observa: erros dentro do navegador do aluno não são
  enviados ao servidor (seria outro contrato e outra feature).
- **Impacto em spec:** RF-5839 a RF-5841.

## Resultado

CLOSED — C-5801 a C-5818 respondidas; nenhuma ambiguidade em aberto.
