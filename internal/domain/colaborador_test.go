package domain

import (
	"errors"
	"strings"
	"testing"
)

func TestPrepararColaborador(t *testing.T) {
	c, err := PrepararColaborador(Colaborador{Nome: "  Fulano de Tal ", Email: " fulano@exemplo.test "})
	if err != nil || c.Nome != "Fulano de Tal" || c.Email != "fulano@exemplo.test" {
		t.Fatalf("normalizado = %+v, %v", c, err)
	}
	if c, err := PrepararColaborador(Colaborador{Nome: "Fulano"}); err != nil || c.Email != "" {
		t.Fatalf("sem e-mail = %+v, %v (e-mail opcional)", c, err)
	}
	casos := []struct {
		c    Colaborador
		erro error
	}{
		{Colaborador{Nome: " "}, ErrCampoObrigatorio},
		{Colaborador{Nome: strings.Repeat("n", 101)}, ErrTextoLongo},
		{Colaborador{Nome: "Fulano", Email: "fulano@"}, ErrEmailInvalido},
	}
	for _, caso := range casos {
		if _, err := PrepararColaborador(caso.c); !errors.Is(err, caso.erro) {
			t.Errorf("%+v: erro = %v", caso.c, err)
		}
	}
}
