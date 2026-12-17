package app

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/elias-chacon/timesheet/internal/domain"
	"github.com/elias-chacon/timesheet/internal/email"
)

func novoEnvio(t *testing.T) (*EnvioService, *CofreChaveE2E, *[]email.Servidor) {
	t.Helper()
	_, banco := novoServico(t)
	cofre := &CofreChaveE2E{}
	var chamados []email.Servidor
	testar := func(ctx context.Context, s email.Servidor) error {
		chamados = append(chamados, s)
		return TestarSMTPE2E(ctx, s)
	}
	return NewEnvioService(banco, cofre, testar), cofre, &chamados
}

func TestEnvioFechado(t *testing.T) {
	s := NewEnvioService(NewBanco(nil), &CofreChaveE2E{}, TestarSMTPE2E)
	ctx := context.Background()
	if _, err := s.Envio(ctx); !errors.Is(err, errBancoFechado) {
		t.Fatalf("Envio = %v", err)
	}
	if _, err := s.SalvarEnvio(ctx, Envio{}, ""); !errors.Is(err, errBancoFechado) {
		t.Fatalf("SalvarEnvio = %v", err)
	}
	if _, err := s.TestarConexao(ctx, Envio{}, ""); !errors.Is(err, errBancoFechado) {
		t.Fatalf("TestarConexao = %v", err)
	}
}

// Banco novo no cliente de e-mail; SMTP gravado com a senha só no cofre (RF34, RNF15).
func TestSalvarEnvio(t *testing.T) {
	s, cofre, _ := novoEnvio(t)
	ctx := context.Background()
	e, err := s.Envio(ctx)
	if err != nil || e != (Envio{Modo: "cliente", Porta: 587, Seguranca: "starttls"}) {
		t.Fatalf("banco novo = %+v, %v", e, err)
	}
	salvo, err := s.SalvarEnvio(ctx, Envio{Modo: "smtp", Servidor: "SMTP.exemplo.test", Seguranca: "tls"}, "segredo")
	if err != nil || salvo.Servidor != "smtp.exemplo.test" || salvo.Porta != 465 || !salvo.SenhaSalva {
		t.Fatalf("salvo = %+v, %v", salvo, err)
	}
	if senha, _ := cofre.Ler(); senha != "segredo" {
		t.Fatal("senha deveria estar no cofre")
	}
	// Senha vazia mantém a salva.
	if salvo, _ := s.SalvarEnvio(ctx, salvo, ""); !salvo.SenhaSalva {
		t.Fatal("senha vazia não pode apagar a salva")
	}
	if _, err := s.SalvarEnvio(ctx, Envio{Modo: "smtp"}, ""); !errors.Is(err, domain.ErrEnvioInvalido) {
		t.Fatalf("sem servidor = %v", err)
	}
	removido, err := s.RemoverSenha(ctx)
	if err != nil || removido.SenhaSalva || removido.Servidor != "smtp.exemplo.test" {
		t.Fatalf("removido = %+v, %v", removido, err)
	}
}

func TestTestarConexaoSMTP(t *testing.T) {
	s, cofre, chamados := novoEnvio(t)
	ctx := context.Background()
	base := Envio{Servidor: "smtp.exemplo.test"}
	if _, err := s.TestarConexao(ctx, base, SenhaSMTPE2E); err == nil || !strings.Contains(err.Error(), "usuário ou o e-mail") {
		t.Fatalf("sem usuário = %v", err)
	}
	nomearColaboradorEmail(t, s.banco, "fulano@exemplo.test")
	if _, err := s.TestarConexao(ctx, base, ""); err == nil || !strings.Contains(err.Error(), "senha") {
		t.Fatalf("sem senha = %v", err)
	}
	if r, err := s.TestarConexao(ctx, base, SenhaSMTPE2E); err != nil || r != "Conectado" {
		t.Fatalf("certa = %q, %v", r, err)
	}
	if u := (*chamados)[0]; u.Usuario != "fulano@exemplo.test" || u.Porta != 587 || u.Seguranca != "starttls" {
		t.Fatalf("servidor testado = %+v", u)
	}
	// Senha salva serve quando o campo vem vazio; nada é gravado pelo teste.
	_ = cofre.Gravar(SenhaSMTPE2E)
	if _, err := s.TestarConexao(ctx, Envio{Servidor: "smtp.exemplo.test", Usuario: "outro"}, ""); err != nil {
		t.Fatalf("senha salva = %v", err)
	}
	if e, _ := s.Envio(ctx); e.Servidor != "" || e.Modo != "cliente" {
		t.Fatalf("testar não grava: %+v", e)
	}
	casos := map[string]struct {
		e     Envio
		senha string
	}{
		"Usuário ou senha inválidos": {base, "errada"},
		"Servidor SMTP sem resposta": {Envio{Servidor: "fora.exemplo.test"}, "x"},
		"configuração de envio":      {Envio{Servidor: "x:1"}, "x"},
	}
	for quer, c := range casos {
		if _, err := s.TestarConexao(ctx, c.e, c.senha); err == nil || !strings.Contains(err.Error(), quer) {
			t.Errorf("%s: %v", quer, err)
		}
	}
	for err, quer := range map[error]string{
		email.ErrCifra:                           "conexão cifrada",
		errors.New("falha no SMTP: 421 ocupado"): "421 ocupado",
	} {
		s.testar = func(context.Context, email.Servidor) error { return err }
		if _, e := s.TestarConexao(ctx, base, "x"); e == nil || !strings.Contains(e.Error(), quer) || strings.HasPrefix(e.Error(), "falha no SMTP") {
			t.Errorf("%v: %v", err, e)
		}
	}
}

func nomearColaboradorEmail(t *testing.T, banco *Banco, emailColaborador string) {
	t.Helper()
	if _, err := NewColaboradorService(banco, agoraTeste).SalvarColaborador(context.Background(),
		Colaborador{Nome: "Fulano", Email: emailColaborador}); err != nil {
		t.Fatal(err)
	}
}
