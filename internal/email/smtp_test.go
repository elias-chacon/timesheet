package email

import (
	"context"
	"errors"
	"net"
	"strings"
	"testing"
)

func TestTestarSTARTTLSeTLS(t *testing.T) {
	for _, implicito := range []bool{false, true} {
		_, s := novoSMTP(t, implicito)
		if err := Testar(context.Background(), s); err != nil {
			t.Errorf("implícito=%v: %v", implicito, err)
		}
	}
}

func TestTestarSenhaErrada(t *testing.T) {
	_, s := novoSMTP(t, false)
	s.Senha = "errada"
	if err := Testar(context.Background(), s); !errors.Is(err, ErrAutenticacao) {
		t.Fatalf("erro = %v", err)
	}
	if err := Testar(context.Background(), s); strings.Contains(err.Error(), "errada") {
		t.Fatal("a senha não pode aparecer no erro")
	}
}

// Sem STARTTLS o app não autentica em texto puro (RNF15).
func TestTestarSemCifra(t *testing.T) {
	f, s := novoSMTP(t, false)
	f.semTLS = true
	if err := Testar(context.Background(), s); !errors.Is(err, ErrCifra) {
		t.Fatalf("erro = %v", err)
	}
	// Certificado que o sistema não confia: recusado.
	_, s = novoSMTP(t, true)
	s.tlsConfig = nil
	s.Host = "localhost"
	if err := Testar(context.Background(), s); !errors.Is(err, ErrCifra) {
		t.Fatalf("certificado próprio = %v", err)
	}
}

func TestTestarSemResposta(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	porta := ln.Addr().(*net.TCPAddr).Port
	ln.Close() // porta fechada
	s := Servidor{Host: "127.0.0.1", Porta: porta, Seguranca: STARTTLS, Usuario: "u", Senha: "s"}
	if err := Testar(context.Background(), s); !errors.Is(err, ErrSemResposta) {
		t.Fatalf("erro = %v", err)
	}
	if !strings.Contains(classificar(errors.New("algo\nmais")).Error(), "falha no SMTP: algo") {
		t.Fatal("erro genérico deve levar só a primeira linha")
	}
}
