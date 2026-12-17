package app

import (
	"context"
	"time"

	"github.com/elias-chacon/timesheet/internal/domain"
)

// Colaborador é a aba Colaborador de Configurações (RF33): nome e e-mail da
// pessoa, valem para todos os clientes (RN43).
type Colaborador struct {
	Nome  string `json:"nome"`
	Email string `json:"email"`
}

// ColaboradorService mantém o colaborador do app.
type ColaboradorService struct {
	banco *Banco
	agora func() time.Time
}

// NewColaboradorService cria o serviço; agora define quais planilhas estão em aberto.
func NewColaboradorService(banco *Banco, agora func() time.Time) *ColaboradorService {
	return &ColaboradorService{banco: banco, agora: agora}
}

// Colaborador lê nome e e-mail.
func (s *ColaboradorService) Colaborador(ctx context.Context) (Colaborador, error) {
	st, err := s.banco.global()
	if err != nil {
		return Colaborador{}, err
	}
	c, err := st.Colaborador(ctx)
	if err != nil {
		return Colaborador{}, err
	}
	return Colaborador{Nome: c.Nome, Email: c.Email}, nil
}

// SalvarColaborador valida e grava; o nome vai ao cabeçalho das planilhas em
// aberto de todos os clientes, como o padrão (RN05, RN43).
func (s *ColaboradorService) SalvarColaborador(ctx context.Context, c Colaborador) (Colaborador, error) {
	st, err := s.banco.global()
	if err != nil {
		return Colaborador{}, err
	}
	pronto, err := domain.PrepararColaborador(domain.Colaborador{Nome: c.Nome, Email: c.Email})
	if err != nil {
		return Colaborador{}, err
	}
	if _, err := st.SalvarColaborador(ctx, pronto, domain.Dia(s.agora())); err != nil {
		return Colaborador{}, err
	}
	return Colaborador{Nome: pronto.Nome, Email: pronto.Email}, nil
}
