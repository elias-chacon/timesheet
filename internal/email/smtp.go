// Package email fala com o servidor SMTP do colaborador (RF34, RNF15): só
// conexão cifrada (STARTTLS obrigatório ou SSL/TLS), tempo limite de 30 s e
// erros curtos, sem a senha.
package email

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/textproto"
	"strings"
	"time"

	mail "github.com/wneessen/go-mail"
)

// Segurança da conexão (RNF15): sem opção em texto puro.
const (
	STARTTLS = "starttls"
	TLS      = "tls"
)

// TempoLimite de cada conexão ou envio (RNF16).
const TempoLimite = 30 * time.Second

var (
	// ErrAutenticacao é a recusa de usuário ou senha (selo "Usuário ou senha inválidos").
	ErrAutenticacao = errors.New("usuário ou senha inválidos")
	// ErrSemResposta é falha de rede, nome do servidor ou tempo esgotado.
	ErrSemResposta = errors.New("servidor SMTP sem resposta")
	// ErrCifra é a conexão cifrada recusada (sem STARTTLS, certificado inválido).
	ErrCifra = errors.New("o servidor não aceitou conexão cifrada")
)

// Servidor é o SMTP do colaborador com a senha lida do cofre.
type Servidor struct {
	Host      string
	Porta     int
	Seguranca string
	Usuario   string
	Senha     string
	// tlsConfig troca a verificação do certificado nos testes (CA própria).
	tlsConfig *tls.Config
}

func (s Servidor) cliente() (*mail.Client, error) {
	cfg := s.tlsConfig
	if cfg == nil {
		cfg = &tls.Config{ServerName: s.Host, MinVersion: tls.VersionTLS12}
	}
	opcoes := []mail.Option{
		mail.WithTimeout(TempoLimite),
		mail.WithTLSPolicy(mail.TLSMandatory),
		mail.WithTLSConfig(cfg),
		mail.WithSMTPAuth(mail.SMTPAuthAutoDiscover),
		mail.WithUsername(s.Usuario),
		mail.WithPassword(s.Senha),
	}
	if s.Seguranca == TLS {
		opcoes = append(opcoes, mail.WithSSL())
	}
	opcoes = append(opcoes, mail.WithPort(s.Porta))
	return mail.NewClient(s.Host, opcoes...)
}

// Testar conecta, cifra e faz login, sem enviar nada (RF34).
func Testar(ctx context.Context, s Servidor) error {
	c, err := s.cliente()
	if err != nil {
		return fmt.Errorf("configuração do SMTP: %w", err)
	}
	if err := c.DialWithContext(ctx); err != nil {
		return classificar(err)
	}
	_ = c.Close()
	return nil
}

// classificar traduz o erro da biblioteca para os do app, sem detalhes que
// possam levar a senha (a biblioteca não registra dados de AUTH).
func classificar(err error) error {
	var proto *textproto.Error
	var rede net.Error
	var cert *tls.CertificateVerificationError
	texto := strings.ToLower(err.Error())
	switch {
	case errors.As(err, &proto) && (proto.Code == 535 || proto.Code == 534 || proto.Code == 530):
		return ErrAutenticacao
	case strings.Contains(texto, "smtp auth failed"):
		return ErrAutenticacao
	case errors.As(err, &cert), strings.Contains(texto, "starttls"), strings.Contains(texto, "tls:"),
		strings.Contains(texto, "x509"):
		return ErrCifra
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled), errors.As(err, &rede):
		return ErrSemResposta
	default:
		return fmt.Errorf("falha no SMTP: %s", primeiraLinha(err.Error()))
	}
}

func primeiraLinha(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if len(s) > 200 {
		s = s[:200]
	}
	return s
}
