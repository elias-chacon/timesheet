package domain

import (
	"errors"
	"strings"
	"testing"
)

func TestPrepararEnvio(t *testing.T) {
	c, err := PrepararEnvio(ConfigEnvio{})
	if err != nil || c != (ConfigEnvio{Modo: EnvioCliente, Seguranca: SegurancaSTARTTLS, Porta: 587}) {
		t.Fatalf("vazio = %+v, %v", c, err)
	}
	c, err = PrepararEnvio(ConfigEnvio{Modo: " smtp ", Servidor: " SMTP.Exemplo.test ", Seguranca: "tls", Usuario: " u "})
	if err != nil || c.Servidor != "smtp.exemplo.test" || c.Porta != 465 || c.Usuario != "u" {
		t.Fatalf("smtp = %+v, %v", c, err)
	}
	// Modo cliente guarda o SMTP digitado sem exigir servidor.
	if c, err := PrepararEnvio(ConfigEnvio{Modo: EnvioCliente, Porta: 2525}); err != nil || c.Porta != 2525 {
		t.Fatalf("cliente = %+v, %v", c, err)
	}
	for _, ruim := range []ConfigEnvio{
		{Modo: "pombo"},
		{Modo: EnvioSMTP},
		{Modo: EnvioSMTP, Servidor: "smtp://x.test"},
		{Modo: EnvioSMTP, Servidor: "x.test:587"},
		{Modo: EnvioSMTP, Servidor: "x..test"},
		{Modo: EnvioSMTP, Servidor: ".x.test"},
		{Modo: EnvioSMTP, Servidor: "çá.test"},
		{Modo: EnvioSMTP, Servidor: "x.test", Porta: 70000},
		{Modo: EnvioSMTP, Servidor: "x.test", Seguranca: "nenhuma"},
		{Modo: EnvioSMTP, Servidor: "x.test", Usuario: strings.Repeat("u", 255)},
		{Servidor: strings.Repeat("a", 254)},
	} {
		if _, err := PrepararEnvio(ruim); !errors.Is(err, ErrEnvioInvalido) {
			t.Errorf("%+v: erro = %v", ruim, err)
		}
	}
	if PortaPadrao(SegurancaSTARTTLS) != 587 || PortaPadrao(SegurancaTLS) != 465 {
		t.Fatal("PortaPadrao")
	}
}
