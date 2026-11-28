package main

import (
	"context"
	"errors"
	"log"
	"net/url"
	"os"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/joho/godotenv"
	"golang.org/x/crypto/bcrypt"

	"chamada-pracas/internal/config"
	"chamada-pracas/internal/db"
	"chamada-pracas/internal/querier"
)

func main() {
	_ = godotenv.Load()
	cfg := config.Load()
	if os.Getenv("DEV_SEED_ENABLED") != "true" || !cfg.IsDevelopment() {
		log.Fatal("Refusing to run demo seed: set DEV_SEED_ENABLED=true and ENV=development")
	}
	dbURL, err := url.Parse(cfg.DatabaseURL)
	if err != nil || (dbURL.Hostname() != "localhost" && dbURL.Hostname() != "127.0.0.1" && dbURL.Hostname() != "::1") {
		log.Fatal("Refusing to run demo seed against a non-local database")
	}
	adminPassword := os.Getenv("DEV_SEED_ADMIN_PASSWORD")
	if len(adminPassword) < 12 || len(adminPassword) > 72 {
		log.Fatal("DEV_SEED_ADMIN_PASSWORD must contain 12 to 72 bytes")
	}
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(adminPassword), bcrypt.DefaultCost)
	if err != nil {
		log.Fatalf("Failed to hash demo admin password: %v", err)
	}

	ctx := context.Background()
	database, err := db.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("Failed to connect to local development database: %v", err)
	}
	defer database.Close()
	q := querier.New(database.Pool)
	log.Println("Starting local demo seed...")

	empresaRow, err := q.GetEmpresaByCNPJ(ctx, "00.000.000/0001-00")
	if errors.Is(err, pgx.ErrNoRows) {
		createRow, createErr := q.CreateEmpresa(ctx, querier.CreateEmpresaParams{Nome: "Chamada Praças Demo", Cnpj: "00.000.000/0001-00"})
		if createErr != nil {
			log.Fatalf("Failed to create demo company: %v", createErr)
		}
		empresaRow = querier.GetEmpresaByCNPJRow{
			ID:           createRow.ID,
			Nome:         createRow.Nome,
			Cnpj:         createRow.Cnpj,
			Codigo:       createRow.Codigo,
			Ativo:        createRow.Ativo,
			CriadoEm:     createRow.CriadoEm,
			AtualizadoEm: createRow.AtualizadoEm,
		}
	} else if err != nil {
		log.Fatalf("Failed to get demo company: %v", err)
	}
	if !empresaRow.Ativo {
		log.Fatal("Demo company is inactive; refusing to change its state")
	}
	empresa := querier.Empresa{
		ID:           empresaRow.ID,
		Nome:         empresaRow.Nome,
		Cnpj:         empresaRow.Cnpj,
		Codigo:       empresaRow.Codigo,
		Ativo:        empresaRow.Ativo,
		CriadoEm:     empresaRow.CriadoEm,
		AtualizadoEm: empresaRow.AtualizadoEm,
	}

	loja, err := q.GetLojaByCodigoAndEmpresa(ctx, querier.GetLojaByCodigoAndEmpresaParams{EmpresaID: empresa.ID, Codigo: "LOJA01"})
	if errors.Is(err, pgx.ErrNoRows) {
		loja, err = q.CreateLoja(ctx, querier.CreateLojaParams{EmpresaID: empresa.ID, Nome: "Loja Principal", Codigo: "LOJA01"})
	}
	if err != nil {
		log.Fatalf("Failed to get or create demo store: %v", err)
	}
	if !loja.Ativo {
		log.Fatal("Demo store is inactive; refusing to change its state")
	}

	for _, nome := range []string{"Bebidas", "Cozinha"} {
		praca, err := q.GetPracaByLojaAndNome(ctx, querier.GetPracaByLojaAndNomeParams{LojaID: loja.ID, Nome: nome})
		if errors.Is(err, pgx.ErrNoRows) {
			praca, err = q.CreatePraca(ctx, querier.CreatePracaParams{
				LojaID: loja.ID, Nome: nome, Cor: pgtype.Text{String: "#4a90d9", Valid: true}, Ativa: true,
			})
		}
		if err != nil {
			log.Fatalf("Failed to get or create demo plaza %q: %v", nome, err)
		}
		if !praca.Ativa {
			log.Fatalf("Demo plaza %q is inactive; refusing to change its state", nome)
		}
	}

	papel, err := q.GetPapelByNome(ctx, querier.GetPapelByNomeParams{EmpresaID: empresa.ID, Nome: "ADMIN"})
	if errors.Is(err, pgx.ErrNoRows) {
		papel, err = q.CreatePapel(ctx, querier.CreatePapelParams{EmpresaID: empresa.ID, Nome: "ADMIN"})
	}
	if err != nil {
		log.Fatalf("Failed to get or create demo admin role: %v", err)
	}

	// Super-admins de plataforma do ambiente de dev. Ambos recebem a senha
	// definida em DEV_SEED_ADMIN_PASSWORD e o papel ADMIN global (todas as
	// permissões), mas a navegação deles é a de plataforma (só empresas).
	platformAdmins := []struct {
		email string
		nome  string
	}{
		{email: "admin@demo.chamada-pracas.local", nome: "Administrador Demo"},
		{email: "agenor@intelligate.com.br", nome: "Agenor"},
	}
	for _, admin := range platformAdmins {
		usuario, err := q.GetUsuarioByEmailOnly(ctx, admin.email)
		if errors.Is(err, pgx.ErrNoRows) {
			usuario, err = q.CreateUsuario(ctx, querier.CreateUsuarioParams{
				EmpresaID: empresa.ID,
				Nome:      admin.nome, Email: admin.email, SenhaHash: string(passwordHash),
			})
			if err != nil {
				log.Fatalf("Failed to create platform admin %q: %v", admin.email, err)
			}
		} else if err != nil {
			log.Fatalf("Failed to get platform admin %q: %v", admin.email, err)
		}
		if usuario.LojaID.Valid {
			log.Fatalf("Platform admin %q has a store restriction; refusing to change its scope", admin.email)
		}
		if !usuario.Ativo {
			log.Fatalf("Platform admin %q is inactive; refusing to change its state", admin.email)
		}
		// Só redefine a senha da conta de dev (empresa demo). Contas já
		// existentes em outras empresas mantêm a senha atual.
		if usuario.EmpresaID == empresa.ID {
			if err := q.UpdateUsuarioSenha(ctx, querier.UpdateUsuarioSenhaParams{ID: usuario.ID, EmpresaID: empresa.ID, SenhaHash: string(passwordHash)}); err != nil {
				log.Fatalf("Failed to set password for %q: %v", admin.email, err)
			}
		}
		if err := q.SetPlatformAdmin(ctx, querier.SetPlatformAdminParams{ID: usuario.ID, IsPlatformAdmin: true}); err != nil {
			log.Fatalf("Failed to mark %q as platform admin: %v", admin.email, err)
		}
		// Garante o papel ADMIN da empresa do próprio usuário (idempotente).
		papelUsuario, err := q.GetPapelByNome(ctx, querier.GetPapelByNomeParams{EmpresaID: usuario.EmpresaID, Nome: "ADMIN"})
		if err != nil {
			log.Fatalf("ADMIN role not found for empresa of %q: %v", admin.email, err)
		}
		if err := q.AddPapelGlobalToUsuario(ctx, querier.AddPapelGlobalToUsuarioParams{
			UsuarioID: usuario.ID,
			PapelID:   papelUsuario.ID,
		}); err != nil {
			log.Fatalf("Failed to add global admin role to %q: %v", admin.email, err)
		}
	}

	permissoes, err := q.ListPermissoes(ctx, querier.ListPermissoesParams{Limit: 100, Offset: 0})
	if err != nil {
		log.Fatalf("Failed to list permissions: %v", err)
	}
	for _, permissao := range permissoes {
		if err := q.AddPermissaoToPapel(ctx, querier.AddPermissaoToPapelParams{PapelID: papel.ID, PermissaoID: permissao.ID}); err != nil {
			log.Fatalf("Failed to add permission %q to demo admin role: %v", permissao.Chave, err)
		}
	}

	log.Println("Demo data ready. Platform admins: admin@demo.chamada-pracas.local, agenor@intelligate.com.br")
	log.Printf("Demo store: %s (%s); plazas: Bebidas, Cozinha", loja.Nome, loja.Codigo)
	log.Println("No tickets were created; create them in the Next.js tickets page.")
}
