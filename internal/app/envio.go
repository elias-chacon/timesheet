package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/elias-chacon/timesheet/internal/domain"
	"github.com/elias-chacon/timesheet/internal/email"
)

// Envio é o "Como enviar" da aba Colaborador (RF34): a senha nunca volta do Go.
type Envio struct {
	Modo       string `json:"modo"` // cliente ou smtp
	Servidor   string `json:"servidor"`
	Porta      int    `json:"porta"`
	Seguranca  string `json:"seguranca"` // starttls ou tls
	Usuario    string `json:"usuario"`   // vazio = e-mail do colaborador
	SenhaSalva bool   `json:"senhaSalva"`
}

// TestarSMTP conecta e faz login sem enviar (email.Testar; dublê no e2e).
type TestarSMTP func(context.Context, email.Servidor) error

// EnvioService mantém o modo de envio e a senha do SMTP no cofre (RF34, RNF15).
type EnvioService struct {
	banco  *Banco
	cofre  CofreChave
	testar TestarSMTP
	salvar sync.Mutex
}

// NewEnvioService cria o serviço; cofre guarda só a senha do SMTP.
func NewEnvioService(banco *Banco, cofre CofreChave, testar TestarSMTP) *EnvioService {
	return &EnvioService{banco: banco, cofre: cofre, testar: testar}
}

// Envio lê o modo, o servidor e se há senha salva.
func (s *EnvioService) Envio(ctx context.Context) (Envio, error) {
	st, err := s.banco.global()
	if err != nil {
		return Envio{}, err
	}
	c, err := st.Envio(ctx)
	if err != nil {
		return Envio{}, err
	}
	senha, err := s.cofre.Ler()
	if err != nil {
		return Envio{}, fmt.Errorf("não foi possível ler o cofre de senhas: %w", err)
	}
	return Envio{Modo: c.Modo, Servidor: c.Servidor, Porta: c.Porta, Seguranca: c.Seguranca, Usuario: c.Usuario,
		SenhaSalva: senha != ""}, nil
}

// SalvarEnvio valida e grava; senha nova vai ao cofre (vazia = manter a salva).
func (s *EnvioService) SalvarEnvio(ctx context.Context, e Envio, senha string) (Envio, error) {
	s.salvar.Lock()
	defer s.salvar.Unlock()
	st, err := s.banco.global()
	if err != nil {
		return Envio{}, err
	}
	pronto, err := domain.PrepararEnvio(configDe(e))
	if err != nil {
		return Envio{}, err
	}
	if err := st.SalvarEnvio(ctx, pronto); err != nil {
		return Envio{}, err
	}
	if senha != "" {
		if err := s.cofre.Gravar(senha); err != nil {
			return Envio{}, fmt.Errorf("não foi possível gravar a senha no cofre de senhas: %w", err)
		}
	}
	return s.Envio(ctx)
}

// RemoverSenha apaga a senha do SMTP do cofre.
func (s *EnvioService) RemoverSenha(ctx context.Context) (Envio, error) {
	s.salvar.Lock()
	defer s.salvar.Unlock()
	if err := s.cofre.Apagar(); err != nil {
		return Envio{}, fmt.Errorf("não foi possível apagar a senha do cofre de senhas: %w", err)
	}
	return s.Envio(ctx)
}

// TestarConexao confere servidor, usuário e senha digitados (senha vazia = a
// salva) sem gravar nem enviar (RF34). Devolve "Conectado" ou o motivo.
func (s *EnvioService) TestarConexao(ctx context.Context, e Envio, senha string) (string, error) {
	st, err := s.banco.global()
	if err != nil {
		return "", err
	}
	e.Modo = domain.EnvioSMTP
	pronto, err := domain.PrepararEnvio(configDe(e))
	if err != nil {
		return "", err
	}
	if pronto.Usuario == "" {
		c, err := st.Colaborador(ctx)
		if err != nil {
			return "", err
		}
		pronto.Usuario = c.Email
	}
	if pronto.Usuario == "" {
		return "", errors.New("Informe o usuário ou o e-mail do colaborador")
	}
	if senha == "" {
		if senha, err = s.cofre.Ler(); err != nil {
			return "", fmt.Errorf("não foi possível ler o cofre de senhas: %w", err)
		}
	}
	if senha == "" {
		return "", errors.New("Informe a senha do SMTP")
	}
	ctx, cancelar := context.WithTimeout(ctx, email.TempoLimite)
	defer cancelar()
	err = s.testar(ctx, email.Servidor{Host: pronto.Servidor, Porta: pronto.Porta, Seguranca: pronto.Seguranca,
		Usuario: pronto.Usuario, Senha: senha})
	switch {
	case err == nil:
		return "Conectado", nil
	case errors.Is(err, email.ErrAutenticacao):
		return "", errors.New("Usuário ou senha inválidos")
	case errors.Is(err, email.ErrCifra):
		return "", errors.New("O servidor não aceitou conexão cifrada (confira a segurança e a porta)")
	case errors.Is(err, email.ErrSemResposta):
		return "", errors.New("Servidor SMTP sem resposta (confira o nome, a porta e a rede)")
	}
	return "", errors.New(strings.TrimPrefix(err.Error(), "falha no SMTP: "))
}

func configDe(e Envio) domain.ConfigEnvio {
	return domain.ConfigEnvio{Modo: e.Modo, Servidor: e.Servidor, Porta: e.Porta, Seguranca: e.Seguranca, Usuario: e.Usuario}
}

// SenhaSMTPE2E é a única senha que o dublê do SMTP aceita no e2e.
const SenhaSMTPE2E = "senha-smtp-e2e"

// TestarSMTPE2E imita o servidor no e2e, sem rede (RNF16): só aceita
// SenhaSMTPE2E; o servidor "fora.exemplo.test" não responde.
func TestarSMTPE2E(_ context.Context, s email.Servidor) error {
	switch {
	case s.Host == "fora.exemplo.test":
		return email.ErrSemResposta
	case s.Senha != SenhaSMTPE2E:
		return email.ErrAutenticacao
	}
	return nil
}
