# Teste de carga da SFU: linha de base do CI — 2026-12

Feature: `063-loadtest-no-ci` (T6303) · Teste: `apps/backend/internal/webrtc/loadtest_test.go` · Workflow: `.github/workflows/loadtest.yml`
Critérios: os da 059 (`docs/load-test/README.md`), sem afrouxar no runner (063/C-6301).

## Ambiente do runner

| Item | Valor |
|---|---|
| Runner | GitHub Actions `ubuntu-latest`, imagem 20261111.635, `num_cpu` 4 |
| Go | 1.26.11 (do `go.mod`), linux/amd64 |
| Código | `apps/` da `main` @ `b602e9d` (2.8.0); workflow no commit `1e511c3` da branch `ci/loadtest-automatizado` |
| Carga | 40 assinantes, simulcast de 3 camadas, janela de 20 s; um job por perfil |
| Execuções | 5 por perfil: a do PR #206 e 4 reexecuções (run 49786555681, tentativas 1 a 5), em 2026-12-16 |

## Resultado: 5 execuções por perfil

**15 de 15 jobs passaram.** Em todas as execuções: 40/40 conectados, perda máxima dos bons 0%, bons na camada de topo
sem descidas (40 trocas h→f, uma por assinante), `num_cpu` 4.

| Perfil | FPS mín. (bons) | p95 encaminhamento, mediana (faixa) | Entrada p95 | 1º keyframe p95 | Troca de camada, máx. | CPU, mediana (faixa) |
|---|---|---|---|---|---|---|
| 30 FPS / 4 Mbps | 30,0 | 5,8 ms (4,3–9,4) | 1.011–1.012 ms | 1.011–1.012 ms | 20–40 ms | 0,47 núcleo (0,42–0,78) |
| 60 FPS / 6 Mbps | 60,0 | 4,3 ms (3,1–6,9) | 995–997 ms | 995–997 ms | 20–21 ms | 0,72 núcleo (0,59–1,09) |
| 30 FPS, 25% limitados | 29,9–30,0 | 6,6 ms (3,2–6,9) | 1.045–1.047 ms | 5.944–5.946 ms | 40–41 ms | 0,59 núcleo (0,33–0,61) |

No perfil dos limitados, 10/10 assinantes limitados desceram de camada em todas as execuções. Os três perfis ficaram
dentro dos critérios (FPS ≥ 29/58, perda < 2%, troca ≤ 2 s).

## Comparação com a linha de base local da 059

A linha de base local (`spec-kit/specs/059-estabilidade-da-transmissao/converge.md`, 40 alunos, máquina de
desenvolvimento) tinha p95 de encaminhamento de 23,4 ms (30 FPS) e 11,6 ms (60 FPS), CPU de 1,85 e 1,91 núcleo e 1º
keyframe p50 de ~1.900 ms. Os números do runner são menores em encaminhamento e CPU, mas os ambientes não são
comparáveis (máquina, SO e carga em segundo plano diferentes): usar o runner como referência do CI, não como equivalente
da máquina local.

## Observações

- Nenhum perfil precisou da C-6301 (registrar e investigar): o runner de 4 vCPU sustentou 58 FPS com 40 assinantes.
- No mesmo dia o teste reprovou de forma intermitente em máquina Windows de desenvolvimento (i3 de 2 núcleos físicos sob
  carga); com a máquina ociosa os 3 perfis passaram 6 de 6. Causa: concorrência por CPU (issue #207).
- Entrada p95 e 1º keyframe p95 quase não variam entre execuções (≤ 3 ms), o que indica que dependem do ritmo de
  keyframes do publisher sintético e não da carga do runner. No perfil dos limitados o 1º keyframe p95 é de ~5,9 s;
  o teste não tem critério para esses valores.
- Este arquivo é a referência para comparar o antes e o depois da feature de qualidade do simulcast.
