#  RF025 — Monitoramento de Conexão e ICE Restart

> **Categoria:** Resiliência & Mídia
> **Prioridade:** Alta
> **Status:**  Aprovado

---

##  Descrição

O cliente deve monitorar a `iceConnectionState` e acionar o procedimento de ICE Restart em caso de degradação da rota WebRTC.

---

##  Justificativa e Impacto

Recuperar sessões de mídia travadas quando ocorrem trocas de rede no cliente (ex: mudança de Wi-Fi para 4G).

---

##  Detalhes de Implementação Técnicos

- Quando a `iceConnectionState` muda para `failed` ou `disconnected`, o cliente solicita nova oferta SDP com a flag `iceRestart: true`.

---

> **Nota (059):** no aluno, o reinício pede ao servidor uma nova oferta com ICE restart na mesma conexão
> (`subscribe-request` com `ice_restart: true`), depois de 3 s em `disconnected` ou na hora em `failed`, e recria a
> conexão se ela não voltar em 10 s. Ver `spec-kit/specs/059-estabilidade-da-transmissao/spec.md` (RF-5907).

---

##  Relação com Regras de Negócio e Outros Requisitos

- **Documento Principal:** [requirements.md](../../requirements.md)
