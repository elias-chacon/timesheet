package domain

import (
	"reflect"
	"testing"
)

func TestMesclarDias(t *testing.T) {
	l := func(dia string, ordem int, ticket, atividade string) Lancamento {
		return Lancamento{Data: data(dia), Ordem: ordem, Ticket: ticket, Atividade: atividade}
	}
	app := []Lancamento{
		l("2026-10-16", 1, "ABC-1", "Dev"),         // igual na aba
		l("2026-10-17", 1, "", ""),                 // vazio no app, preenchido na aba → entra
		l("2026-10-18", 1, "ABC-2", "Dev"),         // preenchido só no app → fica
		l("2026-10-19", 2, "ABC-3", "Teste"),       // divergente (ordem trocada) → conflito
		l("2026-10-19", 1, "ABC-3", "Dev"),         //
		l("2026-10-20", 1, "ABC-4", "Dev"),         // divergente → conflito
		l("2026-10-21", 1, "", ""),                 // vazio nos dois → igual
		l("2026-10-22", 1, "", ""),                 // linha vazia do app não conta
		l("2026-10-22", 2, " ABC-5 ", "Dev"),       // espaços nas pontas não contam
		l("2026-11-30", 1, "XYZ-9", "fora da aba"), // dia que a aba não tem: ignorado
	}
	xlsx := []Lancamento{
		l("2026-10-16", 1, "ABC-1", "Dev"),
		l("2026-10-17", 1, "ABC-9", "Reunião"),
		l("2026-10-18", 1, "", ""),
		l("2026-10-19", 1, "ABC-3", "Teste"),
		l("2026-10-19", 2, "ABC-3", "Dev"),
		l("2026-10-20", 1, "ABC-4", "Revisão"),
		l("2026-10-21", 1, "", ""),
		l("2026-10-22", 1, "ABC-5", "Dev"),
	}
	m := MesclarDias(app, xlsx)
	if m.Iguais != 3 || m.SoNoApp != 1 {
		t.Errorf("iguais = %d, só no app = %d; esperava 3 e 1", m.Iguais, m.SoNoApp)
	}
	if len(m.DoXlsx) != 1 || ChaveDoDia(m.DoXlsx[0].Data) != "2026-10-17" || len(m.DoXlsx[0].App) != 0 {
		t.Errorf("do xlsx = %+v", m.DoXlsx)
	}
	if len(m.Conflitos) != 2 {
		t.Fatalf("conflitos = %+v", m.Conflitos)
	}
	c := m.Conflitos[0]
	if ChaveDoDia(c.Data) != "2026-10-19" || len(c.App) != 2 || c.App[0].Atividade != "Dev" || len(c.Xlsx) != 2 {
		t.Errorf("conflito 19/10 = %+v (app em ordem, aba com todas as linhas)", c)
	}
	if ChaveDoDia(m.Conflitos[1].Data) != "2026-10-20" {
		t.Errorf("segundo conflito = %v", m.Conflitos[1].Data)
	}
	if !reflect.DeepEqual(MesclarDias(nil, nil), Mescla{}) {
		t.Error("sem linhas deveria dar mescla vazia")
	}
}

func TestLinhaVazia(t *testing.T) {
	if !LinhaVazia(Lancamento{Data: data("2026-10-16"), Ordem: 3, Ticket: "  "}) {
		t.Error("linha só com espaços deveria ser vazia")
	}
	if LinhaVazia(Lancamento{Ajuste: "+1h"}) {
		t.Error("linha com ajuste não é vazia")
	}
}

// Linha preenchida pelo app com feriado conta como vazia: o xlsx entra sem conflito (RN33, RN26).
func TestMesclarLinhaAutomaticaContaComoVazia(t *testing.T) {
	app := []Lancamento{{Data: data("2026-11-02"), Ordem: 1, Atividade: "Feriado", Tarefa: "Finados", PreenchidoFeriadoID: 7}}
	xlsx := []Lancamento{{Data: data("2026-11-02"), Ordem: 1, Atividade: "Feriado"}}
	if m := MesclarDias(app, xlsx); len(m.DoXlsx) != 1 || len(m.Conflitos) != 0 {
		t.Fatalf("mescla = %+v", m)
	}
	if m := MesclarDias(app, []Lancamento{{Data: data("2026-11-02"), Ordem: 1}}); m.Iguais != 1 {
		t.Fatalf("xlsx vazio = %+v", m)
	}
}
