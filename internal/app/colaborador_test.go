package app

import (
	"context"
	"errors"
	"testing"

	"github.com/elias-chacon/timesheet/internal/domain"
)

// nomearColaborador grava o nome da aba Colaborador (RN43) para os testes.
func nomearColaborador(t *testing.T, banco *Banco, nome string) {
	t.Helper()
	if _, err := NewColaboradorService(banco, agoraTeste).SalvarColaborador(context.Background(), Colaborador{Nome: nome}); err != nil {
		t.Fatal(err)
	}
}

func TestColaboradorFechado(t *testing.T) {
	s := NewColaboradorService(NewBanco(nil), agoraTeste)
	ctx := context.Background()
	if _, err := s.Colaborador(ctx); !errors.Is(err, errBancoFechado) {
		t.Fatalf("Colaborador = %v", err)
	}
	if _, err := s.SalvarColaborador(ctx, Colaborador{Nome: "X"}); !errors.Is(err, errBancoFechado) {
		t.Fatalf("SalvarColaborador = %v", err)
	}
}

// Nome e e-mail do app; o nome vai à planilha em aberto de qualquer cliente
// e ao cabeçalho de novas planilhas (RF33, RN43).
func TestColaborador(t *testing.T) {
	planilhas, banco := novoServico(t)
	s := NewColaboradorService(banco, agoraTeste)
	ctx := context.Background()
	if c, err := s.Colaborador(ctx); err != nil || c != (Colaborador{}) {
		t.Fatalf("banco novo = %+v, %v", c, err)
	}
	aberta, err := planilhas.NovaPlanilha(ctx)
	if err != nil {
		t.Fatal(err)
	}
	salvo, err := s.SalvarColaborador(ctx, Colaborador{Nome: " Fulano ", Email: " fulano@exemplo.test "})
	if err != nil || salvo != (Colaborador{Nome: "Fulano", Email: "fulano@exemplo.test"}) {
		t.Fatalf("salvo = %+v, %v", salvo, err)
	}
	if lido, _ := s.Colaborador(ctx); lido != salvo {
		t.Fatalf("lido = %+v", lido)
	}
	if p := painelDe(t, planilhas, aberta.ID); p.Cabecalho.Colaborador != "Fulano" {
		t.Fatalf("planilha em aberto = %+v", p.Cabecalho)
	}
	if _, err := s.SalvarColaborador(ctx, Colaborador{Nome: "Fulano", Email: "fulano@"}); !errors.Is(err, domain.ErrEmailInvalido) {
		t.Fatalf("e-mail inválido = %v", err)
	}
	if _, err := s.SalvarColaborador(ctx, Colaborador{Nome: " "}); !errors.Is(err, domain.ErrCampoObrigatorio) {
		t.Fatalf("nome vazio = %v", err)
	}
}
