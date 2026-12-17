package app

import (
	"context"
	"errors"
	"testing"

	"github.com/elias-chacon/timesheet/internal/domain"
	"github.com/elias-chacon/timesheet/internal/store"
)

func TestDestinatariosFechado(t *testing.T) {
	s := NewDestinatarioService(NewBanco(nil))
	ctx := context.Background()
	if _, err := s.Destinatarios(ctx); !errors.Is(err, errBancoFechado) {
		t.Fatalf("Destinatarios = %v", err)
	}
	if _, err := s.SalvarDestinatario(ctx, Destinatario{}); !errors.Is(err, errBancoFechado) {
		t.Fatalf("SalvarDestinatario = %v", err)
	}
	if err := s.ExcluirDestinatario(ctx, 1); !errors.Is(err, errBancoFechado) {
		t.Fatalf("ExcluirDestinatario = %v", err)
	}
}

func TestDestinatarios(t *testing.T) {
	_, banco := novoServico(t)
	s := NewDestinatarioService(banco)
	clientes := NewClienteService(banco, nil)
	ctx := context.Background()
	beta, err := clientes.Criar(ctx, "Beta", false)
	if err != nil {
		t.Fatal(err)
	}
	um := int64(1)

	if lista, err := s.Destinatarios(ctx); err != nil || lista == nil || len(lista) != 0 {
		t.Fatalf("lista inicial = %v, %v (vazia, não nil)", lista, err)
	}
	gestor, err := s.SalvarDestinatario(ctx, Destinatario{Nome: " Gestor ", Email: " gestor@empresa.com "})
	if err != nil || gestor.ID == 0 || gestor.Nome != "Gestor" || gestor.Email != "gestor@empresa.com" ||
		gestor.Clientes == nil || len(gestor.Clientes) != 0 {
		t.Fatalf("inserido sem cliente = %+v, %v", gestor, err)
	}
	ana, err := s.SalvarDestinatario(ctx, Destinatario{Nome: "Ana", Email: "ana@empresa.com",
		Clientes: []VinculoDestinatario{{ClienteID: um, Principal: true}, {ClienteID: beta}, {ClienteID: um}}})
	if err != nil || len(ana.Clientes) != 2 || ana.Clientes[0] != (VinculoDestinatario{ClienteID: um, Principal: true}) {
		t.Fatalf("Ana = %+v, %v (cliente repetido some)", ana, err)
	}
	lista, _ := s.Destinatarios(ctx)
	if len(lista) != 2 || lista[0].Nome != "Ana" || len(lista[0].Clientes) != 2 || lista[1].Nome != "Gestor" {
		t.Fatalf("por nome: %+v", lista)
	}
	// A lista não depende do cliente selecionado.
	if _, err := clientes.Selecionar(ctx, beta); err != nil {
		t.Fatal(err)
	}
	if outra, _ := s.Destinatarios(ctx); len(outra) != 2 {
		t.Fatalf("com Beta selecionado: %+v", outra)
	}

	gestor.Nome, gestor.Clientes = "Gestora", []VinculoDestinatario{{ClienteID: beta, Principal: true}}
	if editado, err := s.SalvarDestinatario(ctx, gestor); err != nil || editado.ID != gestor.ID ||
		len(editado.Clientes) != 1 || !editado.Clientes[0].Principal {
		t.Fatalf("editado = %+v, %v", editado, err)
	}

	if _, err := s.SalvarDestinatario(ctx, Destinatario{Nome: "Outro", Email: "GESTOR@empresa.com"}); !errors.Is(err, ErrEmailRepetido) {
		t.Fatalf("e-mail repetido = %v", err)
	}
	if _, err := s.SalvarDestinatario(ctx, Destinatario{Nome: "Outro", Email: "gestor"}); !errors.Is(err, domain.ErrEmailInvalido) {
		t.Fatalf("e-mail inválido = %v", err)
	}
	if _, err := s.SalvarDestinatario(ctx, Destinatario{Nome: "Outro", Email: "o@empresa.com",
		Clientes: []VinculoDestinatario{{ClienteID: 999}}}); !errors.Is(err, ErrClienteInexistente) {
		t.Fatalf("cliente inexistente = %v", err)
	}
	if _, err := s.SalvarDestinatario(ctx, Destinatario{ID: 999, Nome: "X", Email: "x@y.com"}); !errors.Is(err, store.ErrNaoEncontrado) {
		t.Fatalf("editar inexistente = %v", err)
	}

	if err := s.ExcluirDestinatario(ctx, gestor.ID); err != nil {
		t.Fatal(err)
	}
	if lista, _ := s.Destinatarios(ctx); len(lista) != 1 {
		t.Fatalf("após excluir = %+v", lista)
	}
	if err := s.ExcluirDestinatario(ctx, gestor.ID); !errors.Is(err, store.ErrNaoEncontrado) {
		t.Fatalf("excluir de novo = %v", err)
	}
}
