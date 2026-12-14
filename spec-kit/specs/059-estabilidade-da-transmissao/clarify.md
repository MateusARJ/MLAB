# Clarify: Estabilidade da transmissão em sala

Feature: `059-estabilidade-da-transmissao`
Status: RESOLVED

## Regras

Somente registre perguntas que possam alterar código, comportamento, contrato, segurança, performance ou arquitetura.

## Perguntas

### C-5901 — Perfis das camadas

- Contexto: RF-5910 exige 3 camadas com a de topo idêntica à de hoje. Hoje: 60 FPS → 6 Mbps; 30 FPS → 4 Mbps.
- Decisão necessária: resolução, FPS e taxa máxima de `h` e `q`.
- Opções: (a) escalas relativas à captura; (b) resoluções fixas.
- Resposta aprovada: (a) escalas relativas (`scaleResolutionDownBy`), que funcionam para tela e janela de qualquer
  tamanho:

  | Camada | Escala | Perfil 60 FPS | Perfil 30 FPS |
  |---|---|---|---|
  | `f` | 1,0 (1080p) | 60 FPS, 6 Mbps | 30 FPS, 4 Mbps |
  | `h` | 1,5 (720p) | 60 FPS, 2,5 Mbps | 30 FPS, 1,5 Mbps |
  | `q` | 3,0 (360p) | 30 FPS, 0,6 Mbps | 30 FPS, 0,5 Mbps |

  `degradationPreference` continua `maintain-resolution`. Com simulcast, o `enforceHighBitrateSDP` deixa de inserir
  `x-google-min-bitrate`, `x-google-max-bitrate` e `max-fr`; o `x-google-start-bitrate` continua com a taxa da
  camada `f`. As linhas `b=AS`/`b=TIAS` da m-line de vídeo passam a ser a soma das camadas.
- Impacto em spec: RF-5910, RNF-5901.
- Impacto em plan/contracts/tasks: T5909 (desktop), T5906 (SDP com `a=simulcast`).

### C-5902 — Fallback para 2 camadas pela CPU do professor

- Contexto: RNF-5902; 3 codificações VP8 em software a 60 FPS podem pesar no notebook do professor.
- Decisão necessária: quando e como reduzir.
- Opções: (a) automático em tempo de execução; (b) configuração manual.
- Resposta aprovada: (a). O app avalia as amostras de RF-5903. Se, em 3 amostras seguidas (30 s), a camada `f` tiver
  `qualityLimitationReason = cpu` ou FPS enviado abaixo de 90% do FPS escolhido, ele desativa a camada `h`
  (`encodings[h].active = false`, sem renegociar) e registra no log. A `h` não volta sozinha na mesma publicação.
  O FPS enviado só conta quando a captura entrega pelo menos 90% do FPS escolhido (`media-source`): com a tela
  parada, o Chrome envia poucos quadros sem que a CPU seja o problema (detalhe registrado em 2026-12-11, com a
  revisão de C-5903).
- Impacto em spec: RNF-5902, RF-5910.
- Impacto em plan/contracts/tasks: T5909; a SFU já trata camadas ausentes (RF-5912).

### C-5903 — Regras de escolha da camada

- Contexto: RF-5912; a banda estimada não revela máquina fraca (o dump tinha 776 quadros descartados por
  decodificação em software).
- Decisão necessária: sinais, limiares e histerese.
- Resposta aprovada:
  - Entrada na camada `h`; primeira avaliação de subida depois de 5 s.
  - **Desce uma camada** quando, por 2 avaliações seguidas (uma a cada 2 s):
    - a banda estimada (GCC) fica abaixo de 1,1 × a taxa máxima da camada atual; ou
    - a perda do RR (`fraction lost`) passa de 5%; ou
    - o `quality-report` mostra FPS decodificado abaixo de 70% do FPS da camada, ou um congelamento novo.
  - **Sobe uma camada** depois de 10 s seguidos sem condição de descida e com a banda estimada ≥ 1,3 × a taxa
    máxima da camada de cima. Se a última descida foi por FPS ou congelamento (máquina fraca), espera 30 s.
  - O motivo da última troca (`bandwidth`, `loss`, `decode`, `freeze`, `stable`, `unavailable`) vai para o painel e
    para o log, numa linha por troca.
- **Revisão aprovada em 2026-12-11 (antes da T5908), que substitui as regras de banda e de subida acima:**
  - Motivo: o GCC do `pion/interceptor` v0.1.29 não sonda a banda. Depois de uma queda, ele limita a estimativa a
    1,5 × a taxa que o aluno já recebe, então um aluno em `h` quase nunca chegaria a 1,3 × 6 Mbps para subir, e os
    alunos com rede boa ficariam presos em 720p (regressão, RNF-5901). Além disso, a SFU não sabe se o professor usa
    o perfil de 30 ou de 60 FPS.
  - Taxa e FPS de cada camada são **medidos na SFU**, pelos pacotes que chegam do professor, numa janela de 2 s. As
    taxas máximas de C-5901 não entram na decisão.
  - **Desce uma camada** quando, por 2 avaliações seguidas (uma a cada 2 s):
    - a banda estimada (GCC) fica abaixo de 1,1 × a taxa **medida** da camada atual; ou
    - a perda do RR passa de 5%; ou
    - o `quality-report` mostra FPS decodificado abaixo de 70% do FPS **medido** da camada, ou um congelamento novo.
      As duas condições só valem com a camada a ≥ 10 FPS, para que a tela parada não conte: o Chrome compartilha a
      tela só quando ela muda, e o aluno conta como congelamento a pausa entre um quadro e outro.
  - **Sobe uma camada** depois de 10 s seguidos sem condição de descida (30 s se a última descida foi por `decode`
    ou `freeze`). Não há limiar de banda para subir.
  - **Recuo:** se o aluno desce nos 10 s seguintes a uma subida, a espera para a próxima subida dobra (até 120 s). A
    espera volta ao valor normal quando o aluno fica 60 s na camada de cima sem descer.
  - A entrada em `h` e a primeira avaliação de subida depois de 5 s continuam.
- **Ajuste aprovado em 2026-12-12 (na medição da T5912), que muda só a descida por banda:**
  - Motivo: no loadtest com 40 alunos, um aluno com rede boa desceu de `h` para `q` em 3 de 18 rodadas com
    simulcast. O traço da estimativa mostrou um só evento de sobrecarga do GCC (atraso na rajada de keyframes quando
    os outros subiram para `f`): a estimativa caiu para 0,85 × a taxa recebida e, 2 s depois, estava em 1,05 ×,
    ainda abaixo de 1,1 ×. Com 2 avaliações, um único evento de atraso já derruba o aluno. Em regime, a estimativa
    ficou em 8 Mbps. Num segundo caso, o aluno subiu para `f` por tempo com a estimativa ainda se recuperando
    (2,4 Mbps, subindo uns 8% por segundo) e desceu por banda logo depois, embora recebesse `f` sem perda.
  - A banda baixa só conta como problema quando a estimativa **não subiu** desde a avaliação anterior. Enquanto ela
    sobe, o GCC não está vendo congestionamento na taxa que o aluno já recebe; congestionamento real aparece como
    estimativa caindo ou parada, ou como perda (regra própria).
  - A descida por **banda** passa a exigir **3 avaliações seguidas** (o problema dura ≥ 4 s). Perda, decodificação
    e congelamento continuam com 2. Se a mesma avaliação tiver banda baixa e outra causa, vale a outra causa; se a
    sequência tiver banda e outra causa, vale a contagem da causa da avaliação atual.
- Impacto em spec: RF-5912, RF-5914.
- Impacto em plan/contracts/tasks: T5908, T5911; contrato `ops-api.md`.

### C-5904 — Vigia do vídeo do professor

- Decisão necessária: prazo e número de tentativas de RF-5905.
- Resposta aprovada: prazo de 5 s contados a partir de `connected` da mídia do professor; 2 tentativas por
  publicação. O contador zera quando chega vídeo e não corre com a transmissão pausada.
- Impacto em plan/contracts/tasks: T5904; contrato `publisher-renegotiate`.

### C-5905 — Reinício de ICE do aluno

- Contexto: hoje o aluno chama `restartIce()`, mas o aluno só responde ofertas; sem nova oferta do servidor, nada
  acontece.
- Resposta aprovada: o aluno pede o reinício depois de 3 s em `disconnected`, ou na hora em `failed`, com
  `subscribe-request` + `ice_restart: true`. Espera 10 s por `connected`; se não chegar, fecha e recria a conexão
  como hoje. No máximo um reinício em andamento por vez.
- Impacto em plan/contracts/tasks: T5905; contrato `subscribe-request`.

### C-5906 — Keyframes

- Contexto: hoje cada PLI pede keyframe de 1080p para todos, há um keyframe forçado a cada 10 s
  (`startLivenessKeyFrameTicker`) e cada entrada gera de 3 a 6 pedidos (aluno e servidor), com intervalo mínimo de
  350 ms.
- Resposta aprovada: o keyframe periódico de 10 s é removido. Cada conexão de aluno estabelecida pede **um**
  keyframe, no servidor, e o aluno deixa de pedir `request-keyframe` ao conectar. O mecanismo para congelamento
  continua. Intervalo mínimo de 1 s entre PLIs por camada, com o pedido pendente agrupado e enviado no fim do
  intervalo, como hoje.
- Impacto em plan/contracts/tasks: T5906/T5907 (SFU) e T5905 (aluno).

### C-5907 — RNF009 (upload fixo) e RF005 (uma upstream)

- Contexto: com simulcast, o app do professor envia cerca de 9 Mbps à SFU (6 + 2,5 + 0,6). Mas a SFU roda no próprio
  notebook (ADR 0002, ADR 0005), então esse envio é local (loopback) e não passa pelo Wi-Fi. O que passa pelo Wi-Fi
  é a saída da SFU para os alunos, que já é N × camada hoje e cai com camadas menores.
- Resposta aprovada: registrar uma nota no espelho de RNF009: a meta de 3–6 Mbps se refere ao enlace de rede; no
  backend embarcado, o envio do app para a SFU é local e pode chegar a 9 Mbps com simulcast. RF005 continua valendo:
  é uma track de vídeo do professor com 3 codificações. RF025 ganha uma nota apontando RF-5907.
- Impacto: espelho `docs/requirements/**` (T5902 do bloco docs).

### C-5908 — Cenário e hardware de referência

- Resposta aprovada: o notebook do professor usado nas aulas de 04/12 e 10/12 (Windows, Wi-Fi, tela 1080p, tela cheia
  a 60 FPS) e 2 a 3 PCs de aluno do laboratório. O benchmark VP8 × H.264 (RF-5915) e a validação manual usam esse
  cenário.

### C-5909 — Entrega e versão

- Resposta aprovada: 2 PRs.
  - **PR 1**, Bloco A (T5901 a T5905): diagnóstico, correções e reconexão. É MINOR porque acrescenta campos e eventos
    ao contrato.
  - **PR 2**, Bloco B (T5906 a T5911): simulcast. Também MINOR.

  O benchmark do codec (T5912) vem depois, com a ADR 0015, sem incremento de versão por ser só `docs`. Cada PR leva
  seu `chore(release)`.

### C-5910 — Validação do `quality-report`

- Resposta aprovada:
  - aceito só de aluno com mídia ativa e no máximo 1 por segundo; o excedente é ignorado;
  - números inteiros não negativos, com FPS em 0–120, resolução em 0–7680 e contadores em até 2³¹;
  - contadores que diminuem zeram a referência, porque indicam conexão nova;
  - campo inválido descarta o relatório inteiro, sem resposta de erro;
  - o relatório só influencia a camada do próprio aluno (RN-5901).

### C-5911 — Conexões de aluno abandonadas

- Contexto: com a mídia sobrevivendo à queda da sinalização (RF-5906), a conexão de mídia de quem saiu de vez ficaria
  aberta no servidor.
- Resposta aprovada: o servidor fecha a conexão de mídia do aluno quando ela fica `failed` ou `disconnected` por
  30 s seguidos, ou quando o aluno não volta à sinalização em 30 s depois de sair. A entrada nova recria a conexão
  normalmente.
- Impacto em plan/contracts/tasks: T5905.

## Perguntas resolvidas

- [x] C-5901
- [x] C-5902
- [x] C-5903
- [x] C-5904
- [x] C-5905
- [x] C-5906
- [x] C-5907
- [x] C-5908
- [x] C-5909
- [x] C-5910
- [x] C-5911

## Resultado da clarificação

Todas as perguntas foram resolvidas com o responsável em 2026-12-11.
