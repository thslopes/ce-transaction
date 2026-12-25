# API de solicitacoes financeiras

## Criar solicitacao

`POST /requests` exige um token Bearer de um usuario ativo com o perfil `requester`. Envie `Content-Type: application/json` e um `Idempotency-Key` de ate 128 bytes, sem espacos, virgulas ou caracteres de controle. Use uma nova chave para cada solicitacao.

```json
{
  "amount_cents": 12550,
  "beneficiary": "Fornecedor",
  "description": "Pagamento da fatura de novembro"
}
```

O valor deve ser um inteiro positivo em centavos de real. O sistema remove espacos nas extremidades do beneficiario e da descricao. O beneficiario deve ter de 1 a 200 caracteres e a descricao de 1 a 1000.

A primeira criacao retorna HTTP 201 com `id`, `requester_id`, `status` (`pending_approval`), `currency` (`BRL`), `created_at` e os campos enviados. O identificador do solicitante vem da sessao autenticada. A solicitacao e o evento `RequestCreated` sao gravados na mesma transacao do SQLite.

O mesmo solicitante pode reenviar os mesmos dados com a mesma chave e receber a solicitacao original com HTTP 200. Reutilizar a chave com dados diferentes retorna HTTP 409. As chaves persistem entre reinicios. A API retorna HTTP 400 para dados invalidos, 401 para falha de autenticacao e 403 para usuarios sem o perfil exigido.

A fila de aprovacoes, as notificacoes e o despacho permanecem planejados.

## Aprovar ou rejeitar solicitacao

Use `POST /requests/{id}/approve` para aprovar, sem corpo. Para rejeitar, envie `POST /requests/{id}/reject` com `Content-Type: application/json` e uma justificativa de 1 a 1000 caracteres.

```json
{
  "reason": "Fatura duplicada"
}
```

Para decidir, o usuario precisa estar ativo, ter perfil `approver` e ter alcada suficiente em centavos de real. A alcada e configurada por ID de usuario na variavel `APPROVAL_LIMITS_BRL_CENTS`. Configure os IDs retornados por `GET /users` e reinicie a API para aplicar as alteracoes.

```sh
export APPROVAL_LIMITS_BRL_CENTS='{"usr_exemplo_1":500000,"usr_exemplo_2":750000}'
```

Contas sem limite explicito nao podem decidir. O solicitante nao pode aprovar ou rejeitar a propria solicitacao, mesmo com perfil de aprovador e alcada suficiente.

A primeira aprovacao move a solicitacao para `partially_approved`. A segunda, registrada por outro aprovador elegivel, move para `approved`. Qualquer aprovador elegivel que ainda nao tenha decidido pode rejeitar uma solicitacao em `pending_approval` ou `partially_approved`. Aprovacao completa e rejeicao encerram a fase de decisoes.

A resposta HTTP 200 inclui `request_id`, `approver_id`, `action`, `status`, `created_at` e, para rejeicoes, `reason`. Cada aprovador pode registrar uma unica decisao por solicitacao. Repetir a mesma decisao retorna o resultado original, incluindo o status registrado naquele momento. Uma tentativa de alterar a decisao ou decidir uma solicitacao finalizada retorna HTTP 409. A API retorna HTTP 403 se faltar permissao ou alcada e HTTP 404 se a solicitacao nao existir.

O SQLite registra a decisao e a mudanca de status na mesma transacao. A segunda aprovacao tambem grava o evento `FullyApproved`.
