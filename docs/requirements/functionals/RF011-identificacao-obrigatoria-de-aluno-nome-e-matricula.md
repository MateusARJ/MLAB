#  RF011 — Identificação Obrigatória de Aluno (Nome e Matrícula)

> **Categoria:** Autenticação e Acesso
> **Prioridade:** Alta
> **Status:**  Aprovado

---

##  Descrição

O aluno deve fornecer obrigatoriamente seu Nome Completo e Matrícula antes de ingressar na sala.

**Exceção (ADR 0016, feature `062-entrada-sem-matricula`):** quando o professor libera a entrada sem matrícula na
sala, a matrícula fica opcional e só o nome é obrigatório; matrícula informada continua validada no formato abaixo.

---

##  Justificativa e Impacto

Assegurar que apenas alunos identificados participem da aula e sejam reconhecidos no chat.

---

##  Detalhes de Implementação Técnicos

- O formulário de entrada no `apps/web` exige Nome Completo (mín. 3 caracteres) e Matrícula com exatamente 7 números,
  4 letras da sigla do curso e 4 números (ex.: `2025116TADS0000`), aceita em minúsculas e enviada em maiúsculas
  (`046-formato-matricula`, RF-4601 a RF-4603).
- O backend repete a validação no join (`400`) e grava a matrícula em maiúsculas (RF-4602).
- Com a entrada sem matrícula liberada (`student_id_required: false` no `info`), o campo aparece como "Matrícula
  (opcional)" e o backend aceita `student_id` vazio; com a opção desligada, `student_id` vazio recebe `400`
  (062, RF-6201, RF-6203, RF-6204 e RF-6207).
- O endpoint `/auth/student-token` valida o preenchimento antes de gerar o JWT.

---

##  Relação com Regras de Negócio e Outros Requisitos

- **Documento Principal:** [requirements.md](../../requirements.md)
