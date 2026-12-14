package app

import (
	"context"
	"errors"
	"fmt"

	"github.com/elias-chacon/timesheet/internal/domain"
	"github.com/elias-chacon/timesheet/internal/store"
)

var (
	// ErrClienteRepetido indica nome de cliente já usado, ignorando maiúsculas (RN27).
	ErrClienteRepetido = errors.New("já existe um cliente com esse nome")
	// ErrUltimoCliente indica tentativa de excluir o único cliente (RN27).
	ErrUltimoCliente = errors.New("o Timesheet precisa de ao menos um cliente: inclua outro antes de excluir este")
)

// Cliente é uma linha de Configurações > Clientes (RF21).
type Cliente struct {
	ID        int64  `json:"id"`
	Nome      string `json:"nome"`
	Planilhas int    `json:"planilhas"` // para a confirmação de excluir
}

// Clientes é a lista com o cliente selecionado (RF21).
type Clientes struct {
	Clientes    []Cliente `json:"clientes"`
	Selecionado int64     `json:"selecionado"`
}

// ClienteService mantém os clientes e qual está selecionado (RF21, RN27).
// Trocar de cliente muda o que todos os outros serviços leem e gravam.
type ClienteService struct {
	banco *Banco
	jira  *JiraService // excluir apaga o token do cliente; nil nos testes sem Jira
}

// NewClienteService cria o serviço.
func NewClienteService(banco *Banco, jira *JiraService) *ClienteService {
	return &ClienteService{banco: banco, jira: jira}
}

// Clientes lista por nome, com quantas planilhas cada um tem.
func (s *ClienteService) Clientes(ctx context.Context) (Clientes, error) {
	st, err := s.banco.global()
	if err != nil {
		return Clientes{}, err
	}
	lista, err := st.Clientes(ctx)
	if err != nil {
		return Clientes{}, err
	}
	r := Clientes{Clientes: make([]Cliente, 0, len(lista)), Selecionado: s.banco.clienteSelecionado()}
	for _, c := range lista {
		n, err := st.PlanilhasDoCliente(ctx, c.ID)
		if err != nil {
			return Clientes{}, err
		}
		r.Clientes = append(r.Clientes, Cliente{ID: c.ID, Nome: c.Nome, Planilhas: n})
	}
	return r, nil
}

// Selecionar troca o cliente da sessão e lembra a escolha; a tela recarrega
// tudo depois (RF21). Com Jira ligado, consulta as tasks do novo cliente.
func (s *ClienteService) Selecionar(ctx context.Context, id int64) (Clientes, error) {
	if err := s.banco.selecionarCliente(ctx, id); err != nil {
		return Clientes{}, err
	}
	if s.jira != nil {
		s.jira.AtualizarEmSegundoPlano()
	}
	return s.Clientes(ctx)
}

// Criar inclui o cliente, com cópia do padrão da planilha do selecionado
// (copiarPadrao) ou com o padrão em branco (RN27), e devolve o ID. Não troca
// o selecionado.
func (s *ClienteService) Criar(ctx context.Context, nome string, copiarPadrao bool) (int64, error) {
	nome, err := domain.PrepararNomeCliente(nome)
	if err != nil {
		return 0, err
	}
	st, err := s.banco.global()
	if err != nil {
		return 0, err
	}
	var origem int64
	if copiarPadrao {
		origem = s.banco.clienteSelecionado()
	}
	id, err := st.CriarCliente(ctx, nome, origem)
	if errors.Is(err, store.ErrDuplicado) {
		return 0, ErrClienteRepetido
	}
	return id, err
}

// Renomear troca o nome do cliente.
func (s *ClienteService) Renomear(ctx context.Context, id int64, nome string) error {
	nome, err := domain.PrepararNomeCliente(nome)
	if err != nil {
		return err
	}
	st, err := s.banco.global()
	if err != nil {
		return err
	}
	if err := st.RenomearCliente(ctx, id, nome); errors.Is(err, store.ErrDuplicado) {
		return ErrClienteRepetido
	} else if err != nil {
		return err
	}
	return nil
}

// Excluir apaga o cliente com padrão, planilhas, lançamentos, listas e Jira
// dele, e o token dele no cofre (RN27). Excluir o selecionado seleciona outro.
// A tela pede a confirmação antes, com o número de planilhas.
func (s *ClienteService) Excluir(ctx context.Context, id int64) (Clientes, error) {
	st, err := s.banco.global()
	if err != nil {
		return Clientes{}, err
	}
	if err := st.ExcluirCliente(ctx, id); errors.Is(err, store.ErrUltimoCliente) {
		return Clientes{}, ErrUltimoCliente
	} else if err != nil {
		return Clientes{}, err
	}
	if s.banco.clienteSelecionado() == id {
		if err := s.banco.selecionarCliente(ctx, 0); err != nil {
			return Clientes{}, err
		}
	}
	if s.jira != nil {
		if err := s.jira.EsquecerCliente(id); err != nil {
			// Cliente já excluído: o token que sobrou no cofre não é usado por ninguém.
			return Clientes{}, fmt.Errorf("cliente excluído, mas o token do Jira dele ficou no cofre de senhas: %w", err)
		}
	}
	return s.Clientes(ctx)
}
