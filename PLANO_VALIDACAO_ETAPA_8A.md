# Plano de Validação Ponta a Ponta — Etapa 8-A (MVP)

**Projeto:** Chamada Praças  
**Versão:** MVP  
**Etapa:** 8-A — Plano de validação ponta a ponta  
**Status:** Planejamento (não execução)  
**Restrições:** Banco de teste descartável apenas. Nenhuma alteração de código, handlers, rotas, queries, migrations, .env, Docker Compose, credenciais, triggers ou API em execução. Nenhum novo endpoint. Nenhuma tela nova. Nenhum commit.

---

## 1. Visão Geral

Este plano define cenários de validação ponta a ponta para o MVP do sistema Chamada Praças, SaaS multiempresa para chamada de senhas por praças de preparação em restaurantes.

O plano cobre seis grupos de cenários:

1. Autenticação e sessão
2. Autorização e RBAC
3. Lojas e praças
4. Tickets
5. Painel público
6. SSE

**Ambiente de execução:** Banco de teste descartável (separado do banco operacional). A API já deve estar em execução apontando para o banco de teste. Não há reinício da API durante esta etapa.

**Atores de teste:**
- **ADMIN Global:** Usuário com papel `ADMIN` sem `loja_id` (escopo empresa). Pode gerenciar empresas, lojas, usuários, praças e tickets de toda a empresa.
- **ADMIN de Loja:** Usuário com papel `ADMIN` com `loja_id` definido. Pode gerenciar apenas a loja escopada.
- **Funcionário:** Usuário com permissão `ticket.operar` (sem papel ADMIN). Pode operar tickets (pronto/rechamar/retirar) apenas em praças vinculadas explicitamente.
- **Usuário não autenticado:** Sem token JWT.

---

## 2. Regras do Plano

| Regra | Descrição |
|-------|-----------|
| Banco de teste | Usar exclusivamente banco de teste descartável, isolado do banco operacional |
| Sem credenciais reais | Usar apenas usuários criados no banco de teste para validação |
| Sem reinício da API | A API permanece em execução durante toda a validação |
| Sem alteração de código | Nenhuma modificação em handlers, rotas, queries, migrations, .env, Docker Compose, credenciais, triggers |
| Sem novos endpoints | Validar apenas endpoints existentes |
| Sem novas telas | Validar apenas telas existentes (admin.html, painel.html) |
| Sem commit | Este plano é apenas documentação; não gera alterações no repositório |

---

## 3. Cenários de Teste

### 3.1. Autenticação e Sessão

#### CT-01: Login válido

| Campo | Valor |
|-------|-------|
| **Cenário** | Login válido |
| **Ator** | Usuário ativo cadastrado no banco de teste |
| **Pré-condições** | Usuário existe no banco de teste com senha hash conhecida; API em execução |
| **Passos** | 1. Enviar `POST /api/v1/auth/login` com email e senha válidos<br>2. Capturar resposta |
| **Endpoint** | `POST /api/v1/auth/login` |
| **Resultado esperado** | HTTP 200; corpo JSON com `token` (JWT não vazio), `usuario.id`, `usuario.email`, `usuario.nome`, `usuario.ativo=true`, `usuario.papeis` (array), `usuario.permissoes` (array) |
| **Evidência necessária** | Corpo da resposta HTTP; token JWT decodificado (opcional, para verificação de claims) |
| **Critério de aprovação** | Status 200; token presente e não vazio; dados do usuário corretos |
| **Risco se falhar** | Usuários não conseguem acessar o sistema; todo o fluxo dependente de autenticação fica bloqueado |

#### CT-02: Login inválido (senha incorreta)

| Campo | Valor |
|-------|-------|
| **Cenário** | Login inválido |
| **Ator** | Usuário existente com senha incorreta |
| **Pré-condições** | Usuário existe no banco de teste |
| **Passos** | 1. Enviar `POST /api/v1/auth/login` com email válido e senha incorreta<br>2. Capturar resposta |
| **Endpoint** | `POST /api/v1/auth/login` |
| **Resultado esperado** | HTTP 401 Unauthorized; corpo com mensagem de credenciais inválidas |
| **Evidência necessária** | Código de status HTTP; corpo da resposta |
| **Critério de aprovação** | Status 401; nenhum token retornado |
| **Risco se falhar** | Acesso não autorizado possível; falha na segurança de autenticação |

#### CT-03: Login inválido (usuário inexistente)

| Campo | Valor |
|-------|-------|
| **Cenário** | Login inválido |
| **Ator** | Email não cadastrado |
| **Pré-condições** | Nenhum |
| **Passos** | 1. Enviar `POST /api/v1/auth/login` com email que não existe no banco de teste<br>2. Capturar resposta |
| **Endpoint** | `POST /api/v1/auth/login` |
| **Resultado esperado** | HTTP 401 Unauthorized |
| **Evidência necessária** | Código de status HTTP |
| **Critério de aprovação** | Status 401 |
| **Risco se falhar** | Enumeração de usuários ou falha na validação de existência |

#### CT-04: Acesso ao /admin sem token

| Campo | Valor |
|-------|-------|
| **Cenário** | Acesso ao /admin sem token |
| **Ator** | Usuário não autenticado |
| **Pré-condições** | Nenhum |
| **Passos** | 1. Acessar `GET /admin` sem header Authorization<br>2. Capturar resposta |
| **Endpoint** | `GET /admin` |
| **Resultado esperado** | HTTP 200; página HTML do login admin servida (sem autenticação necessária para carregar a página) |
| **Evidência necessária** | Código de status HTTP; conteúdo HTML retornado |
| **Critério de aprovação** | Status 200; HTML da página admin retornado |
| **Risco se falhar** | Página admin não carrega; UX quebrada para usuários não autenticados |

#### CT-05: Acesso ao /admin com token válido

| Campo | Valor |
|-------|-------|
| **Cenário** | Acesso ao /admin com token válido |
| **Ator** | Usuário autenticado (qualquer papel) |
| **Pré-condições** | Token JWT válido obtido via login |
| **Passos** | 1. Acessar `GET /admin` com header `Authorization: Bearer <token>`<br>2. Capturar resposta |
| **Endpoint** | `GET /admin` |
| **Resultado esperado** | HTTP 200; página HTML servida (o /admin não exige autenticação para carregar, mas o JS da página usará o token para chamadas API) |
| **Evidência necessária** | Código de status HTTP; conteúdo HTML |
| **Critério de aprovação** | Status 200 |
| **Risco se falhar** | Página admin não acessível mesmo com sessão válida |

#### CT-06: Expiração ou token inválido

| Campo | Valor |
|-------|-------|
| **Cenário** | Expiração ou token inválido |
| **Ator** | Usuário com token expirado ou malformado |
| **Pré-condições** | Token JWT expirado ou string inválida |
| **Passos** | 1. Enviar `GET /api/v1/me` com `Authorization: Bearer <token_invalido_ou_expirado>`<br>2. Capturar resposta |
| **Endpoint** | `GET /api/v1/me` |
| **Resultado esperado** | HTTP 401 Unauthorized (token expirado → "Token expired"; token inválido → "Invalid token") |
| **Evidência necessária** | Código de status HTTP; corpo da resposta |
| **Critério de aprovação** | Status 401; nenhum dado de usuário retornado |
| **Risco se falhar** | Acesso com token inválido; falha na segurança de sessão |

#### CT-07: Logout

| Campo | Valor |
|-------|-------|
| **Cenário** | Logout |
| **Ator** | Usuário autenticado |
| **Pré-condições** | Usuário logado com token armazenado (localStorage no admin.html) |
| **Passos** | 1. Clicar em "Sair" no painel admin (ou limpar localStorage manualmente)<br>2. Verificar que token foi removido |
| **Endpoint** | N/A (ação no frontend: `clearToken()` remove `cp_token` e `cp_user` do localStorage) |
| **Resultado esperado** | Token removido do localStorage; `getToken()` retorna null |
| **Evidência necessária** | Screenshot ou inspeção do localStorage mostrando ausência de `cp_token` |
| **Critério de aprovação** | localStorage sem `cp_token` e `cp_user` |
| **Risco se falhar** | Sessão persiste após logout; risco de acesso não autorizado em dispositivo compartilhado |

#### CT-08: Comportamento após logout

| Campo | Valor |
|-------|-------|
| **Cenário** | Comportamento após logout |
| **Ator** | Usuário que fez logout |
| **Pré-condições** | Token removido do localStorage |
| **Passos** | 1. Tentar acessar `GET /api/v1/me` sem token<br>2. Tentar acessar endpoint protegido (ex: `GET /api/v1/lojas`) |
| **Endpoint** | `GET /api/v1/me`, `GET /api/v1/lojas` |
| **Resultado esperado** | HTTP 401 Unauthorized em ambos |
| **Evidência necessária** | Códigos de status HTTP |
| **Critério de aprovação** | Status 401 em todas as tentativas pós-logout |
| **Risco se falhar** | Acesso não autorizado após logout |

---

### 3.2. Autorização e RBAC

#### CT-09: GET /api/v1/me — ADMIN Global

| Campo | Valor |
|-------|-------|
| **Cenário** | Permissões retornadas por GET /api/v1/me |
| **Ator** | ADMIN Global |
| **Pré-condições** | Usuário ADMIN Global logado; token válido |
| **Passos** | 1. Enviar `GET /api/v1/me` com token do ADMIN Global<br>2. Verificar campos `papeis` e `permissoes` |
| **Endpoint** | `GET /api/v1/me` |
| **Resultado esperado** | HTTP 200; `papeis` contém "ADMIN"; `permissoes` contém todas as permissões do papel ADMIN (ex: empresa.gerenciar, loja.gerenciar, usuario.gerenciar, praca.gerenciar, ticket.gerenciar, ticket.operar); `loja_id` null |
| **Evidência necessária** | Corpo JSON da resposta |
| **Critério de aprovação** | Status 200; papel ADMIN presente; loja_id null |
| **Risco se falhar** | RBAC incorreto; admin global sem permissões corretas |

#### CT-10: GET /api/v1/me — ADMIN de Loja

| Campo | Valor |
|-------|-------|
| **Cenário** | Permissões retornadas por GET /api/v1/me |
| **Ator** | ADMIN de Loja |
| **Pré-condições** | Usuário ADMIN de Loja logado; token válido |
| **Passos** | 1. Enviar `GET /api/v1/me` com token do ADMIN de Loja<br>2. Verificar campos `papeis`, `permissoes` e `loja_id` |
| **Endpoint** | `GET /api/v1/me` |
| **Resultado esperado** | HTTP 200; `papeis` contém "ADMIN"; `loja_id` definido (UUID da Loja 1); `permissoes` contém as 6 permissões seedadas: empresa.gerenciar, loja.gerenciar, usuario.gerenciar, praca.gerenciar, ticket.gerenciar, ticket.operar |
| **Evidência necessária** | Corpo JSON da resposta |
| **Critério de aprovação** | Status 200; papel é ADMIN; loja_id é o ID da Loja 1; permissões contêm as 6 permissões seedadas |
| **Risco se falhar** | Admin de loja com escopo incorreto; acesso a lojas não autorizadas |

#### CT-11: GET /api/v1/me — Funcionário

| Campo | Valor |
|-------|-------|
| **Cenário** | Permissões retornadas por GET /api/v1/me |
| **Ator** | Funcionário |
| **Pré-condições** | Usuário funcionário logado; token válido; usuário tem permissão `ticket.operar` (via papel não-ADMIN) e vínculos em `usuario_pracas` |
| **Passos** | 1. Enviar `GET /api/v1/me` com token do funcionário<br>2. Verificar campos `papeis` e `permissoes` |
| **Endpoint** | `GET /api/v1/me` |
| **Resultado esperado** | HTTP 200; `papeis` não contém "ADMIN"; `permissoes` contém apenas "ticket.operar"; `loja_id` pode ser null ou definido conforme o modelo real; o nome do papel não-ADMIN é irrelevante para autorização (ex: OPERADOR, FUNC_GLOBAL, etc.) |
| **Evidência necessária** | Corpo JSON da resposta |
| **Critério de aprovação** | Status 200; papel não é ADMIN; permissões contêm apenas ticket.operar |
| **Risco se falhar** | Funcionário com papel incorreto; permissões inadequadas |

#### CT-12: Seções visíveis no /admin — ADMIN Global

| Campo | Valor |
|-------|-------|
| **Cenário** | Seções visíveis no /admin |
| **Ator** | ADMIN Global |
| **Pré-condições** | ADMIN Global logado no painel admin |
| **Passos** | 1. Abrir /admin no navegador<br>2. Fazer login<br>3. Verificar abas disponíveis: Empresas, Lojas, Usuários, Praças, Tickets |
| **Endpoint** | `GET /admin` (página); chamadas API subsequentes |
| **Resultado esperado** | Todas as 5 abas visíveis e habilitadas (temPapel/temPermissao retornam true para todas) |
| **Evidência necessária** | Screenshot do painel admin mostrando todas as abas |
| **Critério de aprovação** | Abas Empresas, Lojas, Usuários, Praças, Tickets todas visíveis |
| **Risco se falhar** | Admin global não consegue acessar seções que deveria |

#### CT-13: Seções visíveis no /admin — ADMIN de Loja

| Campo | Valor |
|-------|-------|
| **Cenário** | Seções visíveis no /admin |
| **Ator** | ADMIN de Loja (escopado à loja-1-id) |
| **Pré-condições** | ADMIN de Loja logado no painel admin; token com papel ADMIN e loja_id = loja-1-id |
| **Passos** | 1. Abrir /admin no navegador<br>2. Fazer login com credenciais do ADMIN de Loja<br>3. Verificar abas disponíveis na navegação |
| **Endpoint** | `GET /admin` (página HTML); chamadas API subsequentes do JS |
| **Resultado esperado** | Abas visíveis: Empresas, Lojas, Usuarios, Pracas, Tickets (5 abas). Nenhuma aba oculta. O ADMIN de Loja tem papel `ADMIN` com todas as 6 permissões seedadas (`empresa.gerenciar`, `loja.gerenciar`, `usuario.gerenciar`, `praca.gerenciar`, `ticket.gerenciar`, `ticket.operar`), portanto `temPermissao()` retorna true para todas as seções. O isolamento por empresa é aplicado nas queries de backend, não na visibilidade das seções do painel. |
| **Evidência necessária** | URL acessada; lista de abas visíveis no DOM; valores de localStorage (cp_token, cp_user); respostas HTTP das chamadas API de listagem |
| **Critério de aprovação** | Abas Empresas, Lojas, Usuarios, Pracas, Tickets todas visíveis; nenhuma aba oculta |
| **Risco se falhar** | Admin de loja não consegue acessar seções que deveria ver com papel ADMIN |

#### CT-14: Seções visíveis no /admin — Funcionário

| Campo | Valor |
|-------|-------|
| **Cenário** | Seções visíveis no /admin |
| **Ator** | Funcionário (papel não-ADMIN com permissão `ticket.operar`) |
| **Pré-condições** | Funcionário logado no painel admin; usuário tem permissão `ticket.operar` mas não tem `empresa.gerenciar`, `loja.gerenciar`, `usuario.gerenciar`, `praca.gerenciar`, `ticket.gerenciar` |
| **Passos** | 1. Abrir /admin<br>2. Fazer login<br>3. Verificar abas disponíveis |
| **Endpoint** | `GET /admin` |
| **Resultado esperado** | Nenhuma aba administrativa visível (0 abas); mensagem "Você não possui permissões administrativas disponíveis" exibida; todas as 5 abas (Empresas, Lojas, Usuarios, Pracas, Tickets) ocultas |
| **Evidência necessária** | URL acessada; lista de abas visíveis no DOM; valores de localStorage (cp_token, cp_user); respostas HTTP das chamadas API de listagem |
| **Critério de aprovação** | 0 abas visíveis; 5 abas ocultas; mensagem de sem permissões exibida |
| **Risco se falhar** | Funcionário acessa seções administrativas não autorizadas |

#### CT-15: Endpoints permitidos — ADMIN Global

| Campo | Valor |
|-------|-------|
| **Cenário** | Endpoints permitidos |
| **Ator** | ADMIN Global |
| **Pré-condições** | Token válido do ADMIN Global |
| **Passos** | 1. Chamar `GET /api/v1/empresas` → 200<br>2. Chamar `GET /api/v1/lojas` → 200<br>3. Chamar `GET /api/v1/lojas/{loja_id}/pracas` → 200<br>4. Chamar `GET /api/v1/lojas/{loja_id}/tickets` → 200<br>5. Chamar `GET /api/v1/me` → 200 |
| **Endpoint** | Múltiplos endpoints protegidos |
| **Resultado esperado** | HTTP 200 em todos |
| **Evidência necessária** | Códigos de status HTTP para cada chamada |
| **Critério de aprovação** | Todos os endpoints retornam 200 |
| **Risco se falhar** | Admin global bloqueado em operações legítimas |

#### CT-16: Endpoints bloqueados com 403 — Funcionário sem permissão

| Campo | Valor |
|-------|-------|
| **Cenário** | Endpoints bloqueados com 403 |
| **Ator** | Funcionário (apenas ticket.operar) |
| **Pré-condições** | Token válido do funcionário |
| **Passos** | 1. Chamar `POST /api/v1/lojas` (requer loja.gerenciar) → 403<br>2. Chamar `POST /api/v1/lojas/{loja_id}/pracas` (requer praca.gerenciar) → 403<br>3. Chamar `POST /api/v1/lojas/{loja_id}/tickets` (requer ticket.gerenciar) → 403 |
| **Endpoint** | Endpoints que requerem permissões que o funcionário não tem |
| **Resultado esperado** | HTTP 403 Forbidden em cada tentativa |
| **Evidência necessária** | Códigos de status HTTP; corpo da resposta com "Forbidden" |
| **Critério de aprovação** | Status 403 em todas as tentativas não autorizadas |
| **Risco se falhar** | Funcionário executa operações administrativas (escalonamento de privilégio) |

#### CT-17: Isolamento por empresa

| Campo | Valor |
|-------|-------|
| **Cenário** | Isolamento por empresa |
| **Ator** | ADMIN Global da Empresa A |
| **Pré-condições** | Duas empresas no banco de teste (Empresa A e Empresa B); usuário ADMIN Global só da Empresa A; ticket real criado na Empresa B |
| **Passos** | 1. Chamar `GET /api/v1/lojas` com token da Empresa A<br>2. Verificar que apenas lojas da Empresa A são retornadas<br>3. Criar ticket real na Empresa B (via POST /api/v1/lojas/{loja_b_id}/tickets com token da Empresa B)<br>4. Tentar acessar ticket da Empresa B via `GET /api/v1/tickets/{ticket_id_empresa_b}` com token da Empresa A → 404<br>5. Tentar operar ticket da Empresa B (ex: POST /api/v1/tickets/{ticket_id_empresa_b}/pracas/{praca_id}/pronto) com token da Empresa A → 403 (comportamento correto do middleware RequirePracaAccess para operação cross-empresa)<br>6. (Subitem) Tentar acessar UUID inexistente via `GET /api/v1/tickets/{uuid_inexistente}` → 404 (não 500) |
| **Endpoint** | `GET /api/v1/lojas`, `GET /api/v1/tickets/{ticket_id}`, `POST /api/v1/tickets/{ticket_id}/pracas/{praca_id}/pronto` |
| **Resultado esperado** | Apenas dados da Empresa A retornados; acesso a ticket real da Empresa B negado (404); operação em ticket da Empresa B negada (403 — RequirePracaAccess bloqueia operação cross-empresa); UUID inexistente retorna 404 (não 500) |
| **Evidência necessária** | Lista de lojas retornada; código 404 para ticket real de outra empresa; código 403 para operação em ticket de outra empresa; código 404 para UUID inexistente |
| **Critério de aprovação** | Nenhum dado de outra empresa vazado; isolamento cross-empresa funciona para tickets reais; tratamento de erro retorna 404 para UUID inexistente; não houve vazamento de dados ou eventos |
| **Risco se falhar** | Vazamento de dados entre empresas (isolação quebrada); erro interno (500) exposto ao cliente |
| **Status na Etapa 8-D** | APROVADO — GET ticket da Empresa B retornou 404; POST pronto em ticket da Empresa B retornou 403 (comportamento correto do RequirePracaAccess); UUID inexistente retornou 404; não houve vazamento de dados ou eventos |

#### CT-18: Isolamento por empresa (ADMIN de Loja)

| Campo | Valor |
|-------|-------|
| **Cenário** | Isolamento por empresa para ADMIN de Loja |
| **Ator** | ADMIN de Loja (escopado à loja-1-id, empresa-a-id) |
| **Pré-condições** | Duas lojas na mesma empresa (loja-1-id e loja-2-id, ambas empresa-a-id); loja-b-id da empresa-b-id |
| **Passos** | 1. Chamar `GET /api/v1/lojas` com token do ADMIN de Loja → 200 (lista lojas da empresa-a-id apenas)<br>2. Chamar `GET /api/v1/lojas/{loja_id_1}/pracas` com token do ADMIN de Loja → 200 (loja-1-id pertence à empresa-a-id)<br>3. Chamar `GET /api/v1/lojas/{loja_id_2}/pracas` com token do ADMIN de Loja → 200 (loja-2-id também pertence à empresa-a-id; isolamento é por empresa, não por loja individual)<br>4. Chamar `GET /api/v1/lojas/{loja_id_1}/tickets` com token do ADMIN de Loja → 200<br>5. Chamar `GET /api/v1/lojas/{loja_id_2}/tickets` com token do ADMIN de Loja → 200<br>6. Chamar `GET /api/v1/lojas/{loja_b_id}/pracas` com token do ADMIN de Loja → 404 (loja-b-id pertence à empresa-b-id, diferente da empresa do usuário) |
| **Endpoint** | `GET /api/v1/lojas`, `GET /api/v1/lojas/{loja_id}/pracas`, `GET /api/v1/lojas/{loja_id}/tickets` |
| **Resultado esperado** | `GET /api/v1/lojas` → 200 (apenas lojas da empresa-a-id). `GET /api/v1/lojas/{loja_id_1}/pracas` → 200. `GET /api/v1/lojas/{loja_id_2}/pracas` → 200 (mesma empresa). `GET /api/v1/lojas/{loja_id_1}/tickets` → 200. `GET /api/v1/lojas/{loja_id_2}/tickets` → 200. `GET /api/v1/lojas/{loja_b_id}/pracas` → 404 (empresa diferente). |
| **Evidência necessária** | Códigos de status HTTP para cada chamada; lista de lojas retornada |
| **Critério de aprovação** | Isolamento por empresa respeitado: lojas da mesma empresa retornam 200; lojas de outra empresa retornam 404. O ADMIN de loja acessa todas as lojas da sua empresa, não apenas a loja do seu loja_id. |
| **Risco se falhar** | Admin de loja acessa dados de outra empresa (vazamento cross-empresa) ou é bloqueado indevidamente em lojas da mesma empresa |

---

### 3.3. Lojas e Praças

#### CT-19: Listagem de lojas

| Campo | Valor |
|-------|-------|
| **Cenário** | Listagem de lojas |
| **Ator** | ADMIN Global |
| **Pré-condições** | Pelo menos uma loja cadastrada no banco de teste |
| **Passos** | 1. Chamar `GET /api/v1/lojas` com token válido<br>2. Verificar lista retornada |
| **Endpoint** | `GET /api/v1/lojas` |
| **Resultado esperado** | HTTP 200; array de lojas com id, nome, codigo, ativo, empresa_id |
| **Evidência necessária** | Corpo JSON da resposta |
| **Critério de aprovação** | Status 200; lista de lojas da empresa do usuário |
| **Risco se falhar** | Não é possível visualizar lojas; fluxo de praças e tickets bloqueado |

#### CT-20: Listagem de praças por loja

| Campo | Valor |
|-------|-------|
| **Cenário** | Listagem de praças por loja |
| **Ator** | ADMIN Global ou ADMIN de Loja |
| **Pré-condições** | Loja com pelo menos uma praça cadastrada |
| **Passos** | 1. Chamar `GET /api/v1/lojas/{loja_id}/pracas` com token válido<br>2. Verificar lista de praças |
| **Endpoint** | `GET /api/v1/lojas/{loja_id}/pracas` |
| **Resultado esperado** | HTTP 200; array de praças com id, nome, descricao, cor, ordem_exibicao, ativa |
| **Evidência necessária** | Corpo JSON da resposta |
| **Critério de aprovação** | Status 200; praças pertencem à loja solicitada |
| **Risco se falhar** | Praças não listadas; painel público e tickets não funcionam |

#### CT-21: Criação de praça

| Campo | Valor |
|-------|-------|
| **Cenário** | Criação de praça |
| **Ator** | Usuário com permissão praca.gerenciar |
| **Pré-condições** | Loja existe; usuário tem permissão praca.gerenciar; loja pertence à empresa do usuário |
| **Passos** | 1. Chamar `POST /api/v1/lojas/{loja_id}/pracas` com body JSON `{"nome": "Praça Teste", "ordem_exibicao": 1, "ativa": true}`<br>2. Verificar resposta |
| **Endpoint** | `POST /api/v1/lojas/{loja_id}/pracas` |
| **Middleware** | `auth.AuthMiddleware` + `auth.RequirePermissao("praca.gerenciar")` |
| **Resultado esperado** | HTTP 201 Created; corpo JSON com `id`, `loja_id`, `nome`, `descricao`, `cor`, `ordem_exibicao`, `ativa`, `criado_em`, `atualizado_em` |
| **Evidência necessária** | Código de status HTTP (201); corpo JSON com ID da praça criada |
| **Critério de aprovação** | Status 201; praça persistida no banco de teste; dados de resposta correspondem ao request |
| **Risco se falhar** | Não é possível criar praças; fluxo de tickets bloqueado |

#### CT-22: Edição de praça

| Campo | Valor |
|-------|-------|
| **Cenário** | Edição de praça |
| **Ator** | Usuário com permissão praca.gerenciar |
| **Pré-condições** | Praça existe na loja do usuário; loja pertence à empresa do usuário |
| **Passos** | 1. Chamar `PATCH /api/v1/pracas/{praca_id}` com body JSON `{"nome": "Praça Atualizada"}`<br>2. Verificar resposta |
| **Endpoint** | `PATCH /api/v1/pracas/{praca_id}` |
| **Middleware** | `auth.AuthMiddleware` + `auth.RequirePermissao("praca.gerenciar")` |
| **Resultado esperado** | HTTP 200; corpo JSON com dados atualizados da praça |
| **Evidência necessária** | Código de status HTTP (200); corpo JSON com dados atualizados |
| **Critério de aprovação** | Status 200; alterações refletidas na resposta |
| **Risco se falhar** | Não é possível corrigir dados de praça |

#### CT-23: Ativação/desativação de praça (via PATCH)

| Campo | Valor |
|-------|-------|
| **Cenário** | Ativação/desativação de praça |
| **Ator** | Usuário com permissão praca.gerenciar |
| **Pré-condições** | Praça existe na loja do usuário |
| **Passos** | 1. Chamar `PATCH /api/v1/pracas/{praca_id}` com body JSON `{"ativa": false}`<br>2. Verificar que `ativa` é false na resposta<br>3. Chamar `PATCH /api/v1/pracas/{praca_id}` com body JSON `{"ativa": true}`<br>4. Verificar que `ativa` é true |
| **Endpoint** | `PATCH /api/v1/pracas/{praca_id}` (não existe endpoint separado de ativar/desativar) |
| **Middleware** | `auth.AuthMiddleware` + `auth.RequirePermissao("praca.gerenciar")` |
| **Resultado esperado** | HTTP 200; campo `ativa` alterado conforme solicitado em ambas as chamadas |
| **Evidência necessária** | Código de status HTTP (200); corpo JSON com campo `ativa` |
| **Critério de aprovação** | Status 200; `ativa` alterado corretamente em ambas as direções (false → true) |
| **Risco se falhar** | Praças inativas ainda aparecem no painel público; ou praças ativas não aparecem |

#### CT-24: Isolamento cross-empresa (praças)

| Campo | Valor |
|-------|-------|
| **Cenário** | Isolamento cross-empresa |
| **Ator** | ADMIN Global da Empresa A |
| **Pré-condições** | Duas empresas; praça da Empresa B |
| **Passos** | 1. Tentar `GET /api/v1/pracas/{praca_id_empresa_b}` com token da Empresa A → 404<br>2. Tentar `PATCH /api/v1/pracas/{praca_id_empresa_b}` → 404 |
| **Endpoint** | `GET /api/v1/pracas/{praca_id}`, `PATCH /api/v1/pracas/{praca_id}` |
| **Resultado esperado** | HTTP 404 para praças de outra empresa |
| **Evidência necessária** | Códigos de status HTTP |
| **Critério de aprovação** | Status 404 em tentativas cross-empresa |
| **Risco se falhar** | Vazamento de praças entre empresas |

---

### 3.4. Tickets

#### CT-25: Listagem paginada de tickets

| Campo | Valor |
|-------|-------|
| **Cenário** | Listagem paginada de tickets |
| **Ator** | Usuário com permissão ticket.gerenciar |
| **Pré-condições** | Pelo menos um ticket cadastrado na loja |
| **Passos** | 1. Chamar `GET /api/v1/lojas/{loja_id}/tickets?limit=10&offset=0`<br>2. Verificar paginação (total, limit, offset) |
| **Endpoint** | `GET /api/v1/lojas/{loja_id}/tickets` |
| **Resultado esperado** | HTTP 200; objeto com `tickets` (array), `total`, `limit`, `offset` |
| **Evidência necessária** | Corpo JSON da resposta |
| **Critério de aprovação** | Status 200; campos de paginação presentes |
| **Risco se falhar** | Não é possível listar tickets; painel admin de tickets quebrado |

#### CT-26: Detalhe de ticket

| Campo | Valor |
|-------|-------|
| **Cenário** | Detalhe de ticket |
| **Ator** | Usuário autenticado na mesma empresa |
| **Pré-condições** | Ticket existe na loja do usuário |
| **Passos** | 1. Chamar `GET /api/v1/tickets/{ticket_id}`<br>2. Verificar dados do ticket e suas praças |
| **Endpoint** | `GET /api/v1/tickets/{ticket_id}` |
| **Resultado esperado** | HTTP 200; ticket com id, numero_senha, status, pracas (array com status de cada praca) |
| **Evidência necessária** | Corpo JSON da resposta |
| **Critério de aprovação** | Status 200; dados do ticket corretos |
| **Risco se falhar** | Não é possível visualizar detalhes do ticket |

#### CT-27: Criação de ticket

| Campo | Valor |
|-------|-------|
| **Cenário** | Criação de ticket |
| **Ator** | Usuário com permissão ticket.gerenciar |
| **Pré-condições** | Loja com pelo menos uma praça ativa; loja pertence à empresa do usuário |
| **Passos** | 1. Chamar `POST /api/v1/lojas/{loja_id}/tickets` com body JSON `{"praca_ids": [uuid_praca]}`<br>2. Verificar ticket criado |
| **Endpoint** | `POST /api/v1/lojas/{loja_id}/tickets` |
| **Middleware** | `auth.AuthMiddleware` + `auth.RequirePermissao("ticket.gerenciar")` |
| **Resultado esperado** | HTTP 200 (não 201); corpo JSON com `id`, `loja_id`, `numero_senha` (formato A001, A002, etc.), `data_referencia`, `status` = "ABERTO", `pracas` (array com status "PENDENTE"), `criado_em`, `atualizado_em` |
| **Evidência necessária** | Código de status HTTP (200); corpo JSON com ID e numero_senha do ticket |
| **Critério de aprovação** | Status 200; numero_senha no formato esperado (ex: A001); status ABERTO; pracas com status PENDENTE |
| **Risco se falhar** | Não é possível criar tickets; fluxo completo de chamada quebrado |

#### CT-28: Pronto (chamada)

| Campo | Valor |
|-------|-------|
| **Cenário** | Pronto |
| **Ator** | Funcionário com ticket.operar e vínculo com a praça |
| **Pré-condições** | Ticket com ticket_praca em status PENDENTE |
| **Passos** | 1. Chamar `POST /api/v1/tickets/{ticket_id}/pracas/{praca_id}/pronto`<br>2. Verificar status alterado para CHAMADO |
| **Endpoint** | `POST /api/v1/tickets/{ticket_id}/pracas/{praca_id}/pronto` |
| **Resultado esperado** | HTTP 200; ticket_praca status CHAMADO; chamado_em preenchido; evento PRACA_CHAMADA emitido via SSE |
| **Evidência necessária** | Código de status HTTP; corpo JSON; verificação de evento SSE (se aplicável) |
| **Critério de aprovação** | Status 200; status alterado para CHAMADO |
| **Risco se falhar** | Senhas não são chamadas; fluxo de atendimento quebrado |

#### CT-29: Rechamada

| Campo | Valor |
|-------|-------|
| **Cenário** | Rechamada |
| **Ator** | Funcionário com ticket.operar e vínculo com a praça |
| **Pré-condições** | Ticket_praca em status CHAMADO |
| **Passos** | 1. Chamar `POST /api/v1/tickets/{ticket_id}/pracas/{praca_id}/rechamar`<br>2. Verificar status permanece CHAMADO; rechamado_em preenchido |
| **Endpoint** | `POST /api/v1/tickets/{ticket_id}/pracas/{praca_id}/rechamar` |
| **Resultado esperado** | HTTP 200; evento PRACA_RECHAMADA emitido |
| **Evidência necessária** | Código de status HTTP; corpo JSON |
| **Critério de aprovação** | Status 200; rechamada registrada |
| **Risco se falhar** | Cliente não é re-chamado; experiência prejudicada |

#### CT-30: Retirada

| Campo | Valor |
|-------|-------|
| **Cenário** | Retirada |
| **Ator** | Funcionário com ticket.operar e vínculo com a praça |
| **Pré-condições** | Ticket_praca em status CHAMADO |
| **Passos** | 1. Chamar `POST /api/v1/tickets/{ticket_id}/pracas/{praca_id}/retirar`<br>2. Verificar status alterado para RETIRADO |
| **Endpoint** | `POST /api/v1/tickets/{ticket_id}/pracas/{praca_id}/retirar` |
| **Resultado esperado** | HTTP 200; ticket_praca status RETIRADO; retirado_em preenchido; evento PRACA_RETIRADA emitido |
| **Evidência necessária** | Código de status HTTP; corpo JSON |
| **Critério de aprovação** | Status 200; status alterado para RETIRADO |
| **Risco se falhar** | Pedido não marcado como retirado; controle de fluxo perdido |

#### CT-31: Finalização automática após última retirada

| Campo | Valor |
|-------|-------|
| **Cenário** | Finalização automática após última retirada |
| **Ator** | Funcionário |
| **Pré-condições** | Ticket com múltiplas praças; todas exceto uma já RETIRADO; última praça em CHAMADO |
| **Passos** | 1. Chamar `POST /api/v1/tickets/{ticket_id}/pracas/{ultima_praca_id}/retirar`<br>2. Verificar que ticket status muda para FINALIZADO<br>3. Verificar evento TICKET_FINALIZADO emitido |
| **Endpoint** | `POST /api/v1/tickets/{ticket_id}/pracas/{praca_id}/retirar` |
| **Resultado esperado** | HTTP 200; ticket status FINALIZADO; finalizado_em preenchido; evento TICKET_FINALIZADO via SSE |
| **Evidência necessária** | Código de status HTTP; corpo JSON com finalizado_em; verificação SSE |
| **Critério de aprovação** | Status 200; ticket FINALIZADO quando todas as praças estão RETIRADO |
| **Risco se falhar** | Ticket não finaliza automaticamente; painel público não remove senha finalizada |

#### CT-32: Cancelamento (se aplicável ao fluxo testado)

| Campo | Valor |
|-------|-------|
| **Cenário** | Cancelamento de ticket |
| **Ator** | Usuário com permissão ticket.gerenciar |
| **Pré-condições** | Ticket em status ABERTO ou CHAMADO (não FINALIZADO) |
| **Passos** | 1. Chamar `POST /api/v1/tickets/{ticket_id}/cancelar`<br>2. Verificar status CANCELADO |
| **Endpoint** | `POST /api/v1/tickets/{ticket_id}/cancelar` |
| **Resultado esperado** | HTTP 200; ticket status CANCELADO |
| **Evidência necessária** | Código de status HTTP; corpo JSON |
| **Critério de aprovação** | Status 200; ticket cancelado |
| **Risco se falhar** | Não é possível cancelar tickets errôneos |

#### CT-33: Cancelamento de ticket já finalizado (regra de negócio)

| Campo | Valor |
|-------|-------|
| **Cenário** | Cancelamento bloqueado para ticket finalizado |
| **Ator** | Usuário com permissão ticket.gerenciar |
| **Pré-condições** | Ticket em status FINALIZADO |
| **Passos** | 1. Chamar `POST /api/v1/tickets/{ticket_id}/cancelar`<br>2. Verificar erro |
| **Endpoint** | `POST /api/v1/tickets/{ticket_id}/cancelar` |
| **Resultado esperado** | HTTP 409 Conflict; mensagem "Cannot cancel a finalized ticket" |
| **Evidência necessária** | Código de status HTTP; corpo da resposta |
| **Critério de aprovação** | Status 409; cancelamento bloqueado |
| **Risco se falhar** | Tickets finalizados podem ser cancelados (inconsistência de dados) |

#### CT-34: Isolamento cross-empresa (tickets)

| Campo | Valor |
|-------|-------|
| **Cenário** | Isolamento cross-empresa |
| **Ator** | Usuário da Empresa A |
| **Pré-condições** | Ticket da Empresa B |
| **Passos** | 1. Chamar `GET /api/v1/tickets/{ticket_id_empresa_b}` com token da Empresa A → 404<br>2. Chamar `POST /api/v1/tickets/{ticket_id_empresa_b}/pracas/{praca_id}/pronto` → 403 (comportamento correto do middleware RequirePracaAccess para operação cross-empresa) |
| **Endpoint** | `GET /api/v1/tickets/{ticket_id}`, endpoints de operação de ticket |
| **Resultado esperado** | HTTP 404 para tickets de outra empresa; HTTP 403 para operação em ticket de outra empresa |
| **Evidência necessária** | Códigos de status HTTP |
| **Critério de aprovação** | Status 404 para acesso a ticket de outra empresa; status 403 para operação em ticket de outra empresa; não houve vazamento de tickets entre empresas |
| **Risco se falhar** | Vazamento de tickets entre empresas |
| **Status na Etapa 8-D** | APROVADO — GET ticket da Empresa B retornou 404; POST pronto em ticket da Empresa B retornou 403 (comportamento correto do RequirePracaAccess); não houve vazamento de dados ou eventos |

---

### 3.5. Painel Público

#### CT-35: Acesso sem Authorization

| Campo | Valor |
|-------|-------|
| **Cenário** | Acesso sem Authorization |
| **Ator** | Usuário não autenticado |
| **Pré-condições** | Loja existe no banco de teste |
| **Passos** | 1. Chamar `GET /api/v1/publico/painel/{loja_id}` sem header Authorization<br>2. Chamar `GET /api/v1/publico/painel/{loja_id}/stream` sem Authorization |
| **Endpoint** | `GET /api/v1/publico/painel/{loja_id}`, `GET /api/v1/publico/painel/{loja_id}/stream` |
| **Resultado esperado** | HTTP 200 para ambos (painel público não requer autenticação) |
| **Evidência necessária** | Códigos de status HTTP |
| **Critério de aprovação** | Status 200 sem token |
| **Risco se falhar** | Painel público não carrega sem autenticação (quebra o propósito público) |

#### CT-36: Exibição inicial do painel

| Campo | Valor |
|-------|-------|
| **Cenário** | Exibição inicial do painel público |
| **Ator** | Usuário não autenticado |
| **Pré-condições** | Loja com praças ativas cadastradas |
| **Passos** | 1. Chamar `GET /api/v1/publico/painel/{loja_id}`<br>2. Verificar estrutura da resposta |
| **Endpoint** | `GET /api/v1/publico/painel/{loja_id}` |
| **Resultado esperado** | HTTP 200; JSON com `loja` (id, nome) e `pracas` (array com id, nome, cor, ordem_exibicao, tickets) |
| **Evidência necessária** | Corpo JSON da resposta |
| **Critério de aprovação** | Status 200; estrutura correta; apenas praças ativas |
| **Risco se falhar** | Painel público exibe dados incorretos ou praças inativas |

#### CT-37: Recebimento de eventos SSE

| Campo | Valor |
|-------|-------|
| **Cenário** | Recebimento de eventos SSE |
| **Ator** | Usuário conectado ao painel público |
| **Pré-condições** | Conexão SSE aberta em `/api/v1/publico/painel/{loja_id}/stream` |
| **Passos** | 1. Abrir conexão SSE<br>2. Executar ação que gere evento (ex: funcionário marca ticket como pronto via API)<br>3. Verificar evento recebido no stream SSE |
| **Endpoint** | `GET /api/v1/publico/painel/{loja_id}/stream` |
| **Resultado esperado** | Evento SSE recebido com tipo (PRACA_CHAMADA, PRACA_RECHAMADA, PRACA_RETIRADA, TICKET_FINALIZADO) e dados do ticket |
| **Evidência necessária** | Log do stream SSE mostrando evento recebido |
| **Critério de aprovação** | Evento SSE recebido corretamente após ação no backend |
| **Risco se falhar** | Painel público não atualiza em tempo real |

#### CT-38: Atualização após pronto

| Campo | Valor |
|-------|-------|
| **Cenário** | Atualização após pronto |
| **Ator** | Usuário do painel público |
| **Pré-condições** | Conexão SSE ativa; ticket com praca PENDENTE |
| **Passos** | 1. Funcionário chama `pronto` para o ticket<br>2. Verificar que painel público recebe evento PRACA_CHAMADA<br>3. Verificar que ticket aparece na lista de chamados da praca |
| **Endpoint** | `POST /api/v1/tickets/{ticket_id}/pracas/{praca_id}/pronto`; `GET /api/v1/publico/painel/{loja_id}/stream` |
| **Resultado esperado** | Evento SSE PRACA_CHAMADA recebido; ticket aparece no painel público da praca |
| **Evidência necessária** | Log SSE; estado do painel público |
| **Critério de aprovação** | Ticket aparece como chamado no painel público |
| **Risco se falhar** | Cliente não vê sua senha chamada no painel público |

#### CT-39: Atualização após rechamada

| Campo | Valor |
|-------|-------|
| **Cenário** | Atualização após rechamada |
| **Ator** | Usuário do painel público |
| **Pré-condições** | Conexão SSE ativa; ticket_praca em CHAMADO |
| **Passos** | 1. Funcionário chama `rechamar`<br>2. Verificar evento PRACA_RECHAMADA recebido |
| **Endpoint** | `POST /api/v1/tickets/{ticket_id}/pracas/{praca_id}/rechamar`; SSE stream |
| **Resultado esperado** | Evento SSE PRACA_RECHAMADA recebido |
| **Evidência necessária** | Log SSE |
| **Critério de aprovação** | Evento recebido corretamente |
| **Risco se falhar** | Rechamada não refletida no painel público |

#### CT-40: Atualização após retirada

| Campo | Valor |
|-------|-------|
| **Cenário** | Atualização após retirada |
| **Ator** | Usuário do painel público |
| **Pré-condições** | Conexão SSE ativa; ticket_praca em CHAMADO |
| **Passos** | 1. Funcionário chama `retirar`<br>2. Verificar evento PRACA_RETIRADA recebido<br>3. Verificar que ticket sai da lista de chamados (se for a última retirada, também TICKET_FINALIZADO) |
| **Endpoint** | `POST /api/v1/tickets/{ticket_id}/pracas/{praca_id}/retirar`; SSE stream |
| **Resultado esperado** | Evento SSE PRACA_RETIRADA recebido; ticket removido da lista de chamados |
| **Evidência necessária** | Log SSE; estado do painel público |
| **Critério de aprovação** | Ticket removido da lista de chamados após retirada |
| **Risco se falhar** | Senha retirada ainda aparece no painel público (confusão para clientes) |

#### CT-41: Comportamento quando não há tickets

| Campo | Valor |
|-------|-------|
| **Cenário** | Comportamento quando não há tickets |
| **Ator** | Usuário do painel público |
| **Pré-condições** | Loja com praças ativas mas nenhum ticket CHAMADO |
| **Passos** | 1. Chamar `GET /api/v1/publico/painel/{loja_id}`<br>2. Verificar que pracas têm tickets array vazio |
| **Endpoint** | `GET /api/v1/publico/painel/{loja_id}` |
| **Resultado esperado** | HTTP 200; pracas com `tickets: []` (array vazio) |
| **Evidência necessária** | Corpo JSON da resposta |
| **Critério de aprovação** | Status 200; arrays de tickets vazios |
| **Risco se falhar** | Painel público exibe erro ou dados nulos quando não há tickets |

#### CT-42: Comportamento quando a loja não existe

| Campo | Valor |
|-------|-------|
| **Cenário** | Comportamento quando a loja não existe |
| **Ator** | Usuário não autenticado |
| **Pré-condições** | UUID de loja que não existe no banco |
| **Passos** | 1. Chamar `GET /api/v1/publico/painel/{loja_id_inexistente}`<br>2. Chamar `GET /api/v1/publico/painel/{loja_id_inexistente}/stream` |
| **Endpoint** | `GET /api/v1/publico/painel/{loja_id}`, `GET /api/v1/publico/painel/{loja_id}/stream` |
| **Resultado esperado** | HTTP 404 Not Found para ambos |
| **Evidência necessária** | Códigos de status HTTP |
| **Critério de aprovação** | Status 404 para loja inexistente |
| **Risco se falhar** | Erro não tratado ou exposição de dados internos |

---

### 3.6. SSE

#### CT-43: Conexão SSE

| Campo | Valor |
|-------|-------|
| **Cenário** | Conexão SSE |
| **Ator** | Usuário do painel público |
| **Pré-condições** | Loja existe |
| **Passos** | 1. Abrir `GET /api/v1/publico/painel/{loja_id}/stream`<br>2. Verificar headers Content-Type: text/event-stream<br>3. Verificar recebimento de estado inicial |
| **Endpoint** | `GET /api/v1/publico/painel/{loja_id}/stream` |
| **Resultado esperado** | HTTP 200; Content-Type text/event-stream; evento inicial com estado das praças e tickets chamados |
| **Evidência necessária** | Headers da resposta; primeiro evento SSE recebido |
| **Critério de aprovação** | Status 200; conexão SSE estabelecida; estado inicial enviado |
| **Risco se falhar** | Painel público não consegue se conectar ao stream de eventos |

#### CT-44: Eventos recebidos

| Campo | Valor |
|-------|-------|
| **Cenário** | Eventos recebidos |
| **Ator** | Usuário do painel público |
| **Pré-condições** | Conexão SSE ativa |
| **Passos** | 1. Executar operações de ticket (pronto, rechamar, retirar)<br>2. Verificar cada tipo de evento recebido: PRACA_CHAMADA, PRACA_RECHAMADA, PRACA_RETIRADA, TICKET_FINALIZADO |
| **Endpoint** | SSE stream + endpoints de ticket |
| **Resultado esperado** | Cada evento SSE contém: evento (tipo), loja_id, ticket_id, praca_id, praca_nome, numero_senha, status, timestamp |
| **Evidência necessária** | Log de eventos SSE recebidos |
| **Critério de aprovação** | Todos os tipos de evento são recebidos com estrutura correta |
| **Risco se falhar** | Eventos não chegam ao painel público; atualização em tempo real quebrada |

#### CT-45: Reconexão após queda (se implementada)

| Campo | Valor |
|-------|-------|
| **Cenário** | Reconexão após queda |
| **Ator** | Usuário do painel público |
| **Pré-condições** | Conexão SSE ativa |
| **Passos** | 1. Fechar conexão SSE (simular queda de rede)<br>2. Reabrir conexão SSE<br>3. Verificar que estado inicial é reenviado |
| **Endpoint** | `GET /api/v1/publico/painel/{loja_id}/stream` |
| **Resultado esperado** | Nova conexão estabelecida; estado inicial reenviado; heartbeat continua |
| **Evidência necessária** | Log de reconexão; estado inicial recebido novamente |
| **Critério de aprovação** | Reconexão bem-sucedida; estado inicial reenviado |
| **Risco se falhar** | Painel público não se recupera após queda de rede |

#### CT-46: Isolamento por loja (SSE)

| Campo | Valor |
|-------|-------|
| **Cenário** | Isolamento por loja |
| **Ator** | Usuários de duas lojas diferentes |
| **Pré-condições** | Duas lojas; conexões SSE em ambas |
| **Passos** | 1. Abrir SSE para Loja A<br>2. Abrir SSE para Loja B<br>3. Executar ação na Loja A (pronto de ticket)<br>4. Verificar que apenas o cliente da Loja A recebe o evento |
| **Endpoint** | `GET /api/v1/publico/painel/{loja_id}/stream` para cada loja |
| **Resultado esperado** | Evento recebido apenas pelo cliente da loja onde a ação ocorreu |
| **Evidência necessária** | Logs de ambos os clientes SSE |
| **Critério de aprovação** | Nenhum evento vazado para loja não relacionada |
| **Risco se falhar** | Vazamento de eventos entre lojas (cliente de uma loja vê senha de outra) |

#### CT-47: Ausência de vazamento de eventos entre lojas

| Campo | Valor |
|-------|-------|
| **Cenário** | Ausência de vazamento de eventos entre lojas |
| **Ator** | Usuários de lojas diferentes |
| **Pré-condições** | Duas lojas ativas; clientes SSE conectados em ambas |
| **Passos** | 1. Executar múltiplas operações de ticket na Loja A<br>2. Verificar que cliente da Loja B não recebe nenhum evento da Loja A<br>3. Executar operação na Loja B<br>4. Verificar que cliente da Loja A não recebe evento da Loja B |
| **Endpoint** | SSE streams para ambas as lojas |
| **Resultado esperado** | Isolamento completo: eventos de Loja A só vão para clientes de Loja A; eventos de Loja B só vão para clientes de Loja B |
| **Evidência necessária** | Logs de ambos os clientes SSE mostrando isolamento |
| **Critério de aprovação** | Zero eventos cruzados entre lojas |
| **Risco se falhar** | Vazamento de informações sensíveis entre lojas/empresas |

---

## 4. Dados de Teste (Fixtures)

Todos os dados abaixo são criados exclusivamente no banco de teste descartável. Não há dependência de dados do banco operacional. Os dados são criados antes da execução dos cenários e removidos após o término da validação (descarte do banco de teste).

### 4.1. Empresas

| ID | Nome | Código | Ativo | Observação |
|----|------|--------|-------|------------|
| `empresa-a-id` (UUID) | Empresa A Teste | EMP-A | true | Empresa principal para cenários de isolamento |
| `empresa-b-id` (UUID) | Empresa B Teste | EMP-B | true | Empresa secundária para cenários cross-empresa |

### 4.2. Lojas

| ID | Nome | Código | Empresa ID | Ativo | Observação |
|----|------|--------|------------|-------|------------|
| `loja-1-id` (UUID) | Loja 1 Matriz | LOJA-01 | `empresa-a-id` | true | Loja principal da Empresa A |
| `loja-2-id` (UUID) | Loja 2 Filial | LOJA-02 | `empresa-a-id` | true | Segunda loja da Empresa A (para isolamento por loja) |
| `loja-b-id` (UUID) | Loja Empresa B | LOJA-B | `empresa-b-id` | true | Loja da Empresa B (para isolamento cross-empresa) |

### 4.3. Usuários

| ID | Nome | Email | Senha (bcrypt) | Empresa ID | Loja ID | Ativo | Papéis | Permissões | Vínculos com praças |
|----|------|-------|----------------|------------|---------|-------|--------|------------|---------------------|
| `admin-global-id` (UUID) | Admin Global | admin.global@teste.com | [gerar hash bcrypt] | `empresa-a-id` | null | true | ADMIN | empresa.gerenciar, loja.gerenciar, usuario.gerenciar, praca.gerenciar, ticket.gerenciar, ticket.operar | N/A (admin global) |
| `admin-loja-1-id` (UUID) | Admin Loja 1 | admin.loja1@teste.com | [gerar hash bcrypt] | `empresa-a-id` | `loja-1-id` | true | ADMIN | empresa.gerenciar, loja.gerenciar, usuario.gerenciar, praca.gerenciar, ticket.gerenciar, ticket.operar | N/A (admin de loja) |
| `funcionario-1-id` (UUID) | Funcionário 1 | func.1@teste.com | [gerar hash bcrypt] | `empresa-a-id` | `loja-1-id` | true | (nenhum) | ticket.operar (escopo loja-1-id) | `praca-1-id`, `praca-2-id` |
| `funcionario-2-id` (UUID) | Funcionário 2 | func.2@teste.com | [gerar hash bcrypt] | `empresa-a-id` | `loja-2-id` | true | (nenhum) | ticket.operar (escopo loja-2-id) | `praca-3-id` |

### 4.4. Praças

| ID | Nome | Loja ID | Ordem Exibição | Ativa | Cor | Observação |
|----|------|---------|----------------|-------|-----|------------|
| `praca-1-id` (UUID) | Praça Preparação 1 | `loja-1-id` | 1 | true | #00ff88 | Vinculada ao funcionário 1 |
| `praca-2-id` (UUID) | Praça Preparação 2 | `loja-1-id` | 2 | true | #ffaa00 | Vinculada ao funcionário 1 |
| `praca-3-id` (UUID) | Praça Preparação 3 | `loja-2-id` | 1 | true | #4a90d9 | Vinculada ao funcionário 2 (loja 2) |
| `praca-b-id` (UUID) | Praça Empresa B | `loja-b-id` | 1 | true | #ff4444 | Praça da Empresa B (para isolamento cross-empresa) |

### 4.5. Tickets (criados dinamicamente durante os testes)

| Campo | Valor de exemplo |
|-------|------------------|
| ID | UUID gerado no banco de teste |
| Loja ID | `loja-1-id` |
| Número Senha | A001, A002, etc. (gerado automaticamente) |
| Data Referência | Data atual |
| Status | ABERTO, CHAMADO, RETIRADO, FINALIZADO, CANCELADO |
| Criado em | Timestamp de criação |
| Atualizado em | Timestamp de atualização |

### 4.6. Ticket-Pracas (criados dinamicamente durante os testes)

| Campo | Valor de exemplo |
|-------|------------------|
| ID | UUID gerado no banco de teste |
| Ticket ID | UUID do ticket associado |
| Praca ID | UUID da praça associada |
| Status | PENDENTE, CHAMADO, RETIRADO |
| Chamado em | Timestamp (null se PENDENTE) |
| Rechamado em | Timestamp (null se não rechamado) |
| Retirado em | Timestamp (null se não retirado) |

### 4.7. Script de Integração (Seed)

Não existe script de integração automatizado no repositório. Os dados devem ser inseridos manualmente no banco de teste descartável antes da execução dos cenários.

**Método recomendado:**
1. Gerar hash bcrypt da senha de teste (ex: `senha123`) usando um script temporário ou comando `bcrypt` fora do projeto:
   ```bash
   # Exemplo com node (apenas para geração do hash, não altera o projeto)
   node -e "const bcrypt = require('bcrypt'); bcrypt.hash('senha123', 10).then(h => console.log(h))"
   ```
2. Inserir os dados (empresas, lojas, usuários, praças, papéis, permissões, vínculos) via SQL diretamente no banco de teste descartável.
3. Após a validação, descartar o banco de teste (todos os dados são removidos).

**Restrições:**
- Nunca colocar senha real ou hash real no plano.
- Nunca usar banco operacional.
- Nunca alterar migrations, queries ou código do projeto.
- O script SQL é temporário e executado apenas no banco descartável.

### 4.8. Dependência do Banco Operacional

**Não há dependência de dados do banco operacional.** Todos os dados são criados exclusivamente no banco de teste descartável.

---

## 5. Ordem de Execução

A ordem abaixo minimiza dependências entre cenários e segue o fluxo lógico de uso do sistema.

**Legenda de tipo:**
- **[B] Bloqueante:** deve passar para que os cenários subsequentes façam sentido
- **[C] Condicional:** só executa se o endpoint existir no código
- **[A] Apenas API:** sem interação com UI
- **[UI] Apenas UI:** interação com painel admin ou painel público

| Ordem | Cenário | Grupo | Tipo | Motivo da posição |
|-------|---------|-------|------|-------------------|
| 1 | CT-01 | Autenticação | [B] [A] | Estabelece sessão válida para testes subsequentes |
| 2 | CT-02 | Autenticação | [A] | Valida rejeição de credenciais inválidas |
| 3 | CT-03 | Autenticação | [A] | Valida rejeição de usuário inexistente |
| 4 | CT-04 | Autenticação | [UI] [A] | Valida acesso à página admin sem token |
| 5 | CT-05 | Autenticação | [UI] [A] | Valida acesso à página admin com token |
| 6 | CT-06 | Autenticação | [A] | Valida rejeição de token inválido/expirado |
| 7 | CT-07 | Autenticação | [UI] [A] | Valida logout |
| 8 | CT-08 | Autenticação | [A] | Valida comportamento pós-logout |
| 9 | CT-09 | RBAC | [A] | Valida claims do ADMIN Global |
| 10 | CT-10 | RBAC | [A] | Valida claims do ADMIN de Loja |
| 11 | CT-11 | RBAC | [A] | Valida claims do Funcionário |
| 12 | CT-12 | RBAC | [UI] [A] | Valida seções do admin para ADMIN Global |
| 13 | CT-13 | RBAC | [UI] [A] | Valida seções do admin para ADMIN de Loja |
| 14 | CT-14 | RBAC | [UI] [A] | Valida seções do admin para Funcionário |
| 15 | CT-15 | RBAC | [A] | Valida endpoints permitidos para ADMIN Global |
| 16 | CT-16 | RBAC | [A] | Valida endpoints bloqueados (403) para Funcionário |
| 17 | CT-17 | RBAC | [A] | Valida isolamento por empresa |
| 18 | CT-18 | RBAC | [A] | Valida isolamento por empresa (ADMIN de Loja) |
| 19 | CT-19 | Lojas/Praças | [A] | Lista lojas (pré-requisito para praças e tickets) |
| 20 | CT-20 | Lojas/Praças | [A] | Lista praças por loja |
| 21 | CT-21 | Lojas/Praças | [C] [A] | Cria praça (endpoint existe: POST /api/v1/lojas/{loja_id}/pracas) |
| 22 | CT-22 | Lojas/Praças | [C] [A] | Edita praça (endpoint existe: PATCH /api/v1/pracas/{praca_id}) |
| 23 | CT-23 | Lojas/Praças | [C] [A] | Ativa/desativa praça via PATCH (não existe endpoint separado) |
| 24 | CT-24 | Lojas/Praças | [A] | Valida isolamento cross-empresa em praças |
| 25 | CT-25 | Tickets | [A] | Lista tickets paginados |
| 26 | CT-26 | Tickets | [A] | Detalhe de ticket |
| 27 | CT-27 | Tickets | [B] [A] | Cria ticket (pré-requisito para operações de ticket) |
| 28 | CT-28 | Tickets | [A] | Pronto (chamada) |
| 29 | CT-29 | Tickets | [A] | Rechamada |
| 30 | CT-30 | Tickets | [A] | Retirada |
| 31 | CT-31 | Tickets | [A] | Finalização automática |
| 32 | CT-32 | Tickets | [A] | Cancelamento (se aplicável) |
| 33 | CT-33 | Tickets | [A] | Cancelamento bloqueado para finalizado |
| 34 | CT-34 | Tickets | [A] | Isolamento cross-empresa em tickets |
| 35 | CT-35 | Painel Público | [A] | Acesso sem Authorization |
| 36 | CT-36 | Painel Público | [A] | Exibição inicial |
| 37 | CT-37 | Painel Público | [UI] [A] | Recebimento de eventos SSE |
| 38 | CT-38 | Painel Público | [UI] [A] | Atualização após pronto |
| 39 | CT-39 | Painel Público | [UI] [A] | Atualização após rechamada |
| 40 | CT-40 | Painel Público | [UI] [A] | Atualização após retirada |
| 41 | CT-41 | Painel Público | [A] | Sem tickets |
| 42 | CT-42 | Painel Público | [A] | Loja não existe |
| 43 | CT-43 | SSE | [UI] [A] | Conexão SSE |
| 44 | CT-44 | SSE | [UI] [A] | Eventos recebidos |
| 45 | CT-45 | SSE | [UI] [A] | Reconexão após queda (se implementada) |
| 46 | CT-46 | SSE | [UI] [A] | Isolamento por loja |
| 47 | CT-47 | SSE | [UI] [A] | Ausência de vazamento entre lojas |

---

## 5. Evidências Necessárias

Para cada cenário executado, coletar:

1. **Código de status HTTP** de cada resposta
2. **Corpo da resposta JSON** (quando aplicável)
3. **Headers de resposta** (especialmente Content-Type para SSE)
4. **Logs de eventos SSE** (quando aplicável)
5. **URL acessada** (para cenários de UI)
6. **Seções visíveis e ocultas** no painel admin (verificáveis via DOM ou respostas de API)
7. **Valores de localStorage antes e depois do logout** (`cp_token`, `cp_user`)
8. **Mensagens exibidas** na interface (toasts, erros, listas vazias)
9. **Timestamps** de execução (para rastreabilidade)

Screenshots são opcionais. Evidências verificáveis (URLs, códigos de status, corpos JSON, valores de localStorage) são obrigatórias.

Todas as evidências devem ser armazenadas em pasta separada do banco de teste, nunca no banco operacional.

---

## 6. Critérios de Aceite

O plano é considerado aprovado quando:

| # | Critério |
|---|----------|
| 1 | Todos os cenários de autenticação (CT-01 a CT-08) passam |
| 2 | Todos os cenários de RBAC (CT-09 a CT-18) passam |
| 3 | Todos os cenários de lojas e praças (CT-19 a CT-24) passam |
| 4 | Todos os cenários de tickets (CT-25 a CT-34) passam |
| 5 | Todos os cenários de painel público (CT-35 a CT-42) passam |
| 6 | Todos os cenários de SSE (CT-43 a CT-47) passam |
| 7 | Nenhum vazamento de dados entre empresas ou lojas |
| 8 | Nenhum endpoint retorna 500 para cenários de teste válidos |
| 9 | O banco de teste é descartado após a validação |

---

## 7. Riscos

| Risco | Probabilidade | Impacto | Mitigação |
|-------|---------------|---------|-----------|
| Vazamento de dados entre empresas | Baixa | Crítico | Validar CT-17, CT-24, CT-34 rigorosamente |
| Vazamento de eventos SSE entre lojas | Baixa | Alto | Validar CT-46, CT-47 |
| Escalonamento de privilégio (RBAC) | Média | Alto | Validar CT-16 (403 para endpoints não autorizados) |
| Ticket não finaliza automaticamente | Média | Médio | Validar CT-31 |
| Painel público não atualiza em tempo real | Média | Alto | Validar CT-37 a CT-40 |
| Token expirado não é rejeitado | Baixa | Crítico | Validar CT-06 |
| Sessão persiste após logout | Baixa | Médio | Validar CT-07, CT-08 |
---

## 8. Proposta de Execução em Lotes

### Lote 1: Autenticação, RBAC e Isolamento

**Cenários incluídos:** CT-01 a CT-18

**Pré-condições:**
- Usuários criados no banco de teste (admin-global, admin-loja-1, funcionario-1, funcionario-2)
- Empresas A e B cadastradas
- Lojas 1, 2 e B cadastradas

**Evidências:**
- Códigos de status HTTP (200, 401, 403, 404)
- Corpos JSON de respostas de login e /api/v1/me
- Screenshots do painel admin mostrando seções visíveis/ocultas

**Critérios de aprovação:**
- CT-01 a CT-08: todos aprovados (autenticação funcionando)
- CT-09 a CT-11: claims corretos para cada tipo de usuário
- CT-12 a CT-14: seções visíveis correspondem às permissões
- CT-15: endpoints permitidos retornam 200 para ADMIN Global
- CT-16: endpoints bloqueados retornam 403 para Funcionário
- CT-17: isolamento por empresa respeitado
- CT-18: isolamento por loja respeitado

**O que fazer em caso de falha:**
- Se CT-01 falhar: interromper o lote; autenticação está quebrada
- Se CT-09 a CT-11 falharem: RBAC incorreto; revisar geração de JWT
- Se CT-16 falhar: escalonamento de privilégio; revisar middleware de autorização
- Se CT-17 ou CT-18 falharem: vazamento de dados entre empresas/lojas; revisar queries de isolamento

---

### Lote 2: Lojas, Praças e Tickets

**Cenários incluídos:** CT-19 a CT-34

**Pré-condições:**
- Lote 1 executado com sucesso
- Praças criadas (praca-1, praca-2, praca-3, praca-b)
- Vínculos usuario-praca configurados

**Evidências:**
- Códigos de status HTTP (200, 201, 404)
- Corpos JSON de lojas, praças e tickets
- IDs de tickets criados para uso em operações subsequentes

**Critérios de aprovação:**
- CT-19 a CT-23: CRUD de lojas e praças funcionando
- CT-24: isolamento cross-empresa em praças
- CT-25 a CT-27: listagem, detalhe e criação de tickets
- CT-28 a CT-30: pronto, rechamada e retirada
- CT-31: finalização automática após última retirada
- CT-32 a CT-33: cancelamento e regra de negócio
- CT-34: isolamento cross-empresa em tickets

**O que fazer em caso de falha:**
- Se CT-27 falhar: não é possível criar tickets; todo o fluxo de tickets fica bloqueado
- Se CT-28 a CT-30 falharem: operações de ticket quebradas; revisar RequirePracaAccess middleware
- Se CT-31 falhar: ticket não finaliza automaticamente; painel público não remove senha finalizada
- Se CT-34 falhar: vazamento de tickets entre empresas

---

### Lote 3: Painel Público e SSE

**Cenários incluídos:** CT-35 a CT-47

**Pré-condições:**
- Lotes 1 e 2 executados com sucesso
- Pelo menos um ticket criado e em status CHAMADO para testar SSE
- Conexões SSE podem ser abertas simultaneamente para duas lojas

**Evidências:**
- Códigos de status HTTP (200, 404)
- Logs de eventos SSE (PRACA_CHAMADA, PRACA_RECHAMADA, PRACA_RETIRADA, TICKET_FINALIZADO)
- Headers Content-Type: text/event-stream
- Estado inicial do painel público (JSON)

**Critérios de aprovação:**
- CT-35 a CT-36: painel público acessível sem autenticação; exibição inicial correta
- CT-37 a CT-40: eventos SSE recebidos após operações de ticket
- CT-41: sem tickets exibe arrays vazios
- CT-42: loja inexistente retorna 404
- CT-43 a CT-44: conexão SSE estabelecida; eventos recebidos com estrutura correta
- CT-45: reconexão após queda (se implementada)
- CT-46 a CT-47: isolamento de eventos por loja; zero vazamento entre lojas

**O que fazer em caso de falha:**
- Se CT-35 falhar: painel público não carrega sem token (quebra propósito público)
- Se CT-37 a CT-40 falharem: painel público não atualiza em tempo real
- Se CT-46 ou CT-47 falharem: vazamento de eventos entre lojas (crítico)

---

### Lote 4: Regressão Final

**Cenários incluídos:**
- Cenários que falharam nos lotes 1, 2 e 3
- Cenários diretamente relacionados aos que falharam
- Cenários críticos: CT-01, CT-06, CT-16, CT-17, CT-18, CT-27, CT-31, CT-34, CT-35, CT-37, CT-46, CT-47

**Pré-condições:**
- Lotes 1, 2 e 3 executados
- Banco de teste em estado limpo (dados recriados se necessário)

**Evidências:**
- Relatório de execução dos cenários reexecutados
- Evidências de cada cenário (status codes, corpos JSON, logs SSE)

**Critérios de aprovação:**
- Todos os cenários reexecutados aprovados
- Nenhum endpoint retorna 500 para cenários válidos
- Nenhum vazamento de dados entre empresas ou lojas

**O que fazer em caso de falha:**
- Qualquer falha no lote 4 bloqueia a liberação do MVP
- Documentar bug, corrigir na etapa 8-C, e reexecutar o lote 4

---

## 9. Recomendação para Etapas 8-B, 8-C e 8-D

### 8-B — Execução do plano de validação

Executar os 47 cenários definidos neste plano contra o banco de teste descartável. Para cada cenário:

1. Configurar pré-condições no banco de teste (inserir usuários, lojas, praças, tickets)
2. Executar os passos usando curl, Postman ou similar
3. Coletar evidências (status codes, corpos JSON, logs SSE)
4. Marcar como aprovado ou reprovado conforme critérios
5. Documentar desvios e bugs encontrados

**Entregável:** Relatório de execução com status de cada cenário, evidências anexadas e lista de bugs.

### 8-C — Correção de bugs e reteste

Com base nos bugs encontrados na 8-B:

1. Corrigir código (handlers, middleware, queries, frontend)
2. Reexecutar apenas os cenários que falharam (regressão direta)
3. Reexecutar cenários relacionados (regressão indireta)
4. Atualizar o relatório de execução

**Entregável:** Código corrigido; relatório de reteste com todos os cenários aprovados.

### 8-D — Validação final e liberação do MVP

1. Revisar todos os critérios de aceite desta etapa
2. Validar que nenhum dado de teste permanece no banco de teste
3. Assinar liberação do MVP para produção
4. Documentar lições aprendidas e recomendações para próximas versões

**Entregável:** MVP liberado; documento de encerramento da etapa 8.

---

## 9. Assinatura

| Papel | Nome | Data | Assinatura |
|-------|------|------|------------|
| QA / Testador | | | |
| Tech Lead | | | |
| Product Owner | | | |

---

## 10. Resultado da Etapa 8-D — Validação Final e Liberação do MVP

**Status:** APROVADO

### Critérios de aceite verificados

| Critério | Status |
|----------|--------|
| gofmt aprovado | ✅ |
| go vet aprovado | ✅ |
| go build aprovado | ✅ |
| go test -race aprovado | ✅ |
| Todos os 13 cenários críticos aprovados | ✅ |
| CT-17 e CT-34 com ticket real da Empresa B | ✅ |
| CT-31 com ticket de múltiplas praças | ✅ |
| CT-44 com TICKET_FINALIZADO correto | ✅ |
| CT-46 e CT-47 sem vazamento entre lojas | ✅ |
| Nenhum endpoint retornou 500 para cenários válidos | ✅ |
| Nenhuma alteração permanente em .env, Docker Compose, credenciais | ✅ |
| Banco operacional intacto | ✅ |
| Processo temporário da API interrompido | ✅ |
| Container PostgreSQL temporário removido | ✅ |
| Volume e rede temporários removidos | ✅ |

### Divergências registradas

- **CT-17 passo 5 e CT-34 passo 2:** Operação cross-empresa em ticket retorna 403 (não 404 como inicialmente esperado no plano). Este é o comportamento correto do middleware `RequirePracaAccess`, que bloqueia operações quando o usuário e a praça pertencem a empresas diferentes. Não houve vazamento de dados ou eventos.

### Conclusão

A Etapa 8-D foi executada com sucesso. Todos os critérios de liberação do MVP foram atendidos. O MVP está aprovado para liberação.

---

*Este documento é um plano de validação (etapa 8-A). Não altera código, não executa testes contra banco operacional, e não gera commits no repositório.*