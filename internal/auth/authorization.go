package auth

import (
	"context"
	"errors"

	"chamada-pracas/internal/querier"

	"github.com/google/uuid"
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

// CanOperarPraca verifica se o usuário pode operar (chamar/rechamar/retirar) na praça especificada
func (s *AuthorizationService) CanOperarPraca(ctx context.Context, usuarioID, pracaID uuid.UUID) (*PracaAccessResult, error) {
	result := &PracaAccessResult{Allowed: false}

	// 1. Buscar usuário e validar ativo
	usuario, err := s.q.GetUsuario(ctx, usuarioID)
	if err != nil {
		log.Debug().Err(err).Str("usuario_id", usuarioID.String()).Msg("Usuario nao encontrado")
		result.Reason = "usuario nao encontrado"
		return result, err
	}
	if !usuario.Ativo {
		result.Reason = "usuario inativo"
		return result, ErrUsuarioInativo
	}
	result.Usuario = &usuario

	// 2. Buscar praça e validar ativa
	praca, err := s.q.GetPraca(ctx, pracaID)
	if err != nil {
		log.Debug().Err(err).Str("praca_id", pracaID.String()).Msg("Praca nao encontrada")
		result.Reason = "praca nao encontrada"
		return result, err
	}
	if !praca.Ativa {
		result.Reason = "praca inativa"
		return result, ErrPracaInativa
	}
	result.Praca = &praca

	// 3. Buscar loja da praça e validar ativa
	loja, err := s.q.GetLoja(ctx, praca.LojaID)
	if err != nil {
		log.Debug().Err(err).Str("loja_id", praca.LojaID.String()).Msg("Loja nao encontrada")
		result.Reason = "loja nao encontrada"
		return result, err
	}
	if !loja.Ativo {
		result.Reason = "loja inativa"
		return result, ErrLojaInativa
	}
	result.Loja = &loja

	// 4. Buscar empresa da loja e validar ativa
	empresa, err := s.q.GetEmpresa(ctx, loja.EmpresaID)
	if err != nil {
		log.Debug().Err(err).Str("empresa_id", loja.EmpresaID.String()).Msg("Empresa nao encontrada")
		result.Reason = "empresa nao encontrada"
		return result, err
	}
	if !empresa.Ativo {
		result.Reason = "empresa inativa"
		return result, ErrEmpresaInativa
	}
	result.Empresa = &empresa

	// 5. Verificar se usuário pertence à mesma empresa (regra fundamental)
	if usuario.EmpresaID != empresa.ID {
		result.Reason = "usuario e praca de empresas diferentes"
		return result, ErrEmpresaDiferente
	}

	// 6. Verificar restrição de usuarios.loja_id (se definido, restringe àquela loja)
	if usuario.LojaID.Valid && usuario.LojaID.Bytes != loja.ID {
		result.Reason = "usuario restrito a outra loja"
		return result, ErrLojaRestricao
	}

	// 7. Buscar papéis e permissões do usuário (com escopo de loja)
	papeisPermissoes, err := s.q.GetUsuarioPapeisWithPermissoes(ctx, usuarioID)
	if err != nil {
		log.Error().Err(err).Str("usuario_id", usuarioID.String()).Msg("Erro ao buscar papéis/permissões")
		result.Reason = "erro ao buscar permissoes"
		return result, err
	}

	// 8. Classificar papéis: ADMIN (pelo nome) vs funcionário (ticket.operar)
	isAdminGlobal := false
	isAdminLoja := false
	hasTicketOperarGlobal := false
	hasTicketOperarLoja := false

	for _, pp := range papeisPermissoes {
		if pp.PapelID == uuid.Nil {
			continue
		}

		isAdmin := pp.PapelNome == papelAdminNome

		if isAdmin {
			if !pp.LojaID.Valid {
				isAdminGlobal = true
			} else if pp.LojaID.Bytes == loja.ID {
				isAdminLoja = true
			}
			// ADMIN escopado em outra loja não concede acesso a esta praça
			continue
		}

		// Não-ADMIN: verificar ticket.operar
		if pp.PermissaoChave == "ticket.operar" {
			if !pp.LojaID.Valid {
				hasTicketOperarGlobal = true
			} else if pp.LojaID.Bytes == loja.ID {
				hasTicketOperarLoja = true
			}
			// ticket.operar escopado em outra loja não concede acesso a esta praça
		}
	}

	result.IsAdminGlobal = isAdminGlobal
	result.IsAdminLoja = isAdminLoja
	result.HasTicketOperarGlobal = hasTicketOperarGlobal
	result.HasTicketOperarLoja = hasTicketOperarLoja

	// 9. Aplicar política de autorização

	// Admin global: acesso a todas as praças da empresa
	if isAdminGlobal {
		result.Allowed = true
		result.Reason = "admin global na empresa (papel ADMIN)"
		return result, nil
	}

	// Admin de loja: acesso a todas as praças da loja (dentro do escopo administrativo)
	if isAdminLoja {
		result.Allowed = true
		result.Reason = "admin de loja no escopo administrativo (papel ADMIN)"
		return result, nil
	}

	// Funcionário (não-ADMIN): precisa de TODAS as condições:
	// - ticket.operar concedida globalmente na empresa OU na loja exata da praça
	// - vínculo explícito usuario_pracas para a praça
	hasTicketOperarValida := hasTicketOperarGlobal || hasTicketOperarLoja

	if !hasTicketOperarValida {
		result.Reason = "funcionario sem ticket.operar no escopo alvo (empresa ou loja da praca)"
		return result, ErrSemPermissaoOperar
	}

	// Verificar vínculo explícito
	hasExplicitLink, err := s.q.CheckUsuarioPraca(ctx, querier.CheckUsuarioPracaParams{
		UsuarioID: usuarioID,
		PracaID:   pracaID,
	})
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

	// Todas as condições satisfeitas
	result.Allowed = true
	result.Reason = "funcionario com ticket.operar no escopo alvo e vinculo explicito"
	return result, nil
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
	hasTicketOperarGlobal := false
	hasTicketOperarLoja := false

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

		if pp.PermissaoChave == "ticket.operar" {
			if !pp.LojaID.Valid {
				hasTicketOperarGlobal = true
			} else if pp.LojaID.Bytes == lojaID {
				hasTicketOperarLoja = true
			}
		}
	}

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

// CanListLojas verifica quais lojas o usuário pode acessar
// Para funcionário, retorna apenas lojas com ao menos uma praça ativa
// que ele efetivamente pode operar (ticket.operar no escopo + vínculo).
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

	isAdminGlobal := false
	adminLojaIDs := make(map[uuid.UUID]bool)
	hasTicketOperarGlobal := false
	ticketOperarLojaIDs := make(map[uuid.UUID]bool)

	for _, pp := range papeisPermissoes {
		if pp.PapelID == uuid.Nil {
			continue
		}

		isAdmin := pp.PapelNome == papelAdminNome

		if isAdmin {
			if !pp.LojaID.Valid {
				isAdminGlobal = true
			} else {
				adminLojaIDs[pp.LojaID.Bytes] = true
			}
			continue
		}

		if pp.PermissaoChave == "ticket.operar" {
			if !pp.LojaID.Valid {
				hasTicketOperarGlobal = true
			} else {
				ticketOperarLojaIDs[pp.LojaID.Bytes] = true
			}
		}
	}

	// Admin global: todas as lojas ativas da empresa
	if isAdminGlobal {
		return s.q.ListLojas(ctx, querier.ListLojasParams{
			EmpresaID: usuario.EmpresaID,
			Limit:     100,
			Offset:    0,
		})
	}

	// Admin de loja: apenas lojas onde tem papel ADMIN escopado
	if len(adminLojaIDs) > 0 {
		var lojas []querier.Loja
		for lojaID := range adminLojaIDs {
			loja, err := s.q.GetLoja(ctx, lojaID)
			if err == nil && loja.Ativo && loja.EmpresaID == usuario.EmpresaID {
				lojas = append(lojas, loja)
			}
		}
		return lojas, nil
	}

	// Funcionário: apenas lojas com ticket.operar no escopo E ao menos uma
	// praça ativa vinculada que ele possa operar.
	var lojas []querier.Loja

	// ticket.operar global: verificar cada loja da empresa se há praça vinculada ativa
	if hasTicketOperarGlobal {
		todasLojas, err := s.q.ListLojas(ctx, querier.ListLojasParams{
			EmpresaID: usuario.EmpresaID,
			Limit:     100,
			Offset:    0,
		})
		if err != nil {
			return nil, err
		}
		for _, l := range todasLojas {
			if !l.Ativo {
				continue
			}
			pracas, err := s.q.ListPracasByUsuario(ctx, usuarioID)
			if err != nil {
				return nil, err
			}
			for _, p := range pracas {
				if p.LojaID == l.ID && p.Ativa {
					lojas = append(lojas, l)
					break
				}
			}
		}
		return lojas, nil
	}

	// ticket.operar escopado: apenas lojas com esse escopo e praça vinculada ativa
	for lojaID := range ticketOperarLojaIDs {
		loja, err := s.q.GetLoja(ctx, lojaID)
		if err != nil || !loja.Ativo || loja.EmpresaID != usuario.EmpresaID {
			continue
		}
		pracas, err := s.q.ListPracasByUsuario(ctx, usuarioID)
		if err != nil {
			return nil, err
		}
		for _, p := range pracas {
			if p.LojaID == loja.ID && p.Ativa {
				lojas = append(lojas, loja)
				break
			}
		}
	}

	return lojas, nil
}
