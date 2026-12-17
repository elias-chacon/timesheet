package domain

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// Como enviar o timesheet (RF34, RN50).
const (
	EnvioCliente = "cliente" // abre o .eml no cliente de e-mail do computador
	EnvioSMTP    = "smtp"
)

// Segurança do SMTP (RNF15): sempre cifrado.
const (
	SegurancaSTARTTLS = "starttls"
	SegurancaTLS      = "tls"
)

// ErrEnvioInvalido recusa a configuração de envio, com o motivo.
var ErrEnvioInvalido = errors.New("configuração de envio inválida")

// ConfigEnvio é o "Como enviar" da aba Colaborador (RF34); a senha fica no cofre.
type ConfigEnvio struct {
	Modo      string
	Servidor  string
	Porta     int
	Seguranca string
	Usuario   string // vazio = e-mail do colaborador
}

// PortaPadrao é a porta usual de cada segurança: 587 (STARTTLS) e 465 (SSL/TLS).
func PortaPadrao(seguranca string) int {
	if seguranca == SegurancaTLS {
		return 465
	}
	return 587
}

// PrepararEnvio normaliza e valida (RF34). Os campos do SMTP são guardados
// mesmo no modo cliente (trocar de volta não perde o que foi digitado), mas só
// são exigidos no modo SMTP.
func PrepararEnvio(c ConfigEnvio) (ConfigEnvio, error) {
	c.Modo = strings.TrimSpace(c.Modo)
	if c.Modo == "" {
		c.Modo = EnvioCliente
	}
	if c.Modo != EnvioCliente && c.Modo != EnvioSMTP {
		return ConfigEnvio{}, fmt.Errorf("%w: modo %q", ErrEnvioInvalido, c.Modo)
	}
	c.Servidor = strings.ToLower(strings.TrimSpace(c.Servidor))
	c.Usuario = strings.TrimSpace(c.Usuario)
	c.Seguranca = strings.TrimSpace(c.Seguranca)
	if c.Seguranca == "" {
		c.Seguranca = SegurancaSTARTTLS
	}
	if c.Seguranca != SegurancaSTARTTLS && c.Seguranca != SegurancaTLS {
		return ConfigEnvio{}, fmt.Errorf("%w: segurança %q", ErrEnvioInvalido, c.Seguranca)
	}
	if c.Porta == 0 {
		c.Porta = PortaPadrao(c.Seguranca)
	}
	if c.Porta < 1 || c.Porta > 65535 {
		return ConfigEnvio{}, fmt.Errorf("%w: porta %d (1 a 65535)", ErrEnvioInvalido, c.Porta)
	}
	if utf8.RuneCountInString(c.Usuario) > 254 {
		return ConfigEnvio{}, fmt.Errorf("%w: usuário com mais de 254 caracteres", ErrEnvioInvalido)
	}
	if c.Servidor != "" && !servidorValido(c.Servidor) {
		return ConfigEnvio{}, fmt.Errorf("%w: servidor %q (só o nome, ex.: smtp.exemplo.test)", ErrEnvioInvalido, c.Servidor)
	}
	if c.Modo == EnvioSMTP && c.Servidor == "" {
		return ConfigEnvio{}, fmt.Errorf("%w: informe o servidor SMTP", ErrEnvioInvalido)
	}
	return c, nil
}

// servidorValido aceita nome ou IP, sem esquema, porta, caminho nem espaço.
func servidorValido(s string) bool {
	if len(s) > 253 || strings.ContainsAny(s, " /:@\\?#") {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '.' || r == '-') {
			return false
		}
	}
	return !strings.HasPrefix(s, ".") && !strings.HasSuffix(s, ".") && !strings.Contains(s, "..")
}
