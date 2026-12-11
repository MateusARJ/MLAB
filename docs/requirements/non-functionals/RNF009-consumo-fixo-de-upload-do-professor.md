#  RNF009 — Consumo Fixo de Upload do Professor

> **Categoria:** Desempenho de Rede
> **Meta / Alvo:** `3–6 Mbps constante`
> **Status:**  Aprovado

---

##  Descrição do Requisito

O consumo de upload de dados da máquina do professor deve permanecer fixo entre 3 e 6 Mbps, independente da quantidade de alunos.

---

##  Justificativa e Critério de Medição

Evitar o esgotamento da banda de internet residencial ou institucional do professor.

---

> **Nota (059, C-5907):** a meta vale para o enlace de rede. No backend embarcado (ADR 0002, ADR 0005), o envio do
> app do professor para a SFU é local (loopback) e pode chegar a cerca de 9 Mbps com simulcast (6 + 2,5 + 0,6 Mbps a
> 60 FPS). O tráfego de rede é a saída da SFU para os alunos, que diminui quando alunos descem de camada.

---

##  Relação com o Sistema

- **Documento Principal:** [requirements.md](../../requirements.md)
