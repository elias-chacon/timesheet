package store

import (
	"errors"
	"testing"
	"time"

	"github.com/elias-chacon/timesheet/internal/domain"
)

var agoraTeste = time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)

func TestGarantirNacionaisUmaVezPorAno(t *testing.T) {
	s, _ := abrir(t)
	gravou, err := s.GarantirNacionais(ctx, 2026, domain.FeriadosNacionais(2026), agoraTeste)
	if err != nil || !gravou {
		t.Fatalf("primeira carga = %v, %v", gravou, err)
	}
	lista, _ := s.FeriadosNacionais(ctx)
	if len(lista) != 14 || lista[0].Motivo != "Confraternização Universal" || lista[0].Origem != domain.OrigemCalculado {
		t.Fatalf("nacionais = %d, %+v", len(lista), lista[0])
	}
	// Excluído não volta ao garantir de novo (RN32).
	var finados domain.Feriado
	for _, f := range lista {
		if f.Motivo == "Finados" {
			finados = f
		}
	}
	if err := s.ExcluirFeriado(ctx, finados.ID, nil); err != nil {
		t.Fatal(err)
	}
	if gravou, err := s.GarantirNacionais(ctx, 2026, domain.FeriadosNacionais(2026), agoraTeste); err != nil || gravou {
		t.Fatalf("segunda carga = %v, %v", gravou, err)
	}
	lista, _ = s.FeriadosNacionais(ctx)
	if len(lista) != 14 {
		t.Fatalf("depois de excluir = %d", len(lista))
	}
	if f, _ := s.Feriado(ctx, finados.ID); !f.Excluido {
		t.Fatalf("calculado excluído fica marcado: %+v", f)
	}
	if gravou, _ := s.GarantirNacionais(ctx, 2027, domain.FeriadosNacionais(2027), agoraTeste); !gravou {
		t.Fatal("2027 não carregou")
	}
}

func TestSalvarEExcluirFeriadoManual(t *testing.T) {
	s, _ := abrir(t)
	id, err := s.SalvarFeriado(ctx, domain.Feriado{Data: dia("2026-01-24"), Motivo: "Aniversário", Abrangencia: domain.AbrangenciaNacional,
		Repete: true, Origem: domain.OrigemManual})
	if err != nil {
		t.Fatal(err)
	}
	f, _ := s.Feriado(ctx, id)
	if !f.Repete || f.Motivo != "Aniversário" || f.UF != "" || f.IBGE != 0 {
		t.Fatalf("lido = %+v", f)
	}
	f.Motivo, f.Repete = "Outro", false
	if _, err := s.SalvarFeriado(ctx, f); err != nil {
		t.Fatal(err)
	}
	if g, _ := s.Feriado(ctx, id); g.Motivo != "Outro" || g.Repete {
		t.Fatalf("editado = %+v", g)
	}
	if err := s.ExcluirFeriado(ctx, id, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Feriado(ctx, id); !errors.Is(err, ErrNaoEncontrado) {
		t.Fatalf("manual excluído é apagado: %v", err)
	}
	if err := s.ExcluirFeriado(ctx, id, nil); !errors.Is(err, ErrNaoEncontrado) {
		t.Fatalf("excluir de novo = %v", err)
	}
	if _, err := s.SalvarFeriado(ctx, domain.Feriado{ID: 999, Data: dia("2026-01-24"), Motivo: "x", Origem: domain.OrigemManual}); !errors.Is(err, ErrNaoEncontrado) {
		t.Fatalf("editar inexistente = %v", err)
	}
}

func TestPreenchimentoEMarcas(t *testing.T) {
	s, _ := abrir(t)
	p := planilha("2026-10-16", "2026-11-15")
	planilhaID, err := s.CriarPlanilha(ctx, p, []domain.Lancamento{{Data: dia("2026-11-02"), Ordem: 1}, {Data: dia("2026-11-03"), Ordem: 1}})
	if err != nil {
		t.Fatal(err)
	}
	feriadoID, _ := s.SalvarFeriado(ctx, domain.Feriado{Data: dia("2026-11-02"), Motivo: "Finados", Abrangencia: domain.AbrangenciaNacional, Origem: domain.OrigemManual})
	feriasID, _ := s.SalvarFerias(ctx, domain.Ferias{Inicio: dia("2026-11-03"), Fim: dia("2026-11-03"), Observacao: "Folga"})

	// Só planilhas com fim em "desde" ou depois.
	if l, _ := s.LinhasEmAberto(ctx, dia("2026-11-16")); len(l) != 0 {
		t.Fatalf("período passado entrou: %v", l)
	}
	linhas, err := s.LinhasEmAberto(ctx, dia("2026-11-15"))
	if err != nil || len(linhas) != 2 {
		t.Fatalf("linhas em aberto = %v, %v", linhas, err)
	}
	linhas[0].Atividade, linhas[0].Tarefa, linhas[0].PreenchidoFeriadoID = "Feriado", "Finados", feriadoID
	linhas[1].Atividade, linhas[1].Tarefa, linhas[1].PreenchidoFeriasID = "Férias", "Folga", feriasID
	if err := s.GravarPreenchimento(ctx, linhas); err != nil {
		t.Fatal(err)
	}
	lidas, _ := s.Lancamentos(ctx, planilhaID)
	if lidas[0].PreenchidoFeriadoID != feriadoID || lidas[1].PreenchidoFeriasID != feriasID || lidas[0].Atividade != "Feriado" {
		t.Fatalf("marcas = %+v", lidas)
	}

	// Editar a linha tira a marca (RN33).
	lidas[1].Tarefa = "Folga editada"
	if _, err := s.SalvarLancamento(ctx, lidas[1]); err != nil {
		t.Fatal(err)
	}
	if l, _ := s.Lancamento(ctx, lidas[1].ID); l.Automatica() {
		t.Fatalf("linha editada continua automática: %+v", l)
	}

	// Excluir limpa as linhas (mudanças) e o feriado na mesma transação.
	limpa := lidas[0]
	limpa.Atividade, limpa.Tarefa, limpa.PreenchidoFeriadoID = "", "", 0
	if err := s.ExcluirFeriado(ctx, feriadoID, []domain.Lancamento{limpa}); err != nil {
		t.Fatal(err)
	}
	if l, _ := s.Lancamento(ctx, limpa.ID); l.Atividade != "" || l.Automatica() {
		t.Fatalf("linha do feriado excluído = %+v", l)
	}
	// Mudança de linha inexistente desfaz tudo.
	outro, _ := s.SalvarFeriado(ctx, domain.Feriado{Data: dia("2026-11-10"), Motivo: "x", Abrangencia: domain.AbrangenciaNacional, Origem: domain.OrigemManual})
	if err := s.ExcluirFeriado(ctx, outro, []domain.Lancamento{{ID: 9999}}); err == nil {
		t.Fatal("mudança inválida passou")
	}
	if _, err := s.Feriado(ctx, outro); err != nil {
		t.Fatalf("rollback não manteve o feriado: %v", err)
	}
}

func TestFerias(t *testing.T) {
	s, _ := abrir(t)
	id, err := s.SalvarFerias(ctx, domain.Ferias{Inicio: dia("2027-01-05"), Fim: dia("2027-01-19"), Observacao: "Viagem"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SalvarFerias(ctx, domain.Ferias{Inicio: dia("2026-12-21"), Fim: dia("2026-12-23")}); err != nil {
		t.Fatal(err)
	}
	lista, _ := s.Ferias(ctx)
	if len(lista) != 2 || lista[0].Inicio.Format(domain.FormatoData) != "2026-12-21" || lista[1].Observacao != "Viagem" {
		t.Fatalf("férias = %+v", lista)
	}
	if _, err := s.SalvarFerias(ctx, domain.Ferias{ID: id, Inicio: dia("2027-01-06"), Fim: dia("2027-01-20")}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SalvarFerias(ctx, domain.Ferias{Inicio: dia("2027-02-10"), Fim: dia("2027-02-01")}); err == nil {
		t.Fatal("fim antes do início passou no banco")
	}
	if err := s.ExcluirFerias(ctx, id, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.ExcluirFerias(ctx, id, nil); !errors.Is(err, ErrNaoEncontrado) {
		t.Fatalf("excluir de novo = %v", err)
	}
	if _, err := s.SalvarFerias(ctx, domain.Ferias{ID: 999, Inicio: dia("2027-03-01"), Fim: dia("2027-03-02")}); !errors.Is(err, ErrNaoEncontrado) {
		t.Fatalf("editar inexistente = %v", err)
	}
}
