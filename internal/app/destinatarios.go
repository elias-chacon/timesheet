package app

import (
	"context"
	"errors"

	"github.com/elias-chacon/timesheet/internal/domain"
	"github.com/elias-chacon/timesheet/internal/store"
)

// ErrEmailRepetido indica e-mail já cadastrado em outro destinatário (RF08).
var ErrEmailRepetido = errors.New("e-mail já cadastrado")

// Destinatario é uma linha de Editar > Destinatários (RF07, RF08).
type Destinatario struct {
	ID        int64  `json:"id"` // 0 = novo
	Nome      string `json:"nome"`
	Email     string `json:"email"`
	Principal bool   `json:"principal"`
}

// DestinatarioService mantém o cadastro de destinatários (envio futuro, DT-06).
type DestinatarioService struct {
	banco *Banco
}

// NewDestinatarioService cria o serviço.
func NewDestinatarioService(banco *Banco) *DestinatarioService {
	return &DestinatarioService{banco: banco}
}

// Destinatarios lista principais primeiro e depois por nome (RF07).
func (s *DestinatarioService) Destinatarios(ctx context.Context) ([]Destinatario, error) {
	st, err := s.banco.store()
	if err != nil {
		return nil, err
	}
	lista, err := st.Destinatarios(ctx)
	if err != nil {
		return nil, err
	}
	saida := make([]Destinatario, 0, len(lista))
	for _, d := range lista {
		saida = append(saida, Destinatario{ID: d.ID, Nome: d.Nome, Email: d.Email, Principal: d.Principal})
	}
	return saida, nil
}

// SalvarDestinatario valida, insere (ID 0) ou atualiza e devolve o gravado.
// E-mail inválido ou repetido (sem diferenciar maiúsculas) é recusado (RF08).
func (s *DestinatarioService) SalvarDestinatario(ctx context.Context, d Destinatario) (Destinatario, error) {
	st, err := s.banco.store()
	if err != nil {
		return Destinatario{}, err
	}
	pronto, err := domain.PrepararDestinatario(domain.Destinatario{ID: d.ID, Nome: d.Nome, Email: d.Email, Principal: d.Principal})
	if err != nil {
		return Destinatario{}, err
	}
	id, err := st.SalvarDestinatario(ctx, pronto)
	if errors.Is(err, store.ErrDuplicado) {
		return Destinatario{}, ErrEmailRepetido
	}
	if err != nil {
		return Destinatario{}, err
	}
	return Destinatario{ID: id, Nome: pronto.Nome, Email: pronto.Email, Principal: pronto.Principal}, nil
}

// ExcluirDestinatario remove o destinatário.
func (s *DestinatarioService) ExcluirDestinatario(ctx context.Context, id int64) error {
	st, err := s.banco.store()
	if err != nil {
		return err
	}
	return st.ExcluirDestinatario(ctx, id)
}
