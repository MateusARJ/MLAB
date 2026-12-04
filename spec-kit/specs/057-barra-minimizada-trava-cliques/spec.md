# Spec: Cliques Travados depois de Minimizar a Barra Flutuante

Status: READY
Feature ID: `057-barra-minimizada-trava-cliques`
Origem: relato de uso no Windows: depois de clicar em Minimizar na barra flutuante de marcação, o professor não
consegue clicar em nada da tela, nem com o Cursor livre (`V`) selecionado. Corrige o click-through do overlay; não
muda regra de negócio, contrato nem ADR.

## 1. Objetivo

1. Com o Cursor selecionado, depois de minimizar ou expandir a barra flutuante, os cliques fora da barra voltam a
   atravessar o overlay e chegam às janelas abaixo, sem o professor precisar mexer na bolinha.

## 2. Contexto

Verificado em 2026-12-04 na `main` @ `19ee0ad` (2.3.3):

- `apps/desktop/src/renderer/components/FloatingAnnotationOverlay.tsx`, `updateIgnoreMouse()`: o overlay (janela
  transparente do tamanho da tela) captura o mouse quando
  `isHoveringToolbarRef || isDraggingToolbarRef || tool !== 'cursor'`; senão pede click-through.
- `apps/desktop/src/main/annotationOverlayWindow.ts`, `applyIgnoreMouse()`: no Windows o pedido é aplicado como está
  (009, RNF-901). Pedido `false` = `setIgnoreMouseEvents(false)` na janela inteira.
- `isHoveringToolbarRef` só muda pelo `onMouseEnter`/`onMouseLeave` do React na div da barra. Ao minimizar, o botão
  Minimizar — o elemento sob o ponteiro — sai do DOM e a barra vai para a posição da bolinha (026, RF-2605). O
  Chromium não dispara `mouseout` no nó removido e o React, sem esse `mouseout`, não emite o `onMouseLeave` da barra.
  O hover fica preso em `true`, o overlay continua capturando e a tela inteira fica sem cliques.
- Selecionar o Cursor (`V`, `Alt+V`, botão) chama `updateIgnoreMouse('cursor')`, mas com o hover preso nada muda.
- O mesmo ocorre ao expandir quando a barra aberta abre longe do ponteiro (026, RF-2602). No Linux o pedido preso
  deixa a região de entrada X11 em tela cheia (009, C-904): a correção no renderer cobre as duas plataformas.

## 3. Escopo

### Incluído

- Cálculo do hover da barra pela posição real do ponteiro no overlay, depois de minimizar/expandir e a cada movimento.

### Não incluído

- Processo principal (`annotationOverlayWindow.ts`), hit-test do Linux, IPC, contratos, posições da barra (026).

## 4. Atores

- **Professor:** transmite com a barra flutuante de marcação no Windows (e Linux).

## 5. User Stories

### US-5701 — Minimizar a barra não trava a tela

Como professor, quero minimizar a barra e continuar clicando nas janelas abaixo do overlay.

- Dado o Cursor selecionado e o ponteiro sobre o botão Minimizar, quando clico em Minimizar e a bolinha fica em outro
  ponto, então o overlay volta ao click-through sem eu mover o mouse.
- Dado o overlay preso capturando o mouse por qualquer motivo, quando movo o ponteiro fora da barra com o Cursor
  selecionado, então o overlay volta ao click-through.
- Dada uma ferramenta de desenho selecionada, quando minimizo, então o overlay continua capturando (como hoje) até eu
  escolher o Cursor.

## 6. Requisitos Funcionais

- RF-5701: depois de minimizar ou expandir a barra, o overlay recalcula se o ponteiro está sobre a barra (ou o popover
  de cores) pela última posição conhecida do ponteiro e atualiza o pedido de click-through.
- RF-5702: a cada movimento do mouse recebido pelo overlay (fora de arraste), o hover da barra é recalculado pela
  posição; se mudou, o pedido de click-through é atualizado.
- RF-5703: com o hover corrigido, selecionar o Cursor (botão, `V`, `Alt+V`) devolve o click-through.

## 7. Requisitos Não Funcionais

- RNF-5701 — regressão: os testes existentes do overlay (026, 009, 017) continuam verdes; Windows e macOS continuam no
  caminho `setIgnoreMouseEvents(true, { forward: true })` (009, RNF-901).
- RNF-5702 — desempenho: o recálculo no movimento só envia IPC quando o pedido muda (sem tráfego a cada movimento).
- RNF-5703 — dependências: nenhuma nova.

## 8. Estados e Erros

| Situação | Resultado |
|---|---|
| Cursor, minimizar com a bolinha longe do ponteiro | click-through imediato |
| Cursor, expandir com a barra aberta sob o ponteiro | continua capturando (ponteiro na barra) |
| Cursor, expandir com a barra aberta longe do ponteiro | click-through imediato |
| Ferramenta de desenho, minimizar | continua capturando |
| Durante o arraste | sem recálculo; arraste como hoje |
| MLab em foco | click-through, como hoje |

## 9. Edge Cases

- Nenhuma posição do ponteiro conhecida ainda: nada é recalculado na troca; o primeiro movimento corrige.
- Popover de cores aberto: conta como barra.

## 10. Dados/Contratos impactados

- Nenhum.

## 11. Critérios de Sucesso

- `npx vitest run` e lint de tipos em `apps/desktop` verdes, com testes novos para RF-5701 a RF-5703.
- Manual no Windows: minimizar sem mover o mouse e clicar em outra janela funciona.

## 12. Perguntas que bloqueiam a implementação

- [x] Nenhuma. Respondidas em `clarify.md` (C-5701 a C-5702).
