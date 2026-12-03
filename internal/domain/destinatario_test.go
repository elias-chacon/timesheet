package domain

import (
	"errors"
	"strings"
	"testing"
)

func TestPrepararDestinatario(t *testing.T) {
	d, err := PrepararDestinatario(Destinatario{Nome: "  Gestor  ", Email: " gestor@empresa.com.br ", Principal: true})
	if err != nil {
		t.Fatal(err)
	}
	if d.Nome != "Gestor" || d.Email != "gestor@empresa.com.br" || !d.Principal {
		t.Fatalf("normalizado = %+v", d)
	}
}

func TestPrepararDestinatarioRecusa(t *testing.T) {
	casos := []struct {
		nome, email string
		erro        error
	}{
		{" ", "a@b.com", ErrCampoObrigatorio},
		{strings.Repeat("n", 101), "a@b.com", ErrTextoLongo},
		{"Fulano", "  ", ErrCampoObrigatorio},
		{"Fulano", "fulano", ErrEmailInvalido},
		{"Fulano", "fulano@", ErrEmailInvalido},
		{"Fulano", "@empresa.com", ErrEmailInvalido},
		{"Fulano", "fulano@empresa", ErrEmailInvalido},
		{"Fulano", "fulano@empresa.", ErrEmailInvalido},
		{"Fulano", "fulano@.com", ErrEmailInvalido},
		{"Fulano", "Fulano <fulano@empresa.com>", ErrEmailInvalido},
		{"Fulano", "ful ano@empresa.com", ErrEmailInvalido},
		{"Fulano", "a@b.com, c@d.com", ErrEmailInvalido},
		{"Fulano", strings.Repeat("a", 250) + "@b.com", ErrEmailInvalido},
	}
	for _, c := range casos {
		if _, err := PrepararDestinatario(Destinatario{Nome: c.nome, Email: c.email}); !errors.Is(err, c.erro) {
			t.Errorf("%q <%s>: erro = %v", c.nome, c.email, err)
		}
	}
}
