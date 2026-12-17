package app

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"github.com/elias-chacon/timesheet/internal/domain"
)

func TestModelosEmailFechado(t *testing.T) {
	s := NewModeloEmailService(NewBanco(nil))
	ctx := context.Background()
	if _, err := s.Modelos(ctx); !errors.Is(err, errBancoFechado) {
		t.Fatalf("Modelos = %v", err)
	}
	if _, err := s.SalvarModelo(ctx, ModeloEmail{}); !errors.Is(err, errBancoFechado) {
		t.Fatalf("SalvarModelo = %v", err)
	}
	if err := s.ExcluirModelo(ctx, 1); !errors.Is(err, errBancoFechado) {
		t.Fatalf("ExcluirModelo = %v", err)
	}
}

// Modelo com imagem: grava separado e volta em data: para o editor (RF35, RN47).
func TestSalvarModeloEmail(t *testing.T) {
	_, banco := novoServico(t)
	s := NewModeloEmailService(banco)
	ctx := context.Background()
	lista, err := s.Modelos(ctx)
	if err != nil || len(lista) != 1 || lista[0].Nome != "Padrão" || len(lista[0].Clientes) != 1 {
		t.Fatalf("banco novo = %+v, %v", lista, err)
	}
	png := "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte("\x89PNG\r\n\x1a\nx"))
	salvo, err := s.SalvarModelo(ctx, ModeloEmail{Nome: "Logo", Assunto: "TS {fim:mm/aaaa}",
		Corpo: `<p>Oi</p><img src="` + png + `"><script>x</script>`, Clientes: []int64{1}})
	if err != nil || salvo.ID == 0 || !strings.Contains(salvo.Corpo, png) || strings.Contains(salvo.Corpo, "script") {
		t.Fatalf("salvo = %+v, %v", salvo, err)
	}
	lista, _ = s.Modelos(ctx)
	if len(lista) != 2 || lista[0].Nome != "Logo" || !strings.Contains(lista[0].Corpo, png) || len(lista[1].Clientes) != 0 {
		t.Fatalf("lista = %+v", lista)
	}
	if _, err := s.SalvarModelo(ctx, ModeloEmail{Nome: "LOGO", Assunto: "a", Corpo: "c"}); !errors.Is(err, ErrModeloRepetido) {
		t.Fatalf("repetido = %v", err)
	}
	if _, err := s.SalvarModelo(ctx, ModeloEmail{Nome: "X", Assunto: "a", Corpo: "c", Clientes: []int64{99}}); !errors.Is(err, ErrClienteInexistente) {
		t.Fatalf("cliente inexistente = %v", err)
	}
	if _, err := s.SalvarModelo(ctx, ModeloEmail{Nome: "X", Assunto: "{nada}", Corpo: "c"}); !errors.Is(err, domain.ErrModeloEmail) {
		t.Fatalf("campo ruim = %v", err)
	}
	if err := s.ExcluirModelo(ctx, salvo.ID); err != nil {
		t.Fatal(err)
	}
}

// Prévia com o colaborador, o nome do xlsx da RN30 e o período (RN45).
func TestPreviaEmail(t *testing.T) {
	exp, _, _, _, _ := novaExportacao(t)
	ctx := context.Background()
	p, err := exp.PreviaEmail(ctx, " TS  {inicio:dd/mm/aaaa}\n", `<p>De {nome-colaborador}: {nome-arquivo}</p><script>x</script>`)
	if err != nil {
		t.Fatal(err)
	}
	if p.Assunto != "TS 16/10/2026" || !strings.Contains(p.Corpo, "De Fulano de Tal: timesheet-2026-10-16-ate-11-15") ||
		strings.Contains(p.Corpo, "script") {
		t.Fatalf("prévia = %+v", p)
	}
	if _, err := exp.PreviaEmail(ctx, "{x}", "c"); err == nil || !strings.HasPrefix(err.Error(), "assunto: ") {
		t.Fatalf("assunto ruim = %v", err)
	}
	if _, err := exp.PreviaEmail(ctx, "a", "{x}"); err == nil || !strings.HasPrefix(err.Error(), "corpo: ") {
		t.Fatalf("corpo ruim = %v", err)
	}
	if _, err := NewExportacaoService(NewBanco(nil), nil, nil, nil, nil).PreviaEmail(ctx, "a", "b"); !errors.Is(err, errBancoFechado) {
		t.Fatalf("fechado = %v", err)
	}
}
