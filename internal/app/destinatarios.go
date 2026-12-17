package app

import (
	"context"
	"errors"

	"github.com/elias-chacon/timesheet/internal/domain"
	"github.com/elias-chacon/timesheet/internal/store"
)

// ErrEmailRepetido indica e-mail já cadastrado em outro destinatário (RF08).
var ErrEmailRepetido = errors.New("e-mail já cadastrado")

// ErrClienteInexistente indica vínculo com cliente que não existe mais (DT-24).
var ErrClienteInexistente = errors.New("cliente não encontrado; recarregue a lista")

// Destinatario é uma linha da aba Destinatários de Configurações (RF07, RF08):
// a pessoa e os clientes amarrados a ela (DT-24).
type Destinatario struct {
	ID       int64                 `json:"id"` // 0 = novo
	Nome     string                `json:"nome"`
	Email    string                `json:"email"`
	Clientes []VinculoDestinatario `json:"clientes"`
}

// VinculoDestinatario amarra o destinatário a um cliente; Principal é por
// cliente (RN07).
type VinculoDestinatario struct {
	ClienteID int64 `json:"clienteId"`
	Principal bool  `json:"principal"`
}

// DestinatarioService mantém o cadastro de destinatários (envio futuro, DT-06).
type DestinatarioService struct {
	banco *Banco
}

// NewDestinatarioService cria o serviço.
func NewDestinatarioService(banco *Banco) *DestinatarioService {
	return &DestinatarioService{banco: banco}
}

// Destinatarios lista todos os destinatários do app por nome, cada um com os
// clientes amarrados (RF07). Não depende do cliente selecionado.
func (s *DestinatarioService) Destinatarios(ctx context.Context) ([]Destinatario, error) {
	st, err := s.banco.global()
	if err != nil {
		return nil, err
	}
	lista, err := st.Destinatarios(ctx)
	if err != nil {
		return nil, err
	}
	saida := make([]Destinatario, 0, len(lista))
	for _, d := range lista {
		saida = append(saida, destinatarioDe(d))
	}
	return saida, nil
}

// SalvarDestinatario valida, insere (ID 0) ou atualiza e devolve o gravado,
// trocando os clientes amarrados pelos de d. E-mail inválido ou repetido (sem
// diferenciar maiúsculas) é recusado (RF08); cliente inexistente também.
func (s *DestinatarioService) SalvarDestinatario(ctx context.Context, d Destinatario) (Destinatario, error) {
	st, err := s.banco.global()
	if err != nil {
		return Destinatario{}, err
	}
	vinculos := make([]domain.VinculoDestinatario, 0, len(d.Clientes))
	for _, v := range d.Clientes {
		vinculos = append(vinculos, domain.VinculoDestinatario{ClienteID: v.ClienteID, Principal: v.Principal})
	}
	pronto, err := domain.PrepararDestinatario(domain.Destinatario{ID: d.ID, Nome: d.Nome, Email: d.Email, Clientes: vinculos})
	if err != nil {
		return Destinatario{}, err
	}
	id, err := st.SalvarDestinatario(ctx, pronto)
	if errors.Is(err, store.ErrDuplicado) {
		return Destinatario{}, ErrEmailRepetido
	}
	if errors.Is(err, store.ErrInvalido) {
		return Destinatario{}, ErrClienteInexistente
	}
	if err != nil {
		return Destinatario{}, err
	}
	pronto.ID = id
	return destinatarioDe(pronto), nil
}

// ExcluirDestinatario apaga a pessoa e os vínculos com todos os clientes.
func (s *DestinatarioService) ExcluirDestinatario(ctx context.Context, id int64) error {
	st, err := s.banco.global()
	if err != nil {
		return err
	}
	return st.ExcluirDestinatario(ctx, id)
}

func destinatarioDe(d domain.Destinatario) Destinatario {
	vinculos := make([]VinculoDestinatario, 0, len(d.Clientes))
	for _, v := range d.Clientes {
		vinculos = append(vinculos, VinculoDestinatario{ClienteID: v.ClienteID, Principal: v.Principal})
	}
	return Destinatario{ID: d.ID, Nome: d.Nome, Email: d.Email, Clientes: vinculos}
}
