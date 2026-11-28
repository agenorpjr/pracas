package auth

import (
	"context"
	"errors"

	"chamada-pracas/internal/querier"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/rs/zerolog/log"
)

var (
	ErrUsuarioInativo     = errors.New("usuario inativo")
	ErrPracaInativa       = errors.New("praca inativa")
	ErrLojaInativa        = errors.New("loja inativa")
	ErrEmpresaInativa     = errors.New("empresa inativa")
	ErrSemPermissaoOperar = errors.New("sem permissao ticket.operar no escopo necessario")
	ErrSemVinculoPraca    = errors.New("sem vinculo explicito com a praca")
	ErrEmpresaDiferente   = errors.New("usuario e praca pertencem a empresas diferentes")
	ErrLojaRestricao      = errors.New("usuario restrito a outra loja")
	ErrSemPermissaoPraca  = errors.New("sem permissao praca.gerenciar")
	ErrLojaForaEscopo     = errors.New("loja fora do escopo autorizado")
	ErrLojaNaoEncontrada  = errors.New("loja nao encontrada")
	ErrSemPermissaoTicket = errors.New("sem permissao ticket.gerenciar")
	ErrSemPermissaoLoja   = errors.New("sem permissao global loja.gerenciar")
	ErrSemPermissaoPainel = errors.New("sem permissao para visualizar o painel")
	// ErrSemPermissaoPlataforma indica que o usuário não é super-admin de
	// plataforma (cross-tenant), exigido para criar/listar empresas.
	ErrSemPermissaoPlataforma = errors.New("sem permissao de administrador da plataforma")
)

// Nome do papel administrativo definido pelo sistema (seed)
const papelAdminNome = "ADMIN"

// PracaAccessResult representa o resultado da verificação de acesso a uma praça
type PracaAccessResult struct {
	Allowed               bool
	Praca                 *querier.Praca
	Loja                  *querier.Loja
	Empresa               *querier.Empresa
	Usuario               *querier.Usuario
	IsAdminGlobal         bool   // true se é admin global na empresa (papel ADMIN, loja_id NULL)
	IsAdminLoja           bool   // true se é admin escopado na loja da praça (papel ADMIN, loja_id = loja da praça)
	HasTicketOperarGlobal bool   // true se tem ticket.operar global na empresa (não admin)
	HasTicketOperarLoja   bool   // true se tem ticket.operar na loja exata da praça (não admin)
	HasExplicitLink       bool   // true se tem vinculo em usuario_pracas
	Reason                string // motivo da decisão (para auditoria/logs)
}

// AuthorizationService centraliza a lógica de autorização operacional
type AuthorizationService struct {
	q querier.Querier
}

// NewAuthorizationService cria um novo serviço de autorização
func NewAuthorizationService(q querier.Querier) *AuthorizationService {
	return &AuthorizationService{q: q}
}

type permissionScopes struct {
	any    bool
	global bool
	lojas  map[uuid.UUID]struct{}
}

func collectPermissionScopes(rows []querier.GetUsuarioPapeisWithPermissoesRow, permission string, excludeAdmin bool) permissionScopes {
	scopes := permissionScopes{lojas: make(map[uuid.UUID]struct{})}
	for _, row := range rows {
		if row.PapelID == uuid.Nil || row.PermissaoChave != permission ||
			(excludeAdmin && row.PapelNome == papelAdminNome) {
			continue
		}
		scopes.any = true
		if row.LojaID.Valid {
			scopes.lojas[row.LojaID.Bytes] = struct{}{}
		} else {
			scopes.global = true
		}
	}
	return scopes
}

func (s permissionScopes) appliesTo(lojaID uuid.UUID) bool {
	if s.global {
		return true
	}
	_, ok := s.lojas[lojaID]
	return ok
}

// AuthorizePracaManagementLoja checks current praca.gerenciar grants for a loja.
// Activity is deliberately not part of this read check.
func (s *AuthorizationService) AuthorizePracaManagementLoja(ctx context.Context, usuarioID, lojaID uuid.UUID) (querier.Loja, error) {
	return s.AuthorizeLojaRead(ctx, usuarioID, lojaID, "praca.gerenciar")
}

// AuthorizeGlobalPermission requires a company-wide grant for operations that
// create resources without an existing store scope, such as creating a store.
func (s *AuthorizationService) AuthorizeGlobalPermission(ctx context.Context, usuarioID uuid.UUID, permission string) error {
	usuario, err := s.q.GetUsuario(ctx, usuarioID)
	if err != nil {
		return err
	}
	if !usuario.Ativo {
		return ErrUsuarioInativo
	}
	empresa, err := s.q.GetEmpresa(ctx, usuario.EmpresaID)
	if err != nil {
		return err
	}
	if !empresa.Ativo {
		return ErrEmpresaInativa
	}
	rows, err := s.q.GetUsuarioPapeisWithPermissoes(ctx, usuarioID)
	if err != nil {
		return err
	}
	if !collectPermissionScopes(rows, permission, false).global {
		return ErrSemPermissaoLoja
	}
	return nil
}

// AuthorizePlatformAdmin exige que o usuário seja super-admin de plataforma
// (cross-tenant). É o único perfil autorizado a criar/listar empresas e o
// admin de cada empresa. Não depende de papel por tenant.
func (s *AuthorizationService) AuthorizePlatformAdmin(ctx context.Context, usuarioID uuid.UUID) error {
	usuario, err := s.q.GetUsuario(ctx, usuarioID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrSemPermissaoPlataforma
		}
		return err
	}
	if !usuario.Ativo || !usuario.IsPlatformAdmin {
		return ErrSemPermissaoPlataforma
	}
	return nil
}

// CheckTicketManagementPermission rejects users without any current administrative ticket grant
// before a ticket ID is resolved, so this endpoint does not disclose whether arbitrary IDs exist.
func (s *AuthorizationService) CheckTicketManagementPermission(ctx context.Context, usuarioID uuid.UUID) error {
	usuario, err := s.q.GetUsuario(ctx, usuarioID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrSemPermissaoTicket
		}
		return err
	}
	if !usuario.Ativo {
		return ErrSemPermissaoTicket
	}
	rows, err := s.q.GetUsuarioPapeisWithPermissoes(ctx, usuarioID)
	if err != nil {
		return err
	}
	if !collectPermissionScopes(rows, "ticket.gerenciar", false).any {
		return ErrSemPermissaoTicket
	}
	return nil
}

// HasLojaManagementScope verifica se o usuário tem escopo de gestão sobre uma loja específica,
// usando papeisPermissoes já carregados (evita query adicional).
func (s *AuthorizationService) HasLojaManagementScope(papeisPermissoes []querier.GetUsuarioPapeisWithPermissoesRow, usuarioID, lojaID uuid.UUID) bool {
	usuario, err := s.q.GetUsuario(context.Background(), usuarioID)
	if err != nil || !usuario.Ativo {
		return false
	}

	isAdminGlobal := false
	hasLojaGerenciar := false
	hasTicketGerenciar := false

	for _, pp := range papeisPermissoes {
		if pp.PapelID == uuid.Nil {
			continue
		}

		if pp.PapelNome == papelAdminNome {
			if !pp.LojaID.Valid {
				isAdminGlobal = true
			} else if pp.LojaID.Bytes == lojaID {
				return true // admin escopado na loja exata
			}
			continue
		}

		if pp.PermissaoChave == "loja.gerenciar" {
			if !pp.LojaID.Valid {
				hasLojaGerenciar = true
			} else if pp.LojaID.Bytes == lojaID {
				hasLojaGerenciar = true
			}
		}
		if pp.PermissaoChave == "ticket.gerenciar" {
			if !pp.LojaID.Valid {
				hasTicketGerenciar = true
			} else if pp.LojaID.Bytes == lojaID {
				hasTicketGerenciar = true
			}
		}
	}

	// Admin global tem acesso a todas as lojas
	if isAdminGlobal {
		return true
	}

	// Verificar restrição de usuario.loja_id
	if usuario.LojaID.Valid && usuario.LojaID.Bytes != lojaID {
		return false
	}

	// Permissão específica para loja.gerenciar ou ticket.gerenciar
	return hasLojaGerenciar || hasTicketGerenciar
}

// AuthorizeLojaRead authorizes a read against current database grants and their loja scope.
// The caller may supply more than one permission when the resource is shared by read flows.
func (s *AuthorizationService) AuthorizeLojaRead(ctx context.Context, usuarioID, lojaID uuid.UUID, permissions ...string) (querier.Loja, error) {
	usuario, err := s.q.GetUsuario(ctx, usuarioID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return querier.Loja{}, ErrSemPermissaoPraca
		}
		return querier.Loja{}, err
	}
	if !usuario.Ativo {
		return querier.Loja{}, ErrSemPermissaoPraca
	}

	rows, err := s.q.GetUsuarioPapeisWithPermissoes(ctx, usuarioID)
	if err != nil {
		return querier.Loja{}, err
	}
	permission := permissionScopes{lojas: make(map[uuid.UUID]struct{})}
	for _, key := range permissions {
		current := collectPermissionScopes(rows, key, false)
		permission.any = permission.any || current.any
		permission.global = permission.global || current.global
		for id := range current.lojas {
			permission.lojas[id] = struct{}{}
		}
	}
	if !permission.any {
		if len(permissions) == 1 && permissions[0] == "ticket.gerenciar" {
			return querier.Loja{}, ErrSemPermissaoTicket
		}
		return querier.Loja{}, ErrSemPermissaoPraca
	}

	loja, err := s.q.GetLoja(ctx, lojaID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return querier.Loja{}, ErrLojaNaoEncontrada
		}
		return querier.Loja{}, err
	}
	if loja.EmpresaID != usuario.EmpresaID ||
		(usuario.LojaID.Valid && usuario.LojaID.Bytes != lojaID) ||
		!permission.appliesTo(lojaID) {
		return querier.Loja{}, ErrLojaForaEscopo
	}
	return loja, nil
}

// AuthorizePainelRead allows a store-scoped viewer, a store operator, or a
// store manager to read the board. The viewer grant remains read-only; callers
// with operation or management grants keep the board link used by their flow.
func (s *AuthorizationService) AuthorizePainelRead(ctx context.Context, usuarioID, lojaID uuid.UUID) (querier.Loja, error) {
	loja, err := s.AuthorizeLojaRead(ctx, usuarioID, lojaID,
		"painel.visualizar", "ticket.operar", "ticket.gerenciar", "loja.gerenciar")
	if err != nil {
		if errors.Is(err, ErrSemPermissaoPraca) {
			return querier.Loja{}, ErrSemPermissaoPainel
		}
		return querier.Loja{}, err
	}
	if !loja.Ativo {
		return querier.Loja{}, ErrLojaInativa
	}
	empresa, err := s.q.GetEmpresa(ctx, loja.EmpresaID)
	if err != nil {
		return querier.Loja{}, err
	}
	if !empresa.Ativo {
		return querier.Loja{}, ErrEmpresaInativa
	}
	return loja, nil
}

// explicitLinkChecker resolve, sob demanda, se o usuário tem vínculo em
// usuario_pracas com a praça avaliada. É lazy para preservar o custo de query
// do fluxo original (só consulta quando a política chega nessa etapa).
type explicitLinkChecker func(ctx context.Context) (bool, error)

// PracaAccessBatch carrega uma única vez usuário e permissões para avaliar
// várias praças, eliminando o N+1 de ListMinhasPracasOperacionais (5.8).
// Lojas e empresas são carregadas sob demanda e memorizadas por ID.
type PracaAccessBatch struct {
	q        querier.Querier
	usuario  querier.Usuario
	papeis   []querier.GetUsuarioPapeisWithPermissoesRow
	lojas    map[uuid.UUID]querier.Loja
	empresas map[uuid.UUID]querier.Empresa
}

// LoadPracaAccessBatch carrega usuário e permissões uma única vez.
func (s *AuthorizationService) LoadPracaAccessBatch(ctx context.Context, usuarioID uuid.UUID) (*PracaAccessBatch, error) {
	usuario, err := s.q.GetUsuario(ctx, usuarioID)
	if err != nil {
		return nil, err
	}
	if !usuario.Ativo {
		return nil, ErrUsuarioInativo
	}
	papeis, err := s.q.GetUsuarioPapeisWithPermissoes(ctx, usuarioID)
	if err != nil {
		return nil, err
	}
	return &PracaAccessBatch{
		q:        s.q,
		usuario:  usuario,
		papeis:   papeis,
		lojas:    make(map[uuid.UUID]querier.Loja),
		empresas: make(map[uuid.UUID]querier.Empresa),
	}, nil
}

// Evaluate aplica a política de operação a uma praça usando os dados já
// carregados. A ordem das verificações é a mesma de CanOperarPraca.
func (b *PracaAccessBatch) Evaluate(ctx context.Context, praca querier.Praca, link explicitLinkChecker) (*PracaAccessResult, error) {
	result := &PracaAccessResult{Allowed: false, Praca: &praca, Usuario: &b.usuario}

	if !praca.Ativa {
		result.Reason = "praca inativa"
		return result, ErrPracaInativa
	}

	loja, ok := b.lojas[praca.LojaID]
	if !ok {
		loaded, err := b.q.GetLoja(ctx, praca.LojaID)
		if err != nil {
			log.Debug().Err(err).Str("loja_id", praca.LojaID.String()).Msg("Loja nao encontrada")
			result.Reason = "loja nao encontrada"
			return result, err
		}
		b.lojas[praca.LojaID] = loaded
		loja = loaded
	}
	if !loja.Ativo {
		result.Reason = "loja inativa"
		return result, ErrLojaInativa
	}
	result.Loja = &loja

	empresa, ok := b.empresas[loja.EmpresaID]
	if !ok {
		row, err := b.q.GetEmpresa(ctx, loja.EmpresaID)
		if err != nil {
			log.Debug().Err(err).Str("empresa_id", loja.EmpresaID.String()).Msg("Empresa nao encontrada")
			result.Reason = "empresa nao encontrada"
			return result, err
		}
		empresa = querier.Empresa{
			ID:           row.ID,
			Nome:         row.Nome,
			Cnpj:         row.Cnpj,
			Codigo:       row.Codigo,
			Ativo:        row.Ativo,
			CriadoEm:     row.CriadoEm,
			AtualizadoEm: row.AtualizadoEm,
		}
		b.empresas[loja.EmpresaID] = empresa
	}
	if !empresa.Ativo {
		result.Reason = "empresa inativa"
		return result, ErrEmpresaInativa
	}
	result.Empresa = &empresa

	if b.usuario.EmpresaID != empresa.ID {
		result.Reason = "usuario e praca de empresas diferentes"
		return result, ErrEmpresaDiferente
	}

	if b.usuario.LojaID.Valid && b.usuario.LojaID.Bytes != loja.ID {
		result.Reason = "usuario restrito a outra loja"
		return result, ErrLojaRestricao
	}

	isAdminGlobal := false
	isAdminLoja := false
	hasTicketOperarGlobal := false
	hasTicketOperarLoja := false

	for _, pp := range b.papeis {
		if pp.PapelID == uuid.Nil {
			continue
		}

		if pp.PapelNome == papelAdminNome {
			if !pp.LojaID.Valid {
				isAdminGlobal = true
			} else if pp.LojaID.Bytes == loja.ID {
				isAdminLoja = true
			}
			continue
		}
		if pp.PermissaoChave == "ticket.operar" {
			if !pp.LojaID.Valid {
				hasTicketOperarGlobal = true
			} else if pp.LojaID.Bytes == loja.ID {
				hasTicketOperarLoja = true
			}
		}
	}

	result.IsAdminGlobal = isAdminGlobal
	result.IsAdminLoja = isAdminLoja
	result.HasTicketOperarGlobal = hasTicketOperarGlobal
	result.HasTicketOperarLoja = hasTicketOperarLoja

	if isAdminGlobal {
		result.Allowed = true
		result.Reason = "admin global na empresa (papel ADMIN)"
		return result, nil
	}

	if isAdminLoja {
		result.Allowed = true
		result.Reason = "admin de loja no escopo administrativo (papel ADMIN)"
		return result, nil
	}

	if !hasTicketOperarGlobal && !hasTicketOperarLoja {
		result.Reason = "funcionario sem ticket.operar no escopo alvo (empresa ou loja da praca)"
		return result, ErrSemPermissaoOperar
	}

	hasExplicitLink, err := link(ctx)
	if err != nil {
		log.Error().Err(err).Msg("Erro ao verificar vinculo usuario-praca")
		result.Reason = "erro ao verificar vinculo"
		return result, err
	}

	result.HasExplicitLink = hasExplicitLink

	if !hasExplicitLink {
		result.Reason = "funcionario sem vinculo explicito na praca"
		return result, ErrSemVinculoPraca
	}

	result.Allowed = true
	result.Reason = "funcionario com ticket.operar no escopo alvo e vinculo explicito"
	return result, nil
}

// CanOperarPraca verifica se o usuário pode operar (chamar/rechamar/retirar) na praça especificada
func (s *AuthorizationService) CanOperarPraca(ctx context.Context, usuarioID, pracaID uuid.UUID) (*PracaAccessResult, error) {
	result := &PracaAccessResult{Allowed: false}

	// 1. Buscar usuário e validar ativo
	batch, err := s.LoadPracaAccessBatch(ctx, usuarioID)
	if err != nil {
		if errors.Is(err, ErrUsuarioInativo) {
			result.Reason = "usuario inativo"
		} else {
			log.Debug().Err(err).Str("usuario_id", usuarioID.String()).Msg("Usuario nao encontrado")
			result.Reason = "usuario nao encontrado"
		}
		return result, err
	}

	// 2. Buscar praça e validar ativa
	praca, err := s.q.GetPraca(ctx, pracaID)
	if err != nil {
		log.Debug().Err(err).Str("praca_id", pracaID.String()).Msg("Praca nao encontrada")
		result.Reason = "praca nao encontrada"
		return result, err
	}

	// 3. Avaliar a política; o vínculo explícito é consultado só quando necessário.
	return batch.Evaluate(ctx, praca, func(ctx context.Context) (bool, error) {
		return s.q.CheckUsuarioPraca(ctx, querier.CheckUsuarioPracaParams{
			UsuarioID: usuarioID,
			PracaID:   pracaID,
		})
	})
}

// CanListPracasInLoja verifica quais praças o usuário pode acessar em uma loja
func (s *AuthorizationService) CanListPracasInLoja(ctx context.Context, usuarioID, lojaID uuid.UUID) ([]querier.Praca, error) {
	usuario, err := s.q.GetUsuario(ctx, usuarioID)
	if err != nil {
		return nil, err
	}
	if !usuario.Ativo {
		return nil, ErrUsuarioInativo
	}

	loja, err := s.q.GetLoja(ctx, lojaID)
	if err != nil {
		return nil, err
	}
	if !loja.Ativo {
		return nil, ErrLojaInativa
	}

	if usuario.EmpresaID != loja.EmpresaID {
		return nil, ErrEmpresaDiferente
	}

	if usuario.LojaID.Valid && usuario.LojaID.Bytes != lojaID {
		return []querier.Praca{}, nil
	}

	papeisPermissoes, err := s.q.GetUsuarioPapeisWithPermissoes(ctx, usuarioID)
	if err != nil {
		return nil, err
	}

	isAdminGlobal := false
	isAdminLoja := false

	for _, pp := range papeisPermissoes {
		if pp.PapelID == uuid.Nil {
			continue
		}

		isAdmin := pp.PapelNome == papelAdminNome

		if isAdmin {
			if !pp.LojaID.Valid {
				isAdminGlobal = true
			} else if pp.LojaID.Bytes == lojaID {
				isAdminLoja = true
			}
			continue
		}

	}
	ticketOperarScopes := collectPermissionScopes(papeisPermissoes, "ticket.operar", true)
	hasTicketOperarGlobal := ticketOperarScopes.global
	_, hasTicketOperarLoja := ticketOperarScopes.lojas[lojaID]

	// Admin global: todas as praças ativas da loja
	if isAdminGlobal {
		return s.q.ListPracasByLoja(ctx, querier.ListPracasByLojaParams{
			LojaID: lojaID,
			Limit:  100,
			Offset: 0,
		})
	}

	// Admin de loja: todas as praças ativas da loja
	if isAdminLoja {
		return s.q.ListPracasByLoja(ctx, querier.ListPracasByLojaParams{
			LojaID: lojaID,
			Limit:  100,
			Offset: 0,
		})
	}

	// Funcionário: precisa de ticket.operar no escopo alvo E vínculo explícito
	hasTicketOperarValida := hasTicketOperarGlobal || hasTicketOperarLoja

	if !hasTicketOperarValida {
		return []querier.Praca{}, nil
	}

	// Retorna apenas as praças vinculadas ao usuário DENTRO da loja alvo.
	pracas, err := s.q.ListPracasByUsuario(ctx, usuarioID)
	if err != nil {
		return nil, err
	}
	filtradas := make([]querier.Praca, 0, len(pracas))
	for _, p := range pracas {
		if p.LojaID == lojaID {
			filtradas = append(filtradas, p)
		}
	}
	return filtradas, nil
}

// CanListLojas verifica quais lojas o usuário pode acessar.
// Otimizado: uma única query ListLojas + ListPracasByUsuario, filtragem em memória.
func (s *AuthorizationService) CanListLojas(ctx context.Context, usuarioID uuid.UUID) ([]querier.Loja, error) {
	usuario, err := s.q.GetUsuario(ctx, usuarioID)
	if err != nil {
		return nil, err
	}
	if !usuario.Ativo {
		return nil, ErrUsuarioInativo
	}

	papeisPermissoes, err := s.q.GetUsuarioPapeisWithPermissoes(ctx, usuarioID)
	if err != nil {
		return nil, err
	}

	// Classificar permissões em uma única passagem
	isAdminGlobal := false
	adminLojaIDs := make(map[uuid.UUID]struct{})
	hasTicketOperarGlobal := false
	ticketOperarLojaIDs := make(map[uuid.UUID]struct{})

	for _, pp := range papeisPermissoes {
		if pp.PapelID == uuid.Nil {
			continue
		}
		if pp.PapelNome == papelAdminNome {
			if !pp.LojaID.Valid {
				isAdminGlobal = true
			} else {
				adminLojaIDs[pp.LojaID.Bytes] = struct{}{}
			}
			continue
		}
		if pp.PermissaoChave == "ticket.operar" {
			if !pp.LojaID.Valid {
				hasTicketOperarGlobal = true
			} else {
				ticketOperarLojaIDs[pp.LojaID.Bytes] = struct{}{}
			}
		}
	}

	// Buscar todas as lojas da empresa e praças vinculadas do usuário em 2 queries
	todasLojas, err := s.q.ListLojas(ctx, querier.ListLojasParams{
		EmpresaID: usuario.EmpresaID,
		Limit:     100,
		Offset:    0,
	})
	if err != nil {
		return nil, err
	}

	// Admin global: todas as lojas ativas da empresa
	if isAdminGlobal {
		result := make([]querier.Loja, 0, len(todasLojas))
		for _, l := range todasLojas {
			if l.Ativo {
				result = append(result, l)
			}
		}
		return result, nil
	}

	// Buscar praças vinculadas uma vez (reutilizada por todos os caminhos)
	pracasVinculadas, err := s.q.ListPracasByUsuario(ctx, usuarioID)
	if err != nil {
		return nil, err
	}

	// Construir set de lojas com pelo menos uma praça ativa vinculada
	lojasComPracaAtiva := make(map[uuid.UUID]struct{})
	for _, p := range pracasVinculadas {
		if p.Ativa {
			lojasComPracaAtiva[p.LojaID] = struct{}{}
		}
	}

	// Admin de loja: apenas lojas onde tem papel ADMIN escopado
	if len(adminLojaIDs) > 0 {
		result := make([]querier.Loja, 0)
		for _, l := range todasLojas {
			if _, ok := adminLojaIDs[l.ID]; ok && l.Ativo {
				result = append(result, l)
			}
		}
		return result, nil
	}

	// Funcionário: lojas com ticket.operar no escopo E praça vinculada ativa
	result := make([]querier.Loja, 0)

	if hasTicketOperarGlobal {
		for _, l := range todasLojas {
			if l.Ativo {
				if _, ok := lojasComPracaAtiva[l.ID]; ok {
					result = append(result, l)
				}
			}
		}
		return result, nil
	}

	for lojaID := range ticketOperarLojaIDs {
		for _, l := range todasLojas {
			if l.ID == lojaID && l.Ativo {
				if _, ok := lojasComPracaAtiva[l.ID]; ok {
					result = append(result, l)
				}
				break
			}
		}
	}

	return result, nil
}
