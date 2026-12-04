package store

import (
	"testing"
	"time"

	"github.com/elias-chacon/timesheet/internal/domain"
)

func TestTarefasJira(t *testing.T) {
	s, _ := abrir(t)
	tarefas, quando, err := s.TarefasJira(ctx)
	if err != nil || len(tarefas) != 0 || !quando.IsZero() {
		t.Fatalf("vazio = %v, %v, %v", tarefas, quando, err)
	}
	agora := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	primeira := []domain.TarefaJira{
		{Chave: "ABC-1", Resumo: "Concluída", Situacao: "Feito", Categoria: "done", Tipo: "Tarefa", AtualizadoEm: agora.Add(-time.Hour)},
		{Chave: "ABC-2", Resumo: "Andando", Situacao: "Em andamento", Categoria: "indeterminate", Tipo: "Subtarefa", AtualizadoEm: agora.Add(-48 * time.Hour)},
		{Chave: "ABC-2", Resumo: "repetida", Categoria: "new"},
		{Chave: "ABC-3", Resumo: "Outra", Situacao: "?", Categoria: "undefined", AtualizadoEm: agora},
	}
	if err := s.SubstituirTarefasJira(ctx, primeira, agora); err != nil {
		t.Fatal(err)
	}
	tarefas, quando, err = s.TarefasJira(ctx)
	if err != nil || !quando.Equal(agora) || len(tarefas) != 3 {
		t.Fatalf("guardadas = %+v, %v, %v", tarefas, quando, err)
	}
	if tarefas[0].Chave != "ABC-2" || tarefas[1].Chave != "ABC-3" || tarefas[1].Categoria != "new" || tarefas[2].Chave != "ABC-1" {
		t.Errorf("ordem = %+v", tarefas)
	}
	if !tarefas[0].AtualizadoEm.Equal(agora.Add(-48*time.Hour)) || tarefas[0].Tipo != "Subtarefa" {
		t.Errorf("campos = %+v", tarefas[0])
	}
	// Nova consulta substitui tudo.
	if err := s.SubstituirTarefasJira(ctx, []domain.TarefaJira{{Chave: "XYZ-9", Categoria: "new"}}, agora.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if tarefas, _, _ := s.TarefasJira(ctx); len(tarefas) != 1 || tarefas[0].Chave != "XYZ-9" {
		t.Errorf("substituídas = %+v", tarefas)
	}
}

func TestTicketsRecentes(t *testing.T) {
	s, _ := abrir(t)
	linhas := []domain.Lancamento{
		{Data: dia("2026-10-19"), Ordem: 1, Ticket: "ABC-1", ProjetoSistema: "Velho", Atividade: "primeira"},
		{Data: dia("2026-10-20"), Ordem: 1, Ticket: "ABC-2", ProjetoSistema: "XYZ", Atividade: "dois"},
		{Data: dia("2026-10-21"), Ordem: 1, Ticket: "ABC-1", ProjetoSistema: "ABC", Atividade: "de novo"},
		{Data: dia("2026-10-21"), Ordem: 2, Ticket: " ", Atividade: "sem ticket"},
		{Data: dia("2026-10-22"), Ordem: 1, Ticket: "", Atividade: "Férias"},
	}
	if _, err := s.CriarPlanilha(ctx, planilha("2026-10-16", "2026-11-15"), linhas); err != nil {
		t.Fatal(err)
	}
	recentes, err := s.TicketsRecentes(ctx, 10)
	if err != nil || len(recentes) != 2 {
		t.Fatalf("recentes = %+v, %v", recentes, err)
	}
	if recentes[0] != (TicketRecente{Ticket: "ABC-1", ProjetoSistema: "ABC", Atividade: "de novo"}) || recentes[1].Ticket != "ABC-2" {
		t.Errorf("recentes = %+v", recentes)
	}
	if um, _ := s.TicketsRecentes(ctx, 1); len(um) != 1 {
		t.Errorf("limite = %+v", um)
	}
}
