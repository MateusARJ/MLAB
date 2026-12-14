# Clarify: Atualização automática do app do professor

Feature: `060-atualizacao-automatica-desktop`
Status: CLOSED

C-6001 a C-6004 aprovadas pelo responsável em 2026-12-14; C-6001 e C-6003 revistas e C-6010 aprovada no mesmo dia,
depois do primeiro E2E (2.6.0 → 2.6.1). C-6005 a C-6009 são decisões técnicas tomadas a partir do
código-fonte do `electron-updater` 6.1.9 e do `electron-builder` 24.13.3 instalados, registradas para revisão no
`analyze.md`.

## C-6001 — Onde ficam o aviso e os controles

- **Contexto:** a 021 já mostra "MLab vX.Y.Z · Sobre" no rodapé das telas de identificação (`ProfessorEntry`) e de
  dashboard, com o diálogo "Sobre". A tela da sala não tem rodapé, por decisão da 021 (C-2101).
- **Opções:** (A) aviso no rodapé + controles no "Sobre"; (B) faixa no topo do dashboard.
- **Resposta aprovada:** **A**.
  - Rodapé, depois de "MLab vX.Y.Z · Sobre", conforme o estado:
    - baixando: "Baixando a versão X.Y.Z… NN%";
    - pronta: "Versão X.Y.Z pronta · Reiniciar e atualizar";
    - disponível (macOS/.deb): "Versão X.Y.Z disponível · Baixar";
    - ocioso, verificando, erro ou desligado: nada a mais.
  - Diálogo "Sobre": botão "Verificar agora", a última mensagem de resultado da verificação manual e a caixa
    "Verificar atualizações automaticamente".
  - Edição HTTPS e app não empacotado: rodapé e "Sobre" exatamente como na 021.
  - A tela da sala não muda.
- **Impacto em spec:** RF-6010, RF-6014 e RNF-6006 passam a citar o rodapé e o "Sobre".
- **Revisão (2026-12-14, depois do E2E):** o responsável prefere ser avisado por popup. O rodapé e o "Sobre" ficam
  como acima, e o popup da C-6010 passa a ser o aviso principal.

## C-6002 — Onde ficam o contrato IPC e o tipo do estado

- **Contexto:** a 021 registrou `get-app-info` em `003-classroom-interaction/contracts/desktop-ipc.md` e o tipo
  `AppInfo` em `packages/types`, importado pelo `preload.ts`. A ADR 0015 dizia que `packages/types` não mudava.
- **Resposta aprovada:** seguir o precedente da 021.
  - O tipo `UpdateState` (e os auxiliares) entra em `packages/types` como adição compatível.
  - Os canais ficam detalhados em `060/contracts/ipc-update.md` e registrados no `desktop-ipc.md` da 003.
  - A redação de impacto da ADR 0015 foi corrigida (commit `184708b`).
- **Impacto em plan/contracts/tasks:** `packages/types/src/index.ts` e o `desktop-ipc.md` da 003 entram nos Allowed
  Paths.

## C-6003 — Ritmo da verificação automática

- **Resposta aprovada:** atraso inicial de **10 s** depois de a janela abrir e intervalo mínimo de **4 h** entre
  verificações automáticas.
  - O intervalo conta a partir da última verificação automática concluída, gravada em `update.json`. Reabrir o app
    várias vezes não multiplica as consultas.
  - "Voltar ao dashboard" é o `set-active-room(null)` vindo do renderer.
    - Se um download foi cancelado pela sala, ele é retomado (sem nova verificação).
    - Senão, dispara uma verificação automática se o intervalo já venceu.
  - Timeout de **30 s** por verificação; estourado, conta como erro silencioso (RF-6003).
  - "Verificar agora" ignora o intervalo e não atualiza o horário da última verificação automática.
- **Impacto em spec:** RF-6002, RF-6003.

- **Revisão (2026-12-14, depois do E2E):** o responsável pediu verificação mais rápida. No E2E a consulta levou
  ~50 ms (dois arquivos pequenos). Resposta aprovada:
  - atraso inicial de **2 s** e verificação em **toda abertura** do app, sem intervalo mínimo;
  - ao voltar ao dashboard, no máximo **1 vez por hora**, contada de `lastAutoCheckAt`;
  - timeout de 30 s e "Verificar agora" sem mudança.
  - Substitui 10 s / 4 h. Impacto: RF-6002, T6012.

## C-6004 — Aviso no macOS

- **Resposta aprovada:** manter o aviso com "Baixar" no macOS. O `latest-mac.yml` vai para a release.
- **Impacto em spec:** RF-6008, RF-6012.

## C-6005 — Instalar ao fechar diante do `app.exit(0)`

- **Contexto:** no `electron-updater` 6.1.9, a instalação automática ao sair (`autoInstallOnAppQuit`) roda no evento
  `quit` do app e só com exit code 0 (`BaseUpdater.addQuitHandler`, `ElectronAppAdapter.onQuit`). O MLab sai sempre por
  `app.exit(0)` no fim do `shutdown()` (034), o que deixa o momento da instalação fora do nosso controle.
  `quitAndInstall` lança o instalador **antes** de `app.quit()`, ou seja, antes de a sala e o backend encerrarem.
- **Decisão:** a instalação passa a ser chamada explicitamente pelo procedimento único de encerramento.
  - `autoInstallOnAppQuit = false` e `quitAndInstall` nunca é usado.
  - O `shutdown()` recebe o motivo e, **depois** de encerrar sala, overlay e backend e imediatamente antes de
    `app.exit(0)`, chama `updateManager.installOnExit({ runAfter })`, que só age no estado "pronta". Por baixo ele usa
    `autoUpdater.install(isSilent = true, isForceRunAfter = runAfter)`, público e síncrono.
  - "Reiniciar e atualizar" → `shutdown('update')` com `runAfter = true`.
  - Fechar o app (`before-quit`) → `runAfter = false`.
  - `SIGINT`/`SIGTERM` (desligamento ou logoff do sistema) **não** instalam.
  - O caminho do timeout de 8 s também chama `installOnExit` antes do `app.exit(0)`, com o mesmo `runAfter`.
- **Impacto em spec:** RF-6006, RF-6007; edge case "sinal do sistema não instala".
- **Impacto em plan:** `main.ts` (`shutdown`) e `updateManager.installOnExit`.

## C-6006 — Modo por plataforma

- **Contexto:** o `electron-updater` escolhe o updater sozinho. No Linux, o `.deb` grava `resources/package-type` com
  `deb` (`app-builder-lib/out/targets/FpmTarget.js`), e o `electron-updater` passa a usar o `DebUpdater` (beta, com
  `pkexec`).
- **Decisão:** o modo é decidido pelo nosso gerenciador, não pelo updater:
  | Condição | Modo |
  |---|---|
  | app não empacotado (`!app.isPackaged`) ou `mlab.autoUpdate: false` | desligado |
  | `win32` | automático |
  | `linux` com `process.env.APPIMAGE` | automático |
  | `linux` sem `APPIMAGE` (inclui `.deb`) | aviso |
  | `darwin` | aviso |
  - Em "aviso", `autoDownload` fica falso e nenhum download nem instalação é chamado. Assim o `DebUpdater` e o
    `MacUpdater` só consultam a versão.
- **Impacto em spec:** RF-6005, RF-6008, RF-6013.

## C-6007 — Como a edição HTTPS desliga o recurso

- **Contexto:** a ADR 0015 §5 pede desligar o updater no build HTTPS por configuração de build. O schema do
  `electron-builder` 24 tem `additionalProperties: false` na raiz de `build`, então `build.mlab.autoUpdate` quebraria
  o build.
- **Decisão:** chave `mlab.autoUpdate` (booleano) **no topo** do `apps/desktop/package.json`.
  - É lida no build do main pelo `electron.vite.config.ts`, com uma função validada como a `readAppMeta` (021): falha
    o build se faltar ou não for booleano.
  - Vira a constante `__MLAB_AUTO_UPDATE__`.
  - Na `main` vale `true`; a edição HTTPS troca para `false` no próprio rebase.
  - A ADR 0015 §5 foi corrigida (commit `83027c2`).
- **Impacto em plan:** `apps/desktop/src/main/updateConfig.ts` (novo) e `electron.vite.config.ts`.

## C-6008 — Endereço do botão "Baixar"

- **Decisão:** o main monta `https://github.com/MateusARJ/MLAB/releases/tag/v<versão>`.
  - `<versão>` é a versão informada pelo updater, validada como `MAJOR.MINOR.PATCH` numérico.
  - Owner e repositório vêm do `build.publish` lido no build. Não ficam escritos em dois lugares.
  - Versão inválida → `https://github.com/MateusARJ/MLAB/releases/latest`.
  - Abre com `shell.openExternal`. O canal não recebe parâmetros.
- **Impacto em spec:** RF-6008, RNF-6001.

## C-6009 — Versão do `electron-updater` e verificação de publisher

- **Decisão:** `electron-updater` **6.1.9** exata em `dependencies` do `apps/desktop`.
  - Saiu junto com o `electron-builder` 24.13.3 e usa o mesmo `builder-util-runtime` 9.2.4.
  - Fica em `dependencies` porque o `externalizeDepsPlugin` do electron-vite deixa as dependências fora do bundle, e
    o `electron-builder` só empacota `dependencies`.
  - `build.win.verifyUpdateCodeSignature: false` (aceito pelo schema). Com isso o `publisherName` não vai para o
    `app-update.yml` e o `NsisUpdater.verifySignature` aceita o arquivo pelo `sha512`.
  - O provider `github` resolve a versão por `github.com/<owner>/<repo>/releases/latest` (sem API, sem limite de taxa)
    e lê o feed `.atom`.
- **Impacto em plan:** Dependencies do Scope Lock.

## C-6010 — Popup de atualização

- **Contexto:** no E2E o aviso apareceu só no rodapé, e o responsável quer um popup.
- **Opções de tipo:** (A) janela dentro do MLab; (B) notificação do sistema; (C) as duas. **Aprovada: A.**
- **Opções de momento:** (A) só quando estiver pronta / disponível; (B) ao achar e quando pronta. **Aprovada: A.**
- **Resposta aprovada:**
  - Diálogo modal no centro da janela, no estilo do "Sobre" (`role="dialog"`, `aria-modal`, título rotulado, foco no
    botão principal, Esc = "Depois").
  - Auto/pronta: título "Atualização pronta", texto "A versão X.Y.Z do MLab foi baixada. Reinicie agora para
    instalar, ou ela será instalada quando você fechar o MLab." e botões "Reiniciar e atualizar" e "Depois".
  - Aviso/disponível (macOS/.deb): título "Nova versão disponível", texto "A versão X.Y.Z do MLab está disponível
    para download." e botões "Baixar" e "Depois".
  - "Depois" vale para a versão nesta execução do app. A lembrança fica no renderer (escopo do módulo do hook), sem
    canal IPC novo nem persistência.
  - Fica nas telas de identificação e de dashboard: é renderizado pelo `AppInfoFooter`, que já existe só nelas. A
    tela da sala não muda, e com `roomActive` o popup não aparece.
  - O "Sobre" e o popup não abrem juntos: com o "Sobre" aberto, o popup espera ele fechar.
- **Impacto em spec:** US-6001, RF-6015. **Impacto em plan/tasks:** novo componente `UpdatePrompt`, T6013. Contrato
  IPC sem mudança.
- **Revisão (2026-12-14, depois do E2E):** na rodada 3 o responsável atualizou sem querer, porque o foco inicial
  estava em "Reiniciar e atualizar". Resposta aprovada: o foco inicial vai para **"Depois"**. Um Enter ou espaço por
  engano só fecha o popup; a versão continua pronta no rodapé e é instalada ao fechar o app. Impacto: T6015.

## C-6011 — Demora do UAC ao instalar (achado no E2E)

- **Contexto:** em todas as rodadas do E2E (2.6.1 a 2.6.4), o UAC só apareceu ~8 s depois de o encerramento terminar.
  - O log mostra o `electron-updater` lançando o instalador direto e recebendo `EACCES` 7–8 s depois; só então ele
    tenta de novo pelo `elevate.exe`.
  - Ele pula a tentativa direta quando o `latest.yml` traz `isAdminRightsRequired: true`
    (`NsisUpdater.doInstall`).
  - O `electron-builder` 24 só grava essa marca com `perMachine` e (`oneClick` ou `nsis.packElevateHelper` explícito)
    (`app-builder-lib/out/targets/nsis/NsisTarget.js`). O MLab usa `oneClick: false` e não define
    `packElevateHelper`.
- **Decisão:** `build.nsis.packElevateHelper: true` explícito.
  - O `elevate.exe` já é empacotado hoje (é o padrão); muda só a marca no `latest.yml`.
  - Com isso o updater chama o `elevate.exe` direto e o UAC aparece logo depois do encerramento.
  - Vale a partir da versão **de destino** que trouxer a marca: a marca é lida do `latest.yml` da versão nova.
- **Impacto em spec:** nenhum RF novo (RF-6006/RF-6007 já valem). **Impacto em tasks:** T6014.

## Perguntas resolvidas

- [x] C-6001
- [x] C-6002
- [x] C-6003
- [x] C-6004
- [x] C-6005
- [x] C-6006
- [x] C-6007
- [x] C-6008
- [x] C-6009
- [x] C-6010
- [x] C-6011

## Resultado da clarificação

Sem perguntas abertas. A spec foi revista com C-6001 a C-6009 e passa a `READY`.
