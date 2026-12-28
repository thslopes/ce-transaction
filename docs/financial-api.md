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

As notificacoes permanecem planejadas.

## Aprovar ou rejeitar solicitacao

Use `POST /requests/{id}/approve` para aprovar, sem corpo. Use `POST /requests/{id}/reject` para rejeitar. A justificativa e opcional. Se quiser informa-la, envie-a em JSON.

```json
{
  "reason": "Fatura duplicada"
}
```

Para decidir, o usuario precisa estar ativo e ter o perfil `approver`.

Quem criou a solicitacao nao pode aprova-la, mesmo tendo o perfil `approver`. A API retorna HTTP 403 e a solicitacao permanece em `pending_approval`. O criador que tambem tem o perfil `approver` pode rejeitar a propria solicitacao.

Uma decisao em `pending_approval` move a solicitacao diretamente para `approved` ou `rejected`. A decisao encerra a fase de aprovacao.

A resposta HTTP 200 inclui `request_id`, `approver_id`, `action`, `status`, `created_at` e `reason` quando informado. Cada solicitacao recebe uma unica decisao. Repetir a mesma decisao retorna o resultado original, incluindo o status registrado naquele momento. Uma tentativa de alterar a decisao ou decidir uma solicitacao finalizada retorna HTTP 409. A API retorna HTTP 403 se faltar permissao e HTTP 404 se a solicitacao nao existir.

O SQLite registra a decisao e a mudanca de status na mesma transacao. A transacao tambem grava o evento `ApprovalGranted` ou `ApprovalRejected`.

## Marcar como executada

`POST /requests/{id}/execute` exige um usuario ativo com o perfil `executor`. A observacao e opcional e, quando informada, vai em JSON.

```json
{
  "note": "Pago por transferencia"
}
```

A solicitacao precisa estar em `approved` e passa para `executed`. A resposta HTTP 200 inclui `request_id`, `executor_id`, `status`, `created_at` e `note` quando informada.

Quem criou ou aprovou a solicitacao nao pode executa-la. A API retorna HTTP 403.

Cada solicitacao e executada uma unica vez. Se o mesmo executor repetir o envio com a mesma observacao, recebe o registro original. Outro executor, outra observacao ou uma solicitacao que nao esta em `approved` retornam HTTP 409. Uma solicitacao inexistente retorna HTTP 404.

O SQLite grava a execucao, a mudanca de status e o evento `RequestExecuted` na mesma transacao.

## Consultar solicitacoes

Todas as rotas de consulta exigem um token Bearer de um usuario ativo.

| Rota | Perfil | Conteudo |
| --- | --- | --- |
| `GET /requests` | `requester`, `approver` ou `executor` | Solicitacoes visiveis ao usuario |
| `GET /requests/{id}` | `requester`, `approver` ou `executor` | Uma solicitacao visivel ao usuario |

A visibilidade soma os perfis do usuario:

- `requester`: as proprias solicitacoes.
- `approver`: todas as solicitacoes, exceto em `draft`. Esse status ainda nao existe.
- `executor`: somente as solicitacoes em `approved` e `executed`.
- `admin` sozinho: nenhuma. A API retorna HTTP 403.

### Filtro e ordenacao

`GET /requests` aceita:

- `status`: `pending_approval`, `approved`, `rejected` ou `executed`. Sem o parametro, retorna todos os status visiveis.
- `order`: `newest` (padrao) ou `oldest`, pela data de criacao.

O filtro restringe a visibilidade e nunca amplia o acesso. Um executor que filtra por `pending_approval` recebe uma lista vazia. Valores desconhecidos retornam HTTP 400.

As filas de trabalho usam a mesma rota:

- Aprovacao: `GET /requests?status=pending_approval&order=oldest`. Inclui as solicitacoes do proprio aprovador, que ele pode rejeitar, mas nao aprovar.
- Execucao: `GET /requests?status=approved&order=oldest`.

Consultar uma solicitacao inexistente ou que o usuario nao pode ver retorna HTTP 404.

### Paginacao

As listagens aceitam `page` (padrao 1) e `page_size` (padrao 20, maximo 100). Valores invalidos retornam HTTP 400.

```json
{
  "items": [],
  "total": 0,
  "page": 1,
  "page_size": 20
}
```

Cada item tem os mesmos campos da resposta de criacao. O historico de decisoes e eventos ainda nao e retornado.
