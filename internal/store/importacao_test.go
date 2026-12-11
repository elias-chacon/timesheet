package store

import (
	"errors"
	"slices"
	"testing"

	"github.com/elias-chacon/timesheet/internal/domain"
)

func TestImportar(t *testing.T) {
	s, _ := abrir(t)
	antiga := planilha("2026-10-16", "2026-11-15")
	if _, err := s.CriarPlanilha(ctx, antiga, []domain.Lancamento{{Data: dia("2026-10-16"), Ordem: 1, Ticket: "VELHO-1"}}); err != nil {
		t.Fatal(err)
	}
	logo := &domain.Logo{Conteudo: []byte("\x89PNG logo"), Mime: "image/png"}
	nova := planilha("2026-10-16", "2026-11-15")
	nova.Origem = domain.OrigemImportada
	nova.Cabecalho.Colaborador = "Pessoa"
	outra := planilha("2026-09-16", "2026-10-15")
	outra.Origem = domain.OrigemImportada
	padrao, err := s.Padrao(ctx)
	if err != nil {
		t.Fatal(err)
	}
	padrao.Colaborador = "Pessoa"
	padrao.Logo = logo

	err = s.Importar(ctx, Importacao{
		Planilhas: []PlanilhaImportada{
			{Planilha: nova, Logo: logo, Lancamentos: []domain.Lancamento{
				{Data: dia("2026-10-16"), Ordem: 1, Ticket: "ABC-1"}, {Data: dia("2026-10-16"), Ordem: 2, Ticket: "ABC-2"},
			}},
			{Planilha: outra, Logo: logo, Lancamentos: []domain.Lancamento{{Data: dia("2026-09-16"), Ordem: 1}}},
		},
		Projetos: []string{"ABC", "XYZ"},
		Padrao:   &padrao,
	})
	if err != nil {
		t.Fatal(err)
	}
	planilhas, _ := s.Planilhas(ctx)
	if len(planilhas) != 2 || planilhas[0].Cabecalho.Colaborador != "Pessoa" || planilhas[0].Origem != domain.OrigemImportada {
		t.Fatalf("planilhas = %+v", planilhas)
	}
	if planilhas[0].LogoID == 0 || planilhas[0].LogoID != planilhas[1].LogoID {
		t.Errorf("logo guardada uma vez: %d %d", planilhas[0].LogoID, planilhas[1].LogoID)
	}
	linhas, _ := s.Lancamentos(ctx, planilhas[0].ID)
	if len(linhas) != 2 || linhas[0].Ticket != "ABC-1" {
		t.Errorf("substituída = %+v", linhas)
	}
	if nomes, _ := s.ProjetosSistemas(ctx); !slices.Equal(nomes, []string{"ABC", "XYZ"}) {
		t.Errorf("projetos = %v", nomes)
	}
	if p, _ := s.Padrao(ctx); p.Colaborador != "Pessoa" || p.Logo == nil || p.Logo.ID != planilhas[0].LogoID {
		t.Errorf("padrão = %+v", p)
	}

	// Nada muda se algo falha no meio (linha repetida no mesmo dia e ordem).
	ruim := planilha("2026-08-16", "2026-09-15")
	err = s.Importar(ctx, Importacao{
		Planilhas: []PlanilhaImportada{{Planilha: ruim, Lancamentos: []domain.Lancamento{
			{Data: dia("2026-08-16"), Ordem: 1}, {Data: dia("2026-08-16"), Ordem: 1},
		}}},
		Projetos: []string{"OUTRO"},
	})
	if !errors.Is(err, ErrDuplicado) {
		t.Errorf("erro = %v", err)
	}
	if planilhas, _ := s.Planilhas(ctx); len(planilhas) != 2 {
		t.Errorf("rollback: %d planilhas", len(planilhas))
	}
	if nomes, _ := s.ProjetosSistemas(ctx); !slices.Equal(nomes, []string{"ABC", "XYZ"}) {
		t.Errorf("rollback projetos = %v", nomes)
	}
}

func TestImportarDiasDePlanilhaExistente(t *testing.T) {
	s, _ := abrir(t)
	id, err := s.CriarPlanilha(ctx, planilha("2026-10-16", "2026-11-15"), []domain.Lancamento{
		{Data: dia("2026-10-16"), Ordem: 1, Ticket: "APP-1"},
		{Data: dia("2026-10-17"), Ordem: 1},
		{Data: dia("2026-10-17"), Ordem: 2, Ticket: "APP-2"},
	})
	if err != nil {
		t.Fatal(err)
	}
	// Só o dia 17 recebe a aba (RN26); o 16 fica como está; dia sem linha é ignorado (RN25).
	err = s.Importar(ctx, Importacao{Dias: []DiaImportado{
		{PlanilhaID: id, Lancamentos: []domain.Lancamento{{Data: dia("2026-10-17"), Ordem: 1, Ticket: "XLSX-1"}}},
		{PlanilhaID: id},
	}})
	if err != nil {
		t.Fatal(err)
	}
	linhas, _ := s.Lancamentos(ctx, id)
	if len(linhas) != 2 || linhas[0].Ticket != "APP-1" || linhas[1].Ticket != "XLSX-1" {
		t.Errorf("linhas = %+v", linhas)
	}
}
