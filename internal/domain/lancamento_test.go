package domain

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestDiaDaSemanaEFimDeSemana(t *testing.T) {
	casos := map[string]struct {
		dia string
		fds bool
	}{
		"2026-10-16": {"sex", false}, "2026-10-17": {"sáb", true}, "2026-10-18": {"dom", true}, "2026-10-19": {"seg", false},
	}
	for texto, esperado := range casos {
		d := data(texto)
		if DiaDaSemana(d) != esperado.dia || FimDeSemana(d) != esperado.fds {
			t.Errorf("%s: %s %v", texto, DiaDaSemana(d), FimDeSemana(d))
		}
	}
}

func TestPrepararLancamentoNormaliza(t *testing.T) {
	periodo := PeriodoDe(data("2026-10-20"))
	comHora := time.Date(2026, 10, 20, 15, 4, 0, 0, time.Local)
	l, err := PrepararLancamento(Lancamento{
		Data: comHora, Ticket: " PROJ-1 ", Ajuste: " +1h ", ProjetoSistema: " ABC ", ElementoPEP: " P ",
		Atividade: " sem atuacao ", Tarefa: " fiz ",
	}, periodo, 1, JornadaPadraoMin)
	if err != nil {
		t.Fatal(err)
	}
	if !l.Data.Equal(data("2026-10-20")) || l.Ticket != "PROJ-1" || l.Ajuste != "+1h" || l.ProjetoSistema != "ABC" ||
		l.ElementoPEP != "P" || l.Atividade != "Sem Atuação" || l.Tarefa != "fiz" {
		t.Fatalf("normalizado = %+v", l)
	}
}

func TestPrepararLancamentoRecusa(t *testing.T) {
	periodo := PeriodoDe(data("2026-10-20"))
	casos := []struct {
		nome   string
		l      Lancamento
		outras int
		erro   error
	}{
		{"fora do período", Lancamento{Data: data("2026-11-16")}, 0, ErrForaDoPeriodo},
		{"ticket longo", Lancamento{Data: data("2026-10-20"), Ticket: strings.Repeat("x", 51)}, 0, ErrTextoLongo},
		{"tarefa longa", Lancamento{Data: data("2026-10-20"), Tarefa: strings.Repeat("é", 2001)}, 0, ErrTextoLongo},
		{"ajuste inválido com ticket", Lancamento{Data: data("2026-10-20"), Ticket: "A", Ajuste: "1h"}, 0, ErrAjusteInvalido},
		{"ajuste inválido sem ticket", Lancamento{Data: data("2026-10-20"), Ajuste: "+1x"}, 0, ErrAjusteInvalido},
		{"horas negativas no dia dividido", Lancamento{Data: data("2026-10-20"), Ticket: "A", Ajuste: "-5h"}, 1, ErrHorasNegativas},
	}
	for _, c := range casos {
		if _, err := PrepararLancamento(c.l, periodo, c.outras, JornadaPadraoMin); !errors.Is(err, c.erro) {
			t.Errorf("%s: %v, esperado %v", c.nome, err, c.erro)
		}
	}
	if _, err := PrepararLancamento(Lancamento{Data: data("2026-10-20"), Ticket: strings.Repeat("é", 50)}, periodo, 0, JornadaPadraoMin); err != nil {
		t.Errorf("50 caracteres acentuados cabem: %v", err)
	}
}
