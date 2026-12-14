# Checklist: Atualização automática do app do professor

Feature: `060-atualizacao-automatica-desktop`
Status: APPROVED
Data: 2026-12-14

## Requisitos

- [x] Cada requisito descreve comportamento verificável (RF-6001 a RF-6015 têm estado, gatilho e resultado; tabela §8).
- [x] Requisitos críticos têm critério de aceitação: sala ativa (US-6004), offline (US-6001), instalação ao fechar e
  ao reiniciar (US-6002), edição HTTPS (RF-6013), dados preservados (RF-6011).
- [x] Não há ambiguidades silenciosas: ritmo, interface, contrato, plataforma, mecanismo de instalação, chave de build,
  URL e versão da dependência fechados em C-6001 a C-6010 (C-6001 e C-6003 revistas depois do E2E).
- [x] Requisitos rastreiam a ADR 0015 (exceções às ADRs 0005 e 0013 registradas).

## Arquitetura

- [x] O plan não contradiz a constitution (§11 do plan).
- [x] O fluxo WebRTC está explicitado: não se aplica; SFU, backend e web intocados (Scope Lock OUT).
- [x] Nenhum servidor reencoda por aluno: não se aplica.
- [x] O updater fica só no main; renderer por `contextBridge` (AGENTS §6).
- [x] O encerramento único da 034 é preservado; a instalação entra depois dele (C-6005).

## Segurança

- [x] Papéis e permissões: ações de atualização só no app do professor; instalar exige `ready` sem sala, checado no
  main.
- [x] Tokens/segredos não estão hardcoded: repositório público, sem token; nenhum segredo novo.
- [x] Nenhuma URL, caminho ou versão vem do renderer; URL de download montada e validada no main (C-6008).
- [x] Modelo de confiança sem assinatura documentado (ADR 0015 §3), com integridade por `sha512`.

## Performance

- [x] Métricas: nenhuma meta de desempenho declarada; tráfego de verificação e download descrito no plan §7.
- [x] Método de medição: não se aplica; o E2E local confere que nada roda com sala ativa.
- [x] Metas tratadas como metas: nenhuma afirmação de desempenho.

## Controle de escopo

- [x] Scope Lock completo (IN, OUT, Allowed, Prohibited, Dependencies, Non-Goals).
- [x] Tasks possuem Allowed Paths e Prohibited Paths.
- [x] Dependência nova única (`electron-updater` 6.1.9) aprovada na ADR e no clarify.
- [x] Impacto de versão previsto: MINOR.

## Resultado

- [x] APPROVED
- [ ] NEEDS CHANGES
