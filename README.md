# CE Transactions

## Visao Geral

Esta aplicacao tem como objetivo orquestrar a aprovacao de transacoes financeiras com foco em simplicidade e seguranca.

O fluxo de negocio envolve tres grupos principais:

- solicitantes
- aprovadores
- executores

O sistema tambem possui um perfil administrativo para gerenciar o ciclo de acesso dos usuarios.

No MVP, a aplicacao nao executa a transacao financeira em si. Ela recebe a solicitacao, conduz o fluxo de aprovacao, registra auditoria, notifica os envolvidos e despacha a solicitacao aprovada para o grupo executor.

## Estado atual

A API de acesso em Go e Fiber ja pode ser executada localmente. Ela cobre o bootstrap do primeiro administrador, o cadastro por link temporario, o login e a administracao de contas. Usuarios novos ficam inativos ate um administrador atribuir perfis e validar a conta.

O SQLite preserva contas, perfis, status e dados de validacao entre reinicios. As senhas sao armazenadas como hashes PBKDF2-HMAC-SHA-256 com salt individual. A chave de assinatura e gerada a cada inicio, o que invalida sessoes e links de cadastro anteriores.

Solicitantes podem criar pedidos em BRL com idempotencia, persistencia em SQLite e registro do evento de criacao. A API registra aprovacao ou rejeicao com controle por perfil. A API permite consultar solicitacoes e as filas de aprovacao e execucao. O despacho para executores faz parte do MVP planejado. A interface web, as notificacoes Firebase, os relatorios e a infraestrutura em GCP tambem estao pendentes.

## Como executar localmente

Use Go 1.27.1 ou superior. Para inicializar um banco vazio, configure o primeiro administrador com credenciais de desenvolvimento.

```sh
export ADMIN_NAME='Admin local'
export ADMIN_EMAIL='admin@example.test'
export ADMIN_PHONE='+5511999990000'
export ADMIN_PASSWORD='senha-descartavel-de-desenvolvimento'
go run ./cmd/api
```

A API escuta em `http://127.0.0.1:3000`. O banco local padrao e `ce-transactions.db`. Defina `ACCESS_DB_PATH` para usar outro arquivo em um diretorio existente. Nos proximos inicios com o mesmo banco, as variaveis do administrador podem ser omitidas.

Execute `go test ./...` para rodar os testes e `go vet ./...` para a analise estatica.

## Direcao Arquitetural

A arquitetura recomendada e serverless, orientada a eventos, com implantacao inicial em GCP.

A aplicacao deve ser composta por:

- uma API HTTP pequena para receber solicitacoes e decisoes de aprovacao
- uma camada de persistencia para manter o estado do workflow
- uma camada de eventos para desacoplar notificacoes e processamento assincrono
- um canal de notificacao web com Firebase
- endpoints de relatorio operacional e gerencial

Para o MVP, a entrega para o usuario deve priorizar web responsiva ou PWA. App nativo para iOS fica fora do escopo inicial por aumentar o custo operacional sem trazer beneficio proporcional neste momento.

## Principios do MVP

Os principios obrigatorios do MVP sao:

- simplicidade operacional
- seguranca por padrao
- trilha completa de auditoria
- idempotencia em operacoes criticas
- relatorios gerenciais basicos

Recomendacao adicional desde o inicio:

- RBAC por perfil

No MVP, os perfis sao uma propriedade do proprio usuario.

## Escopo do MVP

Incluido no MVP:

- bootstrap tecnico do primeiro usuario `admin`
- cadastro interno de usuarios por link temporario
- validacao administrativa de usuarios
- criacao de solicitacoes financeiras
- fluxo de aprovacao
- rejeicao de solicitacoes
- despacho para executores apos aprovacao
- notificacoes web com Firebase
- endpoints de relatorio de status e operacao
- auditoria de eventos do processo

Fora do escopo inicial:

- app nativo iOS
- aprovacao por push notification
- execucao financeira pela propria aplicacao
- engine BPM complexa
- automacoes avancadas de SLA e escalonamento

## Plataforma Recomendada

A base tecnica recomendada em GCP e:

- Cloud Run para a API HTTP
- Pub/Sub para eventos de dominio
- Cloud Tasks para retentativas e tarefas assincronas
- Secret Manager para segredos e credenciais
- Cloud Logging para observabilidade e trilhas operacionais
- Firebase Cloud Messaging para notificacoes web

Persistencia recomendada para o inicio:

- Firestore

Uso sugerido da persistencia operacional:

- usuarios com status `active` ou `inactive`
- perfis associados ao usuario
- solicitacoes financeiras e suas transicoes
- eventos de auditoria

Armazenamento complementar recomendado:

- Cloud Storage para anexos, exportacoes e consolidados

Alternativa caso o sistema precise cedo de consultas relacionais mais fortes, joins complexos ou transacoes mais rigidas:

- Cloud SQL

## Fluxo de Alto Nivel

1. Um solicitante cria uma solicitacao financeira.
2. A solicitacao entra no estado de pendente de aprovacao.
3. Os aprovadores analisam a solicitacao.
4. Quando a regra de aprovacao e satisfeita, a solicitacao muda para aprovada.
5. A aplicacao despacha a solicitacao para o grupo executor.
6. O sistema envia notificacoes web ao longo do processo.
7. Todos os eventos relevantes ficam registrados para auditoria e relatorios.

## Papeis de Acesso

### Admin

Pode:

- gerar link de cadastro
- listar usuarios
- validar usuario associando perfis e ativando acesso
- desativar usuario
- consultar trilha administrativa

Nao pode automaticamente:

- substituir regras de negocio de aprovacao sem possuir tambem o perfil adequado
- consultar solicitacoes apenas com o perfil administrativo

### Solicitante

Pode:

- criar solicitacoes
- consultar solicitacoes proprias
- acompanhar status

Nao pode:

- aprovar
- rejeitar
- executar

### Aprovador

Pode:

- consultar solicitacoes, exceto em `draft`
- aprovar
- rejeitar, inclusive solicitacoes que criou

Nao pode:

- aprovar solicitacoes que criou
- executar transacoes

### Executor

Pode:

- consultar solicitacoes totalmente aprovadas
- receber solicitacoes despachadas para execucao
- atualizar o andamento operacional, se esse recurso entrar no MVP

Nao pode:

- aprovar ou rejeitar solicitacoes

## Modelo de Workflow

Estados minimos recomendados:

- draft
- pending_approval
- approved
- rejected
- dispatched
- cancelled

Eventos minimos recomendados:

- RequestCreated
- ApprovalRequested
- ApprovalGranted
- ApprovalRejected
- ExecutionDispatched
- NotificationFailed

Na consulta de solicitacoes, as filas sao a listagem filtrada por status e listam da mais antiga para a mais nova e a listagem geral da mais nova para a mais antiga, ambas com limite por pagina.

## Notificacoes no MVP

No MVP, a aplicacao usara notificacoes web com Firebase Cloud Messaging como canal principal de notificacao.

A entrega deve priorizar:

- Android
- desktop web
- PWA instalada

Suporte em iOS web pode existir, mas nao deve ser tratado como base principal do MVP por restricoes de plataforma e menor previsibilidade operacional.

Exemplos de eventos de notificacao:

- nova solicitacao criada
- solicitacao aguardando aprovacao
- solicitacao aprovada
- solicitacao rejeitada
- solicitacao enviada para execucao

As decisoes de aprovar ou rejeitar devem ocorrer em fluxo autenticado da aplicacao, nao diretamente na notificacao.

Fallback recomendado para eventos criticos:

- e-mail

## Endpoints da API

| Metodo | Rota | Acesso |
| --- | --- | --- |
| POST | `/login` | Credenciais de um usuario ativo com perfil |
| POST | `/signup` | Token de cadastro no corpo da requisicao |
| GET | `/me` | Usuario autenticado |
| POST | `/users/registration-link` | Administrador |
| GET | `/users` | Administrador |
| POST | `/users/{id}/validate` | Administrador |
| POST | `/users/{id}/deactivate` | Administrador |
| POST | `/users/{id}/reactivate` | Administrador |

O endpoint `POST /requests` cria solicitacoes financeiras e exige o perfil `requester` e uma chave de idempotencia. Os endpoints `POST /requests/{id}/approve` e `POST /requests/{id}/reject` exigem perfil `approver`. `GET /requests` e `GET /requests/{id}` consultam solicitacoes. A listagem aceita filtro por `status` e ordenacao por `order`, e atende as filas de trabalho. As proximas rotas devem permitir despachar para execucao e consultar relatorios.

## Telas Esperadas no MVP

A aplicacao deve expor ao menos as seguintes telas ou paginas:

- login e acesso autenticado
- listagem de usuarios para admin
- validacao de usuario para admin
- dashboard inicial por perfil
- criacao de solicitacao financeira
- listagem de solicitacoes
- detalhe de solicitacao
- fila de aprovacoes para aprovadores
- fila de execucao para executores
- relatorios operacionais
- preferencias de notificacao

Resumo funcional por tela:

- Dashboard: exibir pendencias, itens recentes e atalhos conforme o perfil do usuario.
- Gestao de usuarios: permitir listar usuarios, inspecionar status, perfis e ativar acesso.
- Validacao de usuario: permitir ao admin definir perfis e ativar o usuario em uma unica acao.
- Criacao de solicitacao: permitir abertura de nova solicitacao com dados obrigatorios e anexos, quando houver.
- Listagem: permitir filtro por status, periodo, solicitante e responsavel.
- Detalhe: mostrar historico, aprovacoes, auditoria e dados completos da solicitacao.
- Fila de aprovacoes: destacar itens pendentes de decisao.
- Fila de execucao: mostrar apenas itens totalmente aprovados e prontos para despacho ou acompanhamento operacional.
- Relatorios: consolidar volume, tempo medio, pendencias e backlog.
- Preferencias de notificacao: permitir controle de permissao, dispositivo e fallback de notificacao.

## Relatorios do MVP

Os relatorios iniciais devem cobrir:

- solicitacoes pendentes de aprovacao
- solicitacoes aprovadas
- solicitacoes rejeitadas
- backlog de execucao
- tempo medio de aprovacao
- volume por periodo

## Requisitos de Seguranca

Controles minimos:

- autenticacao forte
- autorizacao por papel
- trilha imutavel de auditoria
- idempotencia
- protecao contra replay
- segregacao de segredos

Identidade recomendada:

- cadastro interno no MVP, com evolucao futura para Identity Platform ou integracao com IdP corporativo via OIDC

Bootstrap inicial recomendado:

- o primeiro usuario `admin` deve ser criado por mecanismo tecnico controlado, fora das rotas publicas

No MVP, o controle de acesso deve considerar, no minimo:

- identificador do usuario
- status `active` ou `inactive`
- perfis do usuario

## Estrategia de Validacao

A solucao deve ser validada com foco em:

- transicoes corretas de estado
- prevencao de duplicidade
- autorizacao por papel
- despacho apenas apos aprovacao
- retentativas em falhas de notificacao
- rastreabilidade completa para auditoria

## Fases de Implementacao

### Fase 1: Dominio e Seguranca

- definir fluxo de cadastro e validacao administrativa
- definir workflow de negocio
- definir regras de aprovacao
- definir papeis de acesso
- definir eventos auditaveis

### Fase 2: Base Tecnica

- configurar stack serverless em GCP
- definir persistencia
- definir contratos de evento
- definir notificacoes web com Firebase

### Fase 3: API e Workflow

- implementar endpoints principais
- implementar estados e transicoes
- implementar aprovacao e rejeicao
- implementar idempotencia

### Fase 4: Notificacao e Relatorios

- enviar notificacoes web com Firebase
- expor relatorios operacionais
- consolidar observabilidade

### Fase 5: Hardening

- revisar seguranca
- revisar auditoria
- revisar recuperacao e replay
- preparar operacao

## Proximos Passos

1. Implementar consulta de detalhes e filas de aprovacao e execucao.
2. Definir e implementar o despacho apos aprovacao.
3. Detalhar a arquitetura GCP para despacho, notificacoes e relatorios.

## Documentacao complementar

- [Casos de uso do MVP](docs/use-cases.md)
- [Contratos da API de acesso e administracao](docs/access-api.md)
- [API de solicitacoes financeiras](docs/financial-api.md)
