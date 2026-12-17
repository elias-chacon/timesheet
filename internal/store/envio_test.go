package store

import (
	"errors"
	"testing"
	"time"

	"github.com/elias-chacon/timesheet/internal/domain"
)

func TestMarcarEnviada(t *testing.T) {
	s, _ := abrir(t)
	id, err := s.CriarPlanilha(ctx, planilha("2026-11-16", "2026-12-15"), nil)
	if err != nil {
		t.Fatal(err)
	}
	p, _ := s.Planilha(ctx, id)
	if !p.EnviadaEm.IsZero() || p.EnviadaPara != "" {
		t.Fatalf("planilha nova não é enviada: %+v", p)
	}
	em := time.Date(2026, 12, 16, 9, 10, 0, 0, time.FixedZone("BRT", -3*3600))
	if err := s.MarcarEnviada(ctx, id, "ana@exemplo.test", em); err != nil {
		t.Fatal(err)
	}
	// Reenviar atualiza os dois (RN49).
	depois := em.Add(time.Hour)
	if err := s.MarcarEnviada(ctx, id, "bia@exemplo.test", depois); err != nil {
		t.Fatal(err)
	}
	lista, _ := s.Planilhas(ctx)
	if len(lista) != 1 || !lista[0].EnviadaEm.Equal(depois) || lista[0].EnviadaPara != "bia@exemplo.test" {
		t.Fatalf("enviada = %+v", lista)
	}
	// Outro cliente não marca planilha que não é dele (RN27).
	outro, err := s.CriarCliente(ctx, "XYZ", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DoCliente(outro).MarcarEnviada(ctx, id, "x@exemplo.test", em); !errors.Is(err, ErrNaoEncontrado) {
		t.Errorf("outro cliente = %v", err)
	}
}

func TestDestinatariosDoCliente(t *testing.T) {
	s, _ := abrir(t)
	cli := s.Cliente()
	outro, err := s.CriarCliente(ctx, "XYZ", 0)
	if err != nil {
		t.Fatal(err)
	}
	salvar := func(nome, email string, v ...domain.VinculoDestinatario) {
		t.Helper()
		if _, err := s.SalvarDestinatario(ctx, domain.Destinatario{Nome: nome, Email: email, Clientes: v}); err != nil {
			t.Fatal(err)
		}
	}
	salvar("Bia", "bia@exemplo.test", domain.VinculoDestinatario{ClienteID: cli})
	salvar("Caio", "caio@exemplo.test", domain.VinculoDestinatario{ClienteID: cli, Principal: true},
		domain.VinculoDestinatario{ClienteID: outro})
	salvar("Ana", "ana@exemplo.test", domain.VinculoDestinatario{ClienteID: cli})
	salvar("Davi", "davi@exemplo.test", domain.VinculoDestinatario{ClienteID: outro, Principal: true})

	lista, err := s.DestinatariosDoCliente(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var nomes []string
	for _, d := range lista {
		nomes = append(nomes, d.Nome)
	}
	if len(lista) != 3 || nomes[0] != "Caio" || nomes[1] != "Ana" || nomes[2] != "Bia" ||
		!lista[0].Clientes[0].Principal || lista[1].Clientes[0].Principal {
		t.Fatalf("destinatários = %+v", lista)
	}
	vazio, err := s.DoCliente(999).DestinatariosDoCliente(ctx)
	if err != nil || len(vazio) != 0 {
		t.Errorf("cliente sem destinatários = %v, %v", vazio, err)
	}
}
