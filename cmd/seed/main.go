package main

import (
	"context"
	"log"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/joho/godotenv"
	"golang.org/x/crypto/bcrypt"

	"chamada-pracas/internal/config"
	"chamada-pracas/internal/db"
	"chamada-pracas/internal/querier"
)

func main() {
	// Load .env file
	_ = godotenv.Load()

	cfg := config.Load()

	ctx := context.Background()
	database, err := db.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	defer database.Close()

	q := querier.New(database.Pool)

	log.Println("Starting seed...")

	// 1. Create or get empresa
	empresaNome := "Chamada Praças Demo"
	empresaCNPJ := "00.000.000/0001-00"

	empresa, err := q.GetEmpresaByCNPJ(ctx, empresaCNPJ)
	if err != nil {
		// Create empresa
		empresa, err = q.CreateEmpresa(ctx, querier.CreateEmpresaParams{
			Nome: empresaNome,
			Cnpj: empresaCNPJ,
		})
		if err != nil {
			log.Fatalf("Failed to create empresa: %v", err)
		}
		log.Printf("Created empresa: %s (ID: %s)", empresa.Nome, empresa.ID)
	} else {
		log.Printf("Empresa already exists: %s (ID: %s)", empresa.Nome, empresa.ID)
	}

	// 2. Create or get loja
	lojaNome := "Loja Principal"
	lojaCodigo := "LOJA01"

	loja, err := q.GetLojaByCodigoAndEmpresa(ctx, querier.GetLojaByCodigoAndEmpresaParams{
		EmpresaID: empresa.ID,
		Codigo:    lojaCodigo,
	})
	if err != nil {
		// Create loja
		loja, err = q.CreateLoja(ctx, querier.CreateLojaParams{
			EmpresaID: empresa.ID,
			Nome:      lojaNome,
			Codigo:    lojaCodigo,
		})
		if err != nil {
			log.Fatalf("Failed to create loja: %v", err)
		}
		log.Printf("Created loja: %s (ID: %s)", loja.Nome, loja.ID)
	} else {
		log.Printf("Loja already exists: %s (ID: %s)", loja.Nome, loja.ID)
	}

	// 3. Create or get papel ADMIN
	papelNome := "ADMIN"

	papel, err := q.GetPapelByNome(ctx, querier.GetPapelByNomeParams{
		EmpresaID: empresa.ID,
		Nome:      papelNome,
	})
	if err != nil {
		// Create papel
		papel, err = q.CreatePapel(ctx, querier.CreatePapelParams{
			EmpresaID: empresa.ID,
			Nome:      papelNome,
		})
		if err != nil {
			log.Fatalf("Failed to create papel: %v", err)
		}
		log.Printf("Created papel: %s (ID: %s)", papel.Nome, papel.ID)
	} else {
		log.Printf("Papel already exists: %s (ID: %s)", papel.Nome, papel.ID)
	}

	// 4. Create or get usuario admin
	adminEmail := "admin@chamadapracas.com"
	adminNome := "Administrador"
	adminSenha := "admin123"

	usuario, err := q.GetUsuarioByEmailOnly(ctx, adminEmail)
	if err != nil {
		// Hash password
		senhaHash, err := bcrypt.GenerateFromPassword([]byte(adminSenha), bcrypt.DefaultCost)
		if err != nil {
			log.Fatalf("Failed to hash password: %v", err)
		}

		// Create usuario
		usuario, err = q.CreateUsuario(ctx, querier.CreateUsuarioParams{
			EmpresaID: empresa.ID,
			LojaID:    pgtype.UUID{Bytes: loja.ID, Valid: true},
			Nome:      adminNome,
			Email:     adminEmail,
			SenhaHash: string(senhaHash),
		})
		if err != nil {
			log.Fatalf("Failed to create usuario: %v", err)
		}
		log.Printf("Created usuario: %s (ID: %s)", usuario.Nome, usuario.ID)
	} else {
		log.Printf("Usuario already exists: %s (ID: %s)", usuario.Nome, usuario.ID)
	}

	// 5. Associate usuario with papel ADMIN (scoped to this loja)
	err = q.AddPapelScopedToUsuario(ctx, querier.AddPapelScopedToUsuarioParams{
		UsuarioID: usuario.ID,
		PapelID:   papel.ID,
		LojaID:    pgtype.UUID{Bytes: loja.ID, Valid: true},
	})
	if err != nil {
		log.Printf("Warning: failed to associate usuario with papel (may already exist): %v", err)
	} else {
		log.Printf("Associated usuario %s with papel %s", usuario.Nome, papel.Nome)
	}

	// 6. Associate papel ADMIN with all permissions
	permissoes, err := q.ListPermissoes(ctx, querier.ListPermissoesParams{
		Limit:  100,
		Offset: 0,
	})
	if err != nil {
		log.Fatalf("Failed to list permissoes: %v", err)
	}

	for _, perm := range permissoes {
		err = q.AddPermissaoToPapel(ctx, querier.AddPermissaoToPapelParams{
			PapelID:     papel.ID,
			PermissaoID: perm.ID,
		})
		if err != nil {
			log.Printf("Warning: failed to associate papel with permissao %s (may already exist): %v", perm.Chave, err)
		} else {
			log.Printf("Associated papel %s with permissao %s", papel.Nome, perm.Chave)
		}
	}

	log.Println("Seed completed successfully!")
}
