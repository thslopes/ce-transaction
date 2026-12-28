# Casos de Uso do MVP

## Objetivo

Este documento detalha os principais casos de uso do MVP da aplicacao de aprovacao de transacoes financeiras. O foco e transformar a visao arquitetural em comportamento verificavel, servindo como base para testes, modelagem de dominio e implementacao incremental.

## Estado da implementacao

A API implementa o bootstrap do primeiro administrador, UC-00 a UC-05, a consulta do proprio perfil e a reativacao de usuarios. As contas e os dados de validacao persistem no SQLite entre reinicios.

UC-06 ja contempla criacao pela API, idempotencia e registro do evento de criacao. A API ja cobre o registro de aprovacao e rejeicao com autorizacao por perfil (UC-07 e UC-08), alem da consulta de solicitacoes e das filas de aprovacao e execucao (UC-11 e UC-12). O executor marca solicitacoes aprovadas como executadas (UC-10). Telas, notificacoes e relatorios ainda estao pendentes.

## Atores

- Admin: gerencia usuarios, perfis e status de acesso.
- Candidato: utiliza o link de cadastro para criar sua conta inicial.
- Solicitante: cria e acompanha solicitacoes.
- Aprovador: analisa e decide sobre solicitacoes pendentes de aprovacao.
- Executor: recebe solicitacoes totalmente aprovadas para processamento operacional.
- Sistema: aplica regras de negocio, registra auditoria e dispara notificacoes.

## Convencoes

- Toda acao relevante deve gerar evento de auditoria.
- Toda operacao de escrita deve ser idempotente quando aplicavel.
- Solicitacoes rejeitadas nao podem voltar para aprovadas sem novo fluxo definido.
- O cadastro do usuario e interno no MVP.
- O cadastro nao concede acesso automatico ao sistema.
- O acesso efetivo exige usuario com `status = active` e ao menos um perfil associado.
- Os perfis sao uma propriedade do usuario.
- O primeiro usuario `admin` do sistema e criado por bootstrap tecnico, fora do fluxo publico de cadastro.

## UC-00 Gerar Link de Cadastro

### Objetivo

Permitir que o admin gere um link temporario para que um candidato realize seu cadastro inicial.

### Ator principal

- Admin

### Pre-condicoes

- O admin esta autenticado.
- O admin possui perfil `admin`.
- Existe ao menos um `admin` inicial previamente criado por bootstrap tecnico.

### Fluxo principal

1. O admin acessa a area de administracao de usuarios.
2. O admin solicita a geracao de um link de cadastro.
3. O sistema gera um token assinado com validade curta.
4. O sistema monta o link de cadastro com o token.
5. O admin compartilha o link com o candidato.

### Fluxos alternativos

- Se o usuario nao possuir perfil `admin`, a acao e negada.

### Resultado esperado

- Link temporario de cadastro gerado com sucesso.

### Testes minimos derivados

- Admin consegue gerar link temporario.
- Usuario sem perfil `admin` nao consegue gerar link.

## UC-01 Realizar Cadastro

### Objetivo

Permitir que um candidato utilize um link valido para criar sua conta inicial no sistema.

### Ator principal

- Candidato

### Pre-condicoes

- O candidato possui link com token valido.

### Fluxo principal

1. O candidato acessa o link de cadastro.
2. O sistema valida assinatura e expiracao do token.
3. O candidato informa nome, e-mail, telefone e senha.
4. O sistema valida os dados obrigatorios.
5. O sistema cria o usuario com `status = inactive`.
6. O sistema grava o usuario com `profiles = []`.
7. O sistema registra evento de auditoria de criacao do usuario.

### Fluxos alternativos

- Se o token estiver expirado ou invalido, o cadastro e bloqueado.
- Se ja existir usuario com o identificador unico adotado pelo sistema, o cadastro e rejeitado.

### Resultado esperado

- Usuario criado sem acesso efetivo ao sistema.

### Testes minimos derivados

- Cadastro com token valido cria usuario `inactive`.
- Cadastro com token expirado falha.
- Cadastro duplicado para o mesmo identificador falha.

## UC-02 Listar Usuarios

### Objetivo

Permitir que o admin visualize usuarios cadastrados, seus perfis e seu status de acesso.

### Ator principal

- Admin

### Pre-condicoes

- O admin esta autenticado.
- O admin possui perfil `admin`.

### Fluxo principal

1. O admin acessa a listagem de usuarios.
2. O sistema retorna usuarios com nome, e-mail, telefone, status, perfis e datas relevantes.
3. O admin filtra ou ordena os resultados.

### Resultado esperado

- O admin visualiza os usuarios necessarios para validacao e gestao.

### Testes minimos derivados

- Admin consegue listar usuarios.
- Usuario sem perfil `admin` nao consegue listar usuarios.

## UC-03 Validar Usuario

### Objetivo

Permitir que o admin libere o acesso de um usuario cadastrando seus perfis e ativando sua conta em uma unica acao.

### Ator principal

- Admin

### Pre-condicoes

- O admin esta autenticado.
- O admin possui perfil `admin`.
- O usuario alvo existe no sistema.
- O usuario alvo esta `inactive`.

### Fluxo principal

1. O admin acessa o detalhe de um usuario.
2. O admin define um ou mais perfis para o usuario.
3. O admin confirma a validacao.
4. O sistema associa os perfis ao usuario.
5. O sistema altera o `status` para `active`.
6. O sistema registra `validated_at` e `validated_by`.
7. O sistema grava auditoria da validacao.

### Fluxos alternativos

- Se nenhum perfil for informado, a validacao e rejeitada.
- Se o usuario ja estiver ativo, a operacao e tratada como atualizacao ou rejeitada, conforme a regra adotada.

### Resultado esperado

- Usuario ativo e apto a acessar o sistema conforme seus perfis.

### Testes minimos derivados

- Validacao com perfis ativa o usuario.
- Validacao sem perfis falha.
- Usuario ativo com perfis corretos pode acessar rotas protegidas.

## UC-04 Desativar Usuario

### Objetivo

Permitir que o admin suspenda o acesso de um usuario sem apagar seu historico.

### Ator principal

- Admin

### Pre-condicoes

- O admin esta autenticado.
- O admin possui perfil `admin`.
- O usuario alvo existe no sistema.

### Fluxo principal

1. O admin seleciona um usuario.
2. O admin solicita a desativacao.
3. O sistema altera o `status` para `inactive`.
4. O sistema registra auditoria.

### Resultado esperado

- Usuario perde acesso sem remocao do historico.

### Testes minimos derivados

- Usuario desativado nao acessa rotas protegidas.

## UC-05 Autenticar Usuario

### Objetivo

Permitir que um usuario cadastrado acesse a aplicacao com suas credenciais internas e receba o contexto de autorizacao adequado.

### Ator principal

- Usuario

### Pre-condicoes

- O usuario concluiu cadastro.
- O usuario possui credenciais validas.

### Fluxo principal

1. O usuario acessa a tela de login.
2. O usuario informa suas credenciais.
3. O sistema valida as credenciais internas.
4. O sistema carrega o usuario interno.
5. O sistema verifica se o usuario esta `active`.
6. O sistema carrega os perfis do usuario.
7. O sistema cria a sessao autenticada ou emite o token de acesso.
8. O usuario e encaminhado ao dashboard adequado.

### Fluxos alternativos

- Se as credenciais forem invalidas, o acesso e negado.
- Se o usuario estiver `inactive`, o acesso e negado.
- Se o usuario estiver ativo mas sem perfis, o acesso e negado.

### Resultado esperado

- Usuario autenticado com contexto de autorizacao carregado.

### Testes minimos derivados

- Usuario ativo com perfil recebe sessao valida.
- Usuario `inactive` nao acessa o sistema.
- Usuario sem perfil nao acessa o sistema.

## UC-06 Criar Solicitacao Financeira

### Objetivo

Permitir que um solicitante abra uma nova solicitacao financeira para posterior aprovacao.

### Ator principal

- Solicitante

### Pre-condicoes

- O usuario esta autenticado.
- O usuario possui perfil de solicitante.
- Os dados obrigatorios da solicitacao estao disponiveis.

### Fluxo principal

1. O solicitante acessa a tela de criacao.
2. O solicitante informa os dados obrigatorios da solicitacao.
3. O sistema valida os campos e regras minimas de preenchimento.
4. O sistema cria a solicitacao com status inicial `pending_approval`.
5. O sistema registra evento de auditoria de criacao.
6. O sistema identifica os aprovadores elegiveis.
7. O sistema prepara o envio de notificacoes aos aprovadores.

### Fluxos alternativos

- Se os dados obrigatorios estiverem incompletos, o sistema rejeita a criacao e informa os erros.
- Se o solicitante reenviar a mesma requisicao com a mesma chave de idempotencia, o sistema retorna o mesmo resultado sem duplicar a solicitacao.

### Resultado esperado

- Solicitacao criada com identificador unico.
- Status inicial definido.
- Auditoria registrada.

### Testes minimos derivados

- Criar solicitacao valida resulta em `pending_approval`.
- Criacao duplicada com a mesma chave nao gera nova solicitacao.
- Criacao invalida falha sem persistir estado parcial.

## UC-07 Aprovar Solicitacao

### Objetivo

Permitir que um aprovador registre aprovacao valida de uma solicitacao pendente.

### Ator principal

- Aprovador

### Pre-condicoes

- O usuario esta autenticado.
- O usuario possui perfil de aprovador.
- A solicitacao esta em estado aprovavel.

### Fluxo principal

1. O aprovador acessa sua fila de aprovacoes.
2. O aprovador abre o detalhe da solicitacao.
3. O aprovador registra a aprovacao.
4. O sistema valida perfil, autoria, estado atual e duplicidade.
5. O sistema registra a aprovacao.
6. O sistema atualiza o status diretamente para `approved`.
7. O sistema registra evento de auditoria.

### Fluxos alternativos

- Se o aprovador for o proprio solicitante, o sistema nega a aprovacao.
- Se a mesma aprovacao for reenviada, o sistema nao conta a aprovacao duas vezes.
- Se a solicitacao ja estiver rejeitada ou finalizada, o sistema rejeita a acao.

### Resultado esperado

- Aprovacao registrada uma unica vez.
- Status recalculado corretamente.

### Testes minimos derivados

- Uma aprovacao valida move para `approved`.
- O solicitante nao consegue aprovar a propria solicitacao.
- Aprovacao duplicada nao altera estado.

## UC-08 Rejeitar Solicitacao

### Objetivo

Permitir que um aprovador rejeite uma solicitacao dentro de sua responsabilidade.

### Ator principal

- Aprovador

### Pre-condicoes

- O usuario esta autenticado.
- O usuario possui perfil de aprovador.
- A solicitacao esta em estado rejeitavel.

### Fluxo principal

1. O aprovador acessa o detalhe da solicitacao.
2. O aprovador informa a rejeicao.
3. O sistema valida permissao e estado.
4. O sistema altera o status para `rejected`.
5. O sistema registra evento de auditoria.
6. O sistema prepara notificacao para o solicitante.

### Fluxos alternativos

- Se a solicitacao ja estiver finalizada, a rejeicao nao e permitida.
- Se o usuario nao possuir permissao, a acao e negada.
- O aprovador pode rejeitar uma solicitacao que ele mesmo criou.

### Resultado esperado

- Solicitacao rejeitada e bloqueada para novas aprovacoes no fluxo atual.

### Testes minimos derivados

- Rejeicao valida move para `rejected`.
- Solicitacao rejeitada nao aceita nova aprovacao.

## UC-10 Marcar Solicitacao como Executada

### Objetivo

Permitir que o executor registre que uma solicitacao aprovada foi executada.

### Ator principal

- Executor

### Pre-condicoes

- O usuario esta autenticado e possui perfil de executor.
- A solicitacao esta com status `approved`.
- O executor nao criou nem aprovou a solicitacao.

### Fluxo principal

1. O executor acessa a lista de solicitacoes aprovadas.
2. O executor marca uma solicitacao como executada, com observacao opcional.
3. O sistema valida perfil, autoria, aprovacao e estado.
4. O sistema altera o status para `executed`.
5. O sistema registra quem executou, quando e o evento `RequestExecuted`.

### Fluxos alternativos

- Se o executor criou ou aprovou a solicitacao, a acao e negada.
- Se a solicitacao nao estiver `approved`, a acao e rejeitada.
- Se o mesmo executor repetir o envio, o sistema retorna o registro original.

### Resultado esperado

- Solicitacao executada uma unica vez, com auditoria.

### Testes minimos derivados

- Solicitacao aprovada passa para `executed`.
- Solicitacao nao aprovada nao e executada.
- Quem criou ou aprovou nao consegue executar.

## UC-11 Consultar Fila de Aprovacao

### Objetivo

Permitir que aprovadores visualizem apenas itens relevantes para sua atuacao.

### Ator principal

- Aprovador

### Pre-condicoes

- O usuario esta autenticado como aprovador.

### Fluxo principal

1. O aprovador acessa a fila de aprovacoes.
2. O sistema lista solicitacoes pendentes compativeis com seu perfil.
3. O aprovador filtra ou ordena os itens.

### Resultado esperado

- O aprovador visualiza apenas itens elegiveis para decisao.

### Testes minimos derivados

- Itens rejeitados ou concluidos nao aparecem como pendentes.

## UC-12 Consultar Fila de Execucao

### Objetivo

Permitir que executores visualizem somente o que esta pronto para processamento operacional.

### Ator principal

- Executor

### Pre-condicoes

- O usuario esta autenticado como executor.

### Fluxo principal

1. O executor acessa a fila de execucao.
2. O sistema lista apenas solicitacoes com status apto para execucao.
3. O executor consulta o detalhe do item.

### Resultado esperado

- O executor nao visualiza itens ainda pendentes de aprovacao.

### Testes minimos derivados

- Apenas itens aprovados sao retornados para o executor.

## UC-13 Consultar Relatorio Operacional

### Objetivo

Permitir visibilidade gerencial sobre volume, status e backlog do processo.

### Ator principal

- Usuario autorizado

### Pre-condicoes

- O usuario esta autenticado.
- O usuario possui permissao para relatorios.

### Fluxo principal

1. O usuario acessa a area de relatorios.
2. O sistema consolida dados por status, periodo e fila.
3. O sistema exibe totais e indicadores principais.

### Resultado esperado

- Relatorio operacional com pendencias, aprovadas, rejeitadas e backlog.

### Testes minimos derivados

- O relatorio retorna contagens coerentes com os estados das solicitacoes.

## Regras Transversais de Acesso

- Toda rota protegida exige usuario autenticado.
- Toda rota protegida exige usuario interno existente.
- Toda rota protegida exige `status = active`.
- Toda rota protegida exige ao menos um perfil compativel com a operacao.

## Reativar usuario

Um administrador ativo pode reativar uma conta desativada por meio de `POST /users/{id}/reactivate`. A conta precisa ter pelo menos um perfil. A reativacao preserva os perfis e os dados da validacao anterior.

## Consulta de solicitacoes

- O solicitante consulta as proprias solicitacoes.
- O aprovador consulta todas as solicitacoes, exceto em `draft`.
- O executor consulta somente solicitacoes em `approved` e `executed`.
- O perfil `admin` sozinho nao consulta solicitacoes.
- Uma solicitacao que o usuario nao pode ver e tratada como inexistente.
- A listagem aceita filtro por status, que restringe o resultado sem ampliar o acesso.
- As filas sao a listagem filtrada por status. A fila de aprovacao inclui as solicitacoes do proprio aprovador.
- As filas listam da mais antiga para a mais nova (`order=oldest`) e a listagem geral da mais nova para a mais antiga, com limite por pagina.

## Documentacao complementar

- [Contratos da API de acesso e administracao](access-api.md)
- [Visao geral e execucao local](../README.md)
- [API de solicitacoes financeiras](financial-api.md)
