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

	const adminEmail = "admin@demo.chamada-pracas.local"
	usuario, err := q.GetUsuarioByEmailOnly(ctx, adminEmail)
	if errors.Is(err, pgx.ErrNoRows) {
		usuario, err = q.CreateUsuario(ctx, querier.CreateUsuarioParams{
			EmpresaID: empresa.ID,
			Nome:      "Administrador Demo", Email: adminEmail, SenhaHash: string(passwordHash),
		})
	} else if err == nil && usuario.EmpresaID != empresa.ID {
		log.Fatal("Demo admin email is already used by another company")
	}
	if err != nil {
		log.Fatalf("Failed to get or create demo admin: %v", err)
	}
	if usuario.LojaID.Valid {
		log.Fatal("Demo admin account has a store restriction; refusing to change its scope")
	}
	if !usuario.Ativo {
		log.Fatal("Demo admin account is inactive; refusing to change its state")
	}
	if err := q.UpdateUsuarioSenha(ctx, querier.UpdateUsuarioSenhaParams{ID: usuario.ID, EmpresaID: empresa.ID, SenhaHash: string(passwordHash)}); err != nil {
		log.Fatalf("Failed to set demo admin password: %v", err)
	}
	// O admin demo também é super-admin de plataforma, para que o fluxo de
	// criação de empresas (área /plataforma) funcione no ambiente de dev.
	if err := q.SetPlatformAdmin(ctx, querier.SetPlatformAdminParams{ID: usuario.ID, IsPlatformAdmin: true}); err != nil {
		log.Fatalf("Failed to mark demo admin as platform admin: %v", err)
	}
	if err := q.AddPapelGlobalToUsuario(ctx, querier.AddPapelGlobalToUsuarioParams{
		UsuarioID: usuario.ID,
		PapelID:   papel.ID,
	}); err != nil {
		log.Fatalf("Failed to add global admin role to demo user: %v", err)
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

	log.Printf("Demo data ready. Admin login: %s", adminEmail)
	log.Printf("Demo store: %s (%s); plazas: Bebidas, Cozinha", loja.Nome, loja.Codigo)
	log.Println("No tickets were created; create them in the Next.js tickets page.")
}
