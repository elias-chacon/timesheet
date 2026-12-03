package domain

import (
	"errors"
	"testing"
)

func TestExplicarHoras(t *testing.T) {
	casos := []struct {
		l      Lancamento
		linhas int
		jorn   int
		min    int
		com    bool
		motivo string
	}{
		{Lancamento{}, 1, 480, 0, false, "sem ticket: linha não soma horas"},
		{Lancamento{Ticket: "A"}, 1, 480, 480, true, "8h ÷ 1 linha no dia, sem ajuste"},
		{Lancamento{Ticket: "A", Ajuste: "+1h"}, 2, 480, 300, true, "8h ÷ 2 linhas no dia + 1h"},
		{Lancamento{Ticket: "A", Ajuste: "-30m"}, 0, 450, 420, true, "7h30 ÷ 1 linha no dia − 30m"},
	}
	for _, c := range casos {
		e, err := ExplicarHoras(c.l, c.linhas, c.jorn)
		if err != nil || e.Minutos != c.min || e.ComHoras != c.com || e.Motivo != c.motivo {
			t.Errorf("%+v: %+v, %v", c.l, e, err)
		}
	}
	if _, err := ExplicarHoras(Lancamento{Ticket: "A", Ajuste: "1h"}, 1, 480); !errors.Is(err, ErrAjusteInvalido) {
		t.Errorf("ajuste inválido: %v", err)
	}
}
