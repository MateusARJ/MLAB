# ADR 0015 — Atualização automática do app do professor pelo GitHub Releases

Status: APROVADA
Data: 2026-12-14
Feature impactada: `060-atualizacao-automatica-desktop` (nova); exceções pontuais às ADRs 0005 e 0013; complementa as
ADRs 0007 e 0011.

## Contexto

Hoje o professor atualiza o MLab baixando o instalador novo na página de Releases e instalando por cima. Na prática,
muitas instalações ficam em versões antigas, com bugs já corrigidos.

O que já existe:

- `electron-builder` ^24.13 com `build.publish` apontando para o GitHub (`MateusARJ/MLAB`), e o build já gera os
  metadados de atualização (`latest.yml`, `latest-linux.yml`, `latest-mac.yml` e `resources/app-update.yml`).
- `.github/workflows/build-all.yml`: a tag `v*` cria a release em rascunho, os três builds enviam os instaladores, e
  só então a release é publicada como `--latest` (ADR 0011). Os `latest*.yml` **não** são enviados.
- O repositório é público: download de Releases e Actions (inclusive macOS) sem custo e sem token no app.
- Nenhum instalador é assinado com certificado de código. O Windows usa NSIS `perMachine` (pede UAC).
- A edição HTTPS (`edicao/https-lan`, ADR 0008) publica no mesmo repositório, com tags `https-v*`,
  `appId com.mlab.classroom.https` e `--latest=false`.

Três decisões vigentes são afetadas:

- **ADR 0005**: operação LAN offline; nada depende de internet.
- **ADR 0013 §2**: o arquivo de credenciais do painel é o único dado persistido; qualquer outra persistência exige ADR.
- **ADR 0007/0011**: a release é só a tag; publicar a release passa a ter efeito nas máquinas dos professores.

## Problema

Como o app do professor pode descobrir, baixar e instalar versões novas sozinho:

1. só com ferramentas gratuitas;
2. sem depender de internet para dar aula e sem atrapalhar uma aula em andamento;
3. sem certificado de assinatura de código pago;
4. sem que a edição HTTPS seja "atualizada" para a edição principal?

## Opções consideradas

### Opção A — Manter a atualização manual

- Custo zero de implementação.
- Não resolve o problema: as instalações continuam desatualizadas.

### Opção B — Só avisar que há versão nova (todas as plataformas)

- Checa a release mais recente e mostra um botão que abre a página de download.
- Simples e sem risco de instalação, mas mantém o passo manual que causa o problema.

### Opção C — Atualização automática com `electron-updater` e GitHub Releases

- Biblioteca do mesmo projeto do `electron-builder` (MIT), que já gera os metadados.
- Download em segundo plano e instalação ao fechar; diferencial no Windows (`.blockmap`).
- Sem assinatura, exige desligar a verificação de publisher do Windows; macOS não instala sem Developer ID.

### Opção D — Servidor de update próprio ou serviço pago

- Contraria o requisito de custo zero e acrescenta infraestrutura a manter.

## Decisão

**Opção C**, com as regras abaixo. Onde a plataforma não permite instalar sem custo, vale a Opção B.

### 1. Canal externo opcional (exceção à ADR 0005)

- O app consulta `github.com/MateusARJ/MLAB` pelo provider `github` do `electron-updater`, que resolve a versão pela
  release marcada como **Latest**. Rascunhos e releases `https-*` (`--latest=false`) nunca são oferecidos.
- A internet continua opcional: checagem silenciosa, com timeout; sem internet ou com erro, nada aparece e nada é
  registrado para o professor além do log do main.
- Nada acontece com sala ativa: não checa, não inicia download e **cancela** um download em andamento quando uma sala
  é aberta. Checa ao abrir o app (com atraso inicial) e ao voltar ao dashboard, com intervalo mínimo entre checagens
  (valores fechados na spec 060).

### 2. Comportamento por plataforma

| Plataforma | Modo |
|---|---|
| Windows (NSIS) | automático: baixa em segundo plano, instala ao fechar o app ou em "Reiniciar e atualizar" |
| Linux AppImage | automático, só quando o app roda como AppImage |
| Linux `.deb` | só aviso, com botão que abre a página da release |
| macOS | só aviso, com botão que abre a página da release (instalar exige Developer ID) |

- "Reiniciar e atualizar" só aparece sem sala ativa e passa pelo encerramento único do app (`shutdown()`).
- O update preserva a pasta de dados do app (`userData`), em especial o arquivo de credenciais do painel (ADR 0013).

### 3. Modelo de confiança sem assinatura

- `build.win.verifyUpdateCodeSignature: false`: sem certificado, a verificação de publisher recusaria todo update.
- A integridade vem do `sha512` do `latest*.yml`, baixado por HTTPS do GitHub. A raiz de confiança passa a ser a
  **conta do GitHub** e o pipeline de release:
  - 2FA na conta do responsável;
  - ruleset de commits assinados na `main` (já existe);
  - **novo ruleset de tag** protegendo `v*`: só o responsável cria, ninguém altera nem apaga;
  - os `latest*.yml` saem só do workflow da tag, nunca enviados à mão.
- O updater roda só no processo main. O renderer recebe o estado por IPC (`contextBridge`) e nunca passa URL: o link de
  download é fixo e validado no main.
- Melhoria futura gratuita: SignPath Foundation (assinatura para projetos open source). Com ela, a verificação de
  publisher volta a ser ligada por nova ADR ou revisão desta.

### 4. Preferência local (exceção à ADR 0013 §2)

- Opção "Verificar atualizações automaticamente", **ligada por padrão**, para laboratórios sem administrador ou com
  política própria de TI.
- Persistida em `userData/update.json`, só com essa preferência e o horário da última checagem. Nenhum dado pessoal.
- Segundo e último arquivo persistido além do arquivo de credenciais do painel; qualquer outra persistência continua
  exigindo nova ADR.

### 5. Edição HTTPS fora do updater

- O build da edição HTTPS desliga o updater por configuração de build (`mlab.autoUpdate: false` no topo do
  `package.json` da edição), senão leria o `latest.yml` da edição principal no mesmo repositório. A chave fica fora de
  `build` porque o schema do `electron-builder` 24 recusa propriedades desconhecidas ali (C-6007 da spec 060).
- O workflow não envia `latest*.yml` em tags `https-*`. A edição herda essa regra porque é atualizada por rebase sobre a
  `main`.

### 6. Dependência

- `electron-updater` em versão exata (sem `^`), compatível com `electron-builder` 24.

## Consequências

### Positivas

- Professores passam a receber correções sem passo manual (Windows e AppImage).
- Custo zero: GitHub Releases e Actions já usados; nenhum servidor novo.
- A aula nunca é afetada: nada roda com sala ativa e a internet continua opcional.

### Negativas

- Publicar a release passa a instalar a versão nas máquinas dos professores: uma release ruim se espalha sozinha. O
  rascunho até os três builds passarem continua sendo o portão; rollout gradual (`stagingPercentage`) fica como
  opção futura.
- Sem assinatura, a segurança do update depende da conta e do pipeline do GitHub. Conta comprometida = update
  malicioso. Mitigado por 2FA, commits assinados e ruleset de tag.
- `perMachine`: cada update pede UAC. Professor sem administrador não consegue atualizar; para isso existe a opção de
  desligar. Mudar para `perUser` seria MAJOR e fica fora.
- macOS e `.deb` continuam com instalação manual (só o aviso é automático).
- A versão que introduz o recurso ainda é instalada à mão; o primeiro update automático é o da release seguinte.

## Impacto em specs/contracts/tasks

- Nova spec `spec-kit/specs/060-atualizacao-automatica-desktop/` (spec, clarify, plan com Scope Lock, checklist,
  tasks, analyze), com espelho em `docs/requirements/`.
- Novo contrato `contracts/ipc-update.md` (canais `update:*` entre main e renderer do desktop), registrado também em
  `003-classroom-interaction/contracts/desktop-ipc.md`, como fez a 021. O tipo do estado entra em `packages/types`
  como adição compatível (precedente do `AppInfo`). Nenhum contrato HTTP ou WebSocket muda.
  (Redação corrigida em 2026-12-14, com aprovação do responsável, na clarificação C-6002 da spec 060.)
- `.github/workflows/build-all.yml`: `latest*.yml` nos `release_files`, exceto em `https-*`.
- `docs/versionamento.md` §5: publicar a release dispara a atualização nos professores.
- AGENTS.md §9: acrescentar esta ADR à lista depois de aprovada.
- Configuração do GitHub (fora do código): ruleset de tag `v*`.
- Versão: MINOR (capacidade nova compatível).

## Aprovação humana

- Responsável: MateusARJ
- Data: 2026-12-14
