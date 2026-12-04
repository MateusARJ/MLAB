# Analyze: Painel de Diagnóstico

Feature: `058-painel-de-diagnostico`
Mode: READ-ONLY
Status: PASS

## 1. Inconsistências

Nenhuma bloqueante.

- Spec, clarify (C-5801 a C-5814), plan, contratos e ADR 0013 concordam em: papel `admin`; arquivo só com hashes;
  cadastro por atalho + token + chave de host + loopback; caminho aleatório; fallback idêntico; dois passos com
  bloqueio; textos do responsável; ban até a sala fechar; versão MINOR.
- O plano aprovado na conversa previa WebSocket próprio do painel; a C-5812 troca por polling de 2 s. Não muda nada que
  o aluno, o professor ou o responsável vejam além do intervalo de atualização.
- A descrição das "métricas ao vivo" nas perguntas citava FPS; a C-5809 registra que o servidor não tem esse dado.
- A 003 declara banimento e silenciamento fora de escopo; a T5801 põe nota cruzada antes de qualquer código (AGENTS §11).
- As ADRs 0005 e 0006 seguem válidas fora das exceções da 0013; a T5801 põe nota nelas.
- A 001 (`signaling.md`) lista os close codes `4001`/`4002`; o `4003` é adição (T5801).
- O nome da feature e da ADR usa "diagnóstico" em vez de "moderação" (plano aprovado: nomes neutros).
- RF-5834 (renovação, C-5815) entrou depois da T5801; não muda rota nem contrato de sinalização, só a nota de
  renovação no `ops-api.md`, e cai nas tasks ainda pendentes (T5808, T5815). A T5801 não precisa ser refeita.
- RF-5835 a RF-5837 (log do app do professor, C-5816) entraram depois da T5812; viram as tasks novas T5817 e T5818, e a
  T5815 (ainda pendente) ganha a seletora. A rota de logs muda só por adição (`source`); nada concluído é refeito.
- RF-5838 (baixar o log, C-5817) é rota nova do painel; cai nas tasks pendentes T5818 e T5815.
- RF-5839 a RF-5841 (log dos alunos, C-5818) mexem em arquivos de tasks já concluídas (T5805, T5806, T5809); viram a
  task nova T5819, só com adições (motivo no `detail`, `refused` no join, `kind=students`), sem mudar o que essas
  tasks entregaram.

## 2. Cobertura

| Requisito | Task |
|---|---|
| RF-5801 | T5802, T5808 |
| RF-5802, RF-5803 | T5803, T5808 |
| RF-5804 | T5802, T5808, T5814 |
| RF-5805 | T5813 |
| RF-5806, RF-5807, RF-5808 | T5803, T5808, T5814 |
| RF-5809, RF-5810 | T5808 |
| RF-5811 | T5814 |
| RF-5812 | T5808, T5816 |
| RF-5813, RF-5814 | T5805, T5806, T5809, T5815 |
| RF-5815 | T5807, T5809, T5815 |
| RF-5816, RF-5817 | T5803, T5809, T5815 |
| RF-5818 | T5809, T5815 |
| RF-5819 | T5815 |
| RF-5820, RF-5821 | T5805, T5807, T5809, T5815 |
| RF-5822 | T5805, T5806 |
| RF-5823 a RF-5827 | T5805, T5809, T5815 |
| RF-5828 | T5809 |
| RF-5829, RF-5831 | T5811 |
| RF-5830, RF-5832 | T5811, T5812 |
| RF-5833 | T5805, T5808 |
| RF-5834 | T5808 (login e PIN com sessão ativa), T5815 |
| RF-5835 | T5817 |
| RF-5836 | T5817 (variável), T5818 |
| RF-5837 | T5815 |
| RF-5838 | T5818, T5815 |
| RF-5839, RF-5840 | T5819 |
| RF-5841 | T5819, T5815 |
| RNF-5801, RNF-5802 | T5808, T5813 |
| RNF-5803 | T5805 |
| RNF-5804 | T5802 |
| RNF-5805 | T5801, T5810 |
| RNF-5806 | T5809 |
| RNF-5807 | T5802 (e todas: nada novo no npm) |
| RN-5801, RN-5802 | T5804, T5808, T5813 |
| RN-5803 | T5805 |
| RN-5804 | T5805, T5812 |

## 3. Contratos

- Novos: `contracts/ops-api.md`, `contracts/signaling-moderation.md` (escritos antes do código).
- `001/contracts/signaling.md` (`4003`) e `001/contracts/room-api.md` (`403`) na T5801.
- `packages/types` na T5810, antes dos dois clientes.

## 4. Tarefas fora do Scope Lock

Nenhuma. Cada task lista só caminhos do Allowed Paths do plan; as proibições do plan (`auth/handler.go`,
`auth/middleware.go`, `lifecycle*.go`, `preload.ts`, `Join.tsx`, `vite.config.ts`, `index.html`, `packages/ui`) não
aparecem em nenhuma task. `package.json` raiz e de apps só mudam pela T5816 (bump), salvo `scripts` do web (T5814) e
`extraResources` do desktop (T5813).

## 5. Riscos

- Credenciais sem HTTPS na LAN: aceito na ADR 0013, mitigado por PIN, bloqueio e caminho aleatório.
- Ban por IP compartilhado: confirmação com a contagem no painel (C-5811).
- Diferença sutil entre resposta do painel e fallback: teste byte a byte (T5808) e teste do bundle (T5814).
- argon2id com 64 MiB por verificação: benchmark na T5802; ajuste se passar de 300 ms.

## 6. Resultado

- [ ] FAIL
- [x] PASS: próxima execução, T5801.
