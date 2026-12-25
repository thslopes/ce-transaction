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

A selecao dos aprovadores, a aprovacao e as notificacoes fazem parte das proximas etapas.
