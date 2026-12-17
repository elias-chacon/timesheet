package app

import (
	"context"
	"errors"

	"github.com/elias-chacon/timesheet/internal/domain"
	"github.com/elias-chacon/timesheet/internal/store"
)

// ErrModeloRepetido indica nome de modelo já usado (sem diferenciar maiúsculas).
var ErrModeloRepetido = errors.New("já existe um modelo de e-mail com esse nome")

// ModeloEmail é um modelo da aba Colaborador (RF35): o corpo vai e volta com
// as imagens em "data:", para o editor; no banco elas ficam à parte (RN47).
type ModeloEmail struct {
	ID       int64   `json:"id"` // 0 = novo
	Nome     string  `json:"nome"`
	Assunto  string  `json:"assunto"`
	Corpo    string  `json:"corpo"`
	Clientes []int64 `json:"clientes"`
}

// ModeloEmailService mantém os modelos de e-mail, um por cliente (RN46).
type ModeloEmailService struct {
	banco *Banco
}

// NewModeloEmailService cria o serviço.
func NewModeloEmailService(banco *Banco) *ModeloEmailService {
	return &ModeloEmailService{banco: banco}
}

// Modelos lista os modelos por nome, com os clientes amarrados.
func (s *ModeloEmailService) Modelos(ctx context.Context) ([]ModeloEmail, error) {
	st, err := s.banco.global()
	if err != nil {
		return nil, err
	}
	lista, err := st.ModelosEmail(ctx)
	if err != nil {
		return nil, err
	}
	saida := make([]ModeloEmail, 0, len(lista))
	for _, m := range lista {
		saida = append(saida, modeloDe(m))
	}
	return saida, nil
}

// SalvarModelo valida, limpa o HTML, separa as imagens e grava (RF35, RN45,
// RN47). Cliente de outro modelo muda para este (RN46).
func (s *ModeloEmailService) SalvarModelo(ctx context.Context, m ModeloEmail) (ModeloEmail, error) {
	st, err := s.banco.global()
	if err != nil {
		return ModeloEmail{}, err
	}
	pronto, err := domain.PrepararModeloEmail(domain.ModeloEmail{ID: m.ID, Nome: m.Nome, Assunto: m.Assunto,
		Corpo: m.Corpo, Clientes: m.Clientes})
	if err != nil {
		return ModeloEmail{}, err
	}
	id, err := st.SalvarModeloEmail(ctx, pronto)
	switch {
	case errors.Is(err, store.ErrDuplicado):
		return ModeloEmail{}, ErrModeloRepetido
	case errors.Is(err, store.ErrInvalido):
		return ModeloEmail{}, ErrClienteInexistente
	case err != nil:
		return ModeloEmail{}, err
	}
	pronto.ID = id
	return modeloDe(pronto), nil
}

// ExcluirModelo apaga o modelo; os clientes dele ficam sem modelo (RN46).
func (s *ModeloEmailService) ExcluirModelo(ctx context.Context, id int64) error {
	st, err := s.banco.global()
	if err != nil {
		return err
	}
	return st.ExcluirModeloEmail(ctx, id)
}

func modeloDe(m domain.ModeloEmail) ModeloEmail {
	clientes := m.Clientes
	if clientes == nil {
		clientes = []int64{}
	}
	return ModeloEmail{ID: m.ID, Nome: m.Nome, Assunto: m.Assunto, Corpo: domain.CorpoComDataURLs(m.Corpo, m.Imagens),
		Clientes: clientes}
}
