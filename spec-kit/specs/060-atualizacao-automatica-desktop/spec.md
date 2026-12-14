# Spec: Atualização automática do app do professor

Status: READY
Feature ID: `060-atualizacao-automatica-desktop`
Origem: pedido do responsável; decisão arquitetural na ADR 0015 (aprovada em 2026-12-14).

## 1. Objetivo

Hoje o professor só recebe correções e funcionalidades novas se baixar o instalador na página de Releases e instalar
por cima. Muitas instalações ficam em versões antigas. O app do professor deve descobrir sozinho que há versão nova e,
onde a plataforma permite sem custo, baixá-la e instalá-la, sem nunca atrapalhar uma aula nem depender de internet para
funcionar (ADR 0005, ADR 0015).

## 2. Contexto

Verificado em 2026-12-14 na `main` @ `3db28b8` (versão 2.6.0):

- `apps/desktop/package.json`: `electron-builder` ^24.13, `build.publish` GitHub (`MateusARJ/MLAB`),
  `win.publisherName: "MLab Team"`, NSIS `perMachine: true`, `deleteAppDataOnUninstall: true`;
- o build já gera `latest.yml`, `latest-linux.yml`, `latest-mac.yml` e `resources/app-update.yml`, mas
  `.github/workflows/build-all.yml` não os envia para a release (`release_files`);
- a release nasce em rascunho e só é publicada `--latest` quando os três builds passam (ADR 0011);
- o encerramento do app é único: `before-quit` → `shutdown()` → sala ativa → overlay → backend → `app.exit(0)`
  (`apps/desktop/src/main/main.ts`, feature 034);
- o renderer informa a sala ativa ao main por `set-active-room` (com sala ao entrar, `null` ao sair);
- a pasta de dados do app (`userData`) guarda o arquivo de credenciais do painel (`ops.json`, ADR 0013) e os logs; a
  chave de host é gerada por execução e não fica em disco (ADR 0006);
- a edição HTTPS (`edicao/https-lan`) publica no mesmo repositório, com tags `https-v*`, `--latest=false` e
  `appId com.mlab.classroom.https`;
- o rodapé "MLab vX.Y.Z · Sobre" e o diálogo "Sobre" existem nas telas de identificação e de dashboard (feature 021).

## 3. Escopo

### Incluído

- verificação de versão nova no GitHub Releases, silenciosa e opcional (internet não é requisito);
- download em segundo plano e instalação no Windows (NSIS) e no Linux AppImage;
- aviso com link para a página da release no macOS e no Linux `.deb`;
- aviso ao professor e ação "Reiniciar e atualizar";
- instalação ao fechar o app quando a atualização já foi baixada;
- ação "Verificar agora" e preferência "Verificar atualizações automaticamente";
- envio dos metadados de atualização (`latest*.yml`) na release da edição principal;
- desligamento do recurso na edição HTTPS.

### Não incluído

- assinatura de código (Windows ou macOS);
- instalação automática no macOS e no `.deb`;
- rollout gradual (`stagingPercentage`), canais beta ou downgrade;
- atualização do web app dos alunos (servido pelo backend embarcado, já atualizado junto com o app);
- mudança do modo de instalação do Windows (`perMachine` → `perUser`);
- criação do ruleset de tag no GitHub (configuração do repositório, fora do código; registrada no `converge.md`).

## 4. Atores

- **Professor:** usa o app desktop, recebe o aviso e decide quando reiniciar.
- **Responsável pelo MLab:** publica a release; com isso as instalações passam a recebê-la.

## 5. User Stories

### US-6001 — Saber que há versão nova

Como professor, quero ser avisado de que existe uma versão nova do MLab, para não ficar numa versão com bugs já
corrigidos.

- Dado que o app está aberto, com internet e sem sala ativa, quando existe uma release publicada mais nova que a
  instalada, então vejo um popup com o número da versão nova quando ela estiver pronta para instalar (ou, no macOS e
  no `.deb`, disponível para baixar), além do aviso no rodapé.
- Dado que fechei o popup com "Depois", então ele não aparece de novo para a mesma versão até eu reabrir o app; o
  aviso do rodapé continua.
- Dado que estou sem internet, quando o app verifica, então nada aparece e o app funciona normalmente.

### US-6002 — Atualizar sem passo manual (Windows e AppImage)

Como professor, quero que a atualização seja baixada sozinha e instalada quando eu quiser, para não ter de procurar o
instalador.

- Dado que a versão nova foi baixada, quando escolho "Reiniciar e atualizar", então o app encerra, instala a versão
  nova e abre de novo nela.
- Dado que a versão nova foi baixada e não escolhi reiniciar, quando fecho o app normalmente, então a versão nova é
  instalada e a próxima abertura já está nela.

### US-6003 — Baixar manualmente onde não há instalação automática (macOS e .deb)

Como professor no macOS ou no Linux com `.deb`, quero um botão que abra a página da versão nova, para baixá-la eu
mesmo.

- Dado que há versão nova, quando aciono "Baixar", então o navegador abre a página da release no GitHub.

### US-6004 — A aula nunca é afetada

Como professor, quero que a atualização nunca interfira numa aula em andamento.

- Dado que tenho sala ativa, então o app não verifica, não inicia download e não oferece "Reiniciar e atualizar".
- Dado que um download está em andamento, quando abro uma sala, então o download é cancelado.

### US-6005 — Controlar a verificação

Como professor (ou técnico do laboratório), quero desligar a verificação automática e verificar quando eu quiser.

- Dado que desliguei "Verificar atualizações automaticamente", então o app não verifica sozinho, e a escolha vale nas
  próximas aberturas.
- Dado que aciono "Verificar agora", então o app verifica na hora (sem sala ativa) e mostra o resultado: "versão mais
  recente", "versão nova disponível" ou "não foi possível verificar".

## 6. Requisitos Funcionais

- RF-6001: o app verifica se há versão nova consultando a release marcada como **Latest** do repositório do MLab no
  GitHub. Rascunhos e releases não marcadas como Latest (como as `https-*`) nunca são oferecidos (US-6001).
- RF-6002: a verificação automática acontece 2 s depois de toda abertura do app, sem intervalo mínimo, e ao voltar
  ao dashboard (sala encerrada), no máximo uma vez por hora desde a última verificação automática concluída (horário
  persistido), com timeout de 30 s (C-6003 revista) (US-6001).
- RF-6003: sem internet, com timeout ou com qualquer erro, a verificação automática não mostra nada ao professor; o
  erro vai só para o log do main (US-6001).
- RF-6004: com sala ativa (`set-active-room` com sala), o app não verifica, não inicia download, cancela um download em
  andamento e não oferece "Reiniciar e atualizar". Ao voltar ao dashboard, o fluxo é retomado (US-6004).
- RF-6005: no Windows (NSIS) e no Linux rodando como AppImage, ao encontrar versão nova o app a baixa em segundo plano
  e, concluído o download, oferece "Reiniciar e atualizar" (US-6002).
- RF-6006: "Reiniciar e atualizar" encerra o app pelo procedimento único de encerramento (034) e só depois de sala,
  overlay e backend encerrados lança a instalação; ao fim, o app abre na versão nova (C-6005) (US-6002).
- RF-6007: com a versão nova baixada, fechar o app normalmente também a instala, no fim do mesmo procedimento e sem
  reabrir o app. Encerramento por sinal do sistema (`SIGINT`/`SIGTERM`) não instala (C-6005) (US-6002).
- RF-6008: no macOS e no Linux `.deb`, o app só avisa e oferece "Baixar", que abre a página da release no navegador
  padrão. O endereço aberto é montado no main a partir do repositório e da versão; o renderer não envia URL (US-6003).
- RF-6009: o professor pode desligar "Verificar atualizações automaticamente" (ligada por padrão). A preferência
  persiste entre aberturas (US-6005).
- RF-6010: "Verificar agora", no diálogo "Sobre", faz uma verificação imediata, mesmo com a preferência desligada, e
  mostra o resultado (mais recente / nova disponível / falha). A caixa "Verificar atualizações automaticamente" fica
  no mesmo diálogo. O diálogo só existe fora da sala (C-6001) (US-6005).
- RF-6011: a atualização preserva a pasta de dados do app, incluindo o arquivo de credenciais do painel (ADR 0013).
- RF-6012: a release da edição principal inclui `latest.yml`, `latest-linux.yml` e `latest-mac.yml`; releases de tag
  `https-*` não os incluem.
- RF-6013: no build da edição HTTPS o recurso fica desligado: nenhuma verificação, nenhum aviso, nenhuma ação de
  atualização visível.
- RF-6014: o rodapé das telas de identificação e de dashboard (021) mostra o estado da atualização: baixando (com
  progresso em %), pronta ("Reiniciar e atualizar") ou só disponível ("Baixar", macOS/.deb). Nos demais estados, o
  rodapé fica como na 021. A tela da sala não muda (C-6001).
- RF-6015: quando a atualização fica pronta (Windows/AppImage) ou disponível (macOS/.deb), sem sala ativa, um popup
  dentro da janela do MLab avisa com a versão e oferece "Reiniciar e atualizar" (ou "Baixar") e "Depois". "Depois" e
  Esc fecham o popup sem efeito, e ele não reaparece para a mesma versão nesta execução do app; a instalação ao fechar
  (RF-6007) e o aviso do rodapé continuam. O popup nunca aparece com sala ativa nem no modo `off`; se a sala abrir com
  ele visível, ele some. O foco inicial fica em "Depois", para um Enter ou espaço por engano não reiniciar o app
  (C-6010 revista) (US-6001, US-6002, US-6003).

## 7. Requisitos Não Funcionais

- RNF-6001 — segurança: o updater roda só no processo main. O renderer recebe o estado por IPC (`contextBridge`) e só
  pode pedir ações sem parâmetros (verificar, instalar, abrir download, mudar a preferência). Nenhuma URL ou caminho
  vem do renderer (AGENTS §6 e §8).
- RNF-6002 — integridade: o arquivo baixado é aceito só se o `sha512` conferir com o do `latest*.yml` da release
  (comportamento do `electron-updater`). A verificação de publisher do Windows fica desligada (ADR 0015 §3).
- RNF-6003 — rede: nenhuma verificação ou download com sala ativa; no Windows, o download é diferencial (`.blockmap`)
  quando possível.
- RNF-6004 — observabilidade: verificação, resultado, início/cancelamento/fim do download e instalação são registrados
  no log do main (`mlab-main.log`).
- RNF-6005 — dependências: só `electron-updater`, em versão exata, compatível com `electron-builder` 24.
- RNF-6006 — acessibilidade: o aviso e as ações são botões alcançáveis pelo teclado; o progresso tem texto, não só cor.

## 7.1 Regras de Negócio

- RN-6001: a versão oferecida é sempre a da release Latest e só se for maior que a instalada (sem downgrade).
- RN-6002: a preferência é o único dado gravado pela feature (`userData/update.json`, ADR 0015 §4): a preferência e o
  horário da última verificação automática. Nenhum dado pessoal.

## 8. Estados e Erros

| Estado | Evento | Resultado esperado |
|---|---|---|
| Ocioso | 2 s após abrir (sempre) / volta ao dashboard com 1 h vencida, preferência ligada | verificando |
| Qualquer | sala ativa | não verifica; download cancelado; sem "Reiniciar e atualizar" |
| Verificando | sem versão nova | ocioso (nada aparece; em "Verificar agora": "versão mais recente") |
| Verificando | erro, offline ou timeout | ocioso (nada aparece; em "Verificar agora": "não foi possível verificar") |
| Verificando | versão nova, Windows/AppImage | baixando, com progresso |
| Verificando | versão nova, macOS/.deb | disponível para baixar ("Baixar" no rodapé e no popup, RF-6015) |
| Baixando | concluído | pronta ("Reiniciar e atualizar" no rodapé e no popup, RF-6015) |
| Baixando | erro | ocioso; tenta de novo na próxima verificação |
| Pronta | "Reiniciar e atualizar" | encerramento único → instalação → app abre na versão nova |
| Pronta | professor fecha o app | encerramento único → instalação |
| Qualquer | build da edição HTTPS | desligado (nada aparece) |

## 8.1 Edge Cases

- Professor sem permissão de administrador no Windows: o UAC da instalação é recusado; o app continua na versão
  atual e a atualização volta a ficar pronta na próxima verificação (o arquivo baixado fica no cache do updater). A
  opção de desligar existe para esse laboratório.
- Release publicada com só uma ou duas plataformas: impossível, a release só sai do rascunho com os três builds.
- App em desenvolvimento (`npm run dev`, não empacotado): o recurso fica desligado.
- Linux AppImage movido ou apagado durante o download: o erro vai para o log e o estado volta a ocioso.
- Duas instâncias: a trava de instância única (main.ts) já impede.
- Desligamento ou logoff do Windows com a atualização pronta: o app encerra sem instalar; instala no próximo fechamento
  normal (C-6005).
- Linux `.deb`: o `electron-updater` escolheria o `DebUpdater` (beta); o app força o modo aviso (C-6006).

## 9. Dados/Contratos impactados

- Novos canais IPC entre renderer e main do desktop (verificar, instalar, abrir download, ler estado, mudar
  preferência, evento de estado): `contracts/ipc-update.md`, registrados no `desktop-ipc.md` da 003 (C-6002).
- Novo tipo `UpdateState` em `packages/types`, adição compatível (C-6002).
- Nova chave `mlab.autoUpdate` no topo do `apps/desktop/package.json` (C-6007).
- `.github/workflows/build-all.yml`: novos assets na release.
- Nenhuma mudança HTTP, WebSocket ou no backend.

## 10. Critérios de Sucesso

- Testes do desktop cobrem: offline silencioso, nada com sala ativa, cancelamento ao abrir sala, modo aviso no
  macOS/.deb, preferência desligada, edição HTTPS desligada, e os estados da tabela §8.
- E2E local (versões N e N+1 servidas localmente): aviso → download → "Reiniciar e atualizar" → app na N+1; fechar o
  app também instala; nenhum backend órfão; `ops.json` preservado; sem rede nada aparece; abrir sala cancela o
  download.
- Primeira release com o recurso: `gh release view` lista os três `latest*.yml`; o primeiro update automático real é o
  da release seguinte.

## 11. Fora de Escopo explícito

- Assinatura de código e reativação da verificação de publisher.
- Instalação automática no macOS e no `.deb`.
- Rollout gradual, canais beta, downgrade.
- Atualização forçada (o professor sempre decide quando reiniciar, ou atualiza ao fechar).

## 12. Perguntas que bloqueiam a implementação

- [x] Nenhuma — respondidas em `clarify.md` (C-6001 a C-6010; C-6001 e C-6003 revistas depois do E2E).
