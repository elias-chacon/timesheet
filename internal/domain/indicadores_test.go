package domain

import (
	"errors"
	"testing"
	"time"
)

func TestCalcularIndicadores(t *testing.T) {
	periodo := PeriodoDe(data("2026-10-20")) // 16/10 a 15/11: 21 dias úteis
	lancamentos := []Lancamento{
		{ID: 1, Data: data("2026-10-17"), Ticket: "PROJ-1"}, // sábado com ticket
		{ID: 2, Data: data("2026-10-19"), Ticket: "PROJ-2"},
		{ID: 3, Data: data("2026-10-20"), Ordem: 1, Ticket: "PROJ-3"},
		{ID: 4, Data: data("2026-10-20"), Ordem: 2},
		{ID: 5, Data: data("2026-10-21"), Atividade: "Feriado"},
		{ID: 6, Data: data("2026-10-22")},
	}
	hoje := time.Date(2026, 10, 22, 18, 30, 0, 0, time.Local)
	ind, err := CalcularIndicadores(periodo, lancamentos, JornadaPadraoMin, hoje)
	if err != nil {
		t.Fatal(err)
	}
	if ind.MinutosLancados != 480+480+240 || ind.MinutosPrevistos != 20*480 {
		t.Errorf("minutos = %d de %d", ind.MinutosLancados, ind.MinutosPrevistos)
	}
	if ind.DiasUteis != 21 || ind.DiasComTicket != 2 || ind.Ausencias != 1 || ind.Pendencias != 18 || ind.DiasEsperados != 20 {
		t.Errorf("dias = %+v", ind)
	}
	if len(ind.Dias) != 31 || ind.MinutosPorLinhaID[3] != 240 {
		t.Fatalf("faixa = %d dias, linha 3 = %d", len(ind.Dias), ind.MinutosPorLinhaID[3])
	}
	esperado := map[string]SituacaoDia{
		"2026-10-17": DiaComTicket, "2026-10-18": DiaFimDeSemana, "2026-10-20": DiaComTicket,
		"2026-10-21": DiaAusencia, "2026-10-22": DiaPendente,
	}
	for _, d := range ind.Dias {
		chave := d.Data.Format(FormatoData)
		if s, ok := esperado[chave]; ok && d.Situacao != s {
			t.Errorf("%s = %s, esperado %s", chave, d.Situacao, s)
		}
		if d.Hoje != (chave == "2026-10-22") {
			t.Errorf("%s hoje = %v", chave, d.Hoje)
		}
	}
}

func TestCalcularIndicadoresAjusteInvalido(t *testing.T) {
	periodo := PeriodoDe(data("2026-10-20"))
	l := []Lancamento{{ID: 1, Data: data("2026-10-20"), Ticket: "A", Ajuste: "x"}}
	if _, err := CalcularIndicadores(periodo, l, JornadaPadraoMin, data("2026-10-20")); !errors.Is(err, ErrAjusteInvalido) {
		t.Fatalf("erro = %v", err)
	}
}
