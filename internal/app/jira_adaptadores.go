package app

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/zalando/go-keyring"

	"github.com/elias-chacon/timesheet/internal/domain"
	"github.com/elias-chacon/timesheet/internal/jira"
)

// Onde o token fica no cofre de senhas do sistema (DT-10): Gerenciador de
// Credenciais no Windows, Secret Service no Linux, Chaveiro no macOS.
const (
	ServicoCofre = "Timesheet"
	ContaCofre   = "jira"
)

// ContaDoCliente é a conta do token do cliente no cofre: o cliente 1 usa a de
// antes dos clientes, para o token já salvo continuar valendo sem migrar (RN29).
func ContaDoCliente(cliente int64) string {
	if cliente == 1 {
		return ContaCofre
	}
	return fmt.Sprintf("%s-cliente-%d", ContaCofre, cliente)
}

// cofreDoSistema é a parte do go-keyring usada aqui.
type cofreDoSistema interface {
	Get(servico, conta string) (string, error)
	Set(servico, conta, segredo string) error
	Delete(servico, conta string) error
}

type goKeyring struct{}

func (goKeyring) Get(s, c string) (string, error) { return keyring.Get(s, c) }
func (goKeyring) Set(s, c, v string) error        { return keyring.Set(s, c, v) }
func (goKeyring) Delete(s, c string) error        { return keyring.Delete(s, c) }

// CofreKeyring guarda o token do Jira de cada cliente no cofre de senhas do sistema (RN20).
type CofreKeyring struct {
	cofre cofreDoSistema
}

// NewCofreKeyring usa o go-keyring.
func NewCofreKeyring() *CofreKeyring { return &CofreKeyring{cofre: goKeyring{}} }

func (c *CofreKeyring) Ler(cliente int64) (string, error) {
	token, err := c.cofre.Get(ServicoCofre, ContaDoCliente(cliente))
	if errors.Is(err, keyring.ErrNotFound) {
		return "", nil
	}
	return token, err
}

func (c *CofreKeyring) Gravar(cliente int64, token string) error {
	return c.cofre.Set(ServicoCofre, ContaDoCliente(cliente), token)
}

func (c *CofreKeyring) Apagar(cliente int64) error {
	if err := c.cofre.Delete(ServicoCofre, ContaDoCliente(cliente)); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return err
	}
	return nil
}

// CofreE2E guarda os tokens em memória: o e2e não grava no cofre do usuário (DT-14).
type CofreE2E struct {
	mu     sync.Mutex
	tokens map[int64]string
}

func (c *CofreE2E) Ler(cliente int64) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.tokens[cliente], nil
}

func (c *CofreE2E) Gravar(cliente int64, t string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.tokens == nil {
		c.tokens = map[int64]string{}
	}
	c.tokens[cliente] = t
	return nil
}

func (c *CofreE2E) Apagar(cliente int64) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.tokens, cliente)
	return nil
}

// Tokens que o dublê do e2e reconhece.
const (
	TokenE2EValido  = "token-e2e"
	TokenE2EVencido = "token-e2e-vencido"
)

// FonteJiraE2E responde como o Jira sem rede (DT-14): TokenE2EValido dá a
// conta e três tasks; TokenE2EVencido, 401; qualquer outro, sem resposta.
type FonteJiraE2E struct {
	Agora func() time.Time
}

func (f FonteJiraE2E) erro(token string) error {
	switch token {
	case TokenE2EValido:
		return nil
	case TokenE2EVencido:
		return domain.ErrJiraTokenInvalido
	}
	return domain.ErrJiraSemResposta
}

func (f FonteJiraE2E) Conta(_ context.Context, cred jira.Credencial) (string, error) {
	if err := f.erro(cred.Token); err != nil {
		return "", err
	}
	return "Pessoa E2E", nil
}

func (f FonteJiraE2E) Tarefas(_ context.Context, cred jira.Credencial, _ string) ([]domain.TarefaJira, error) {
	if err := f.erro(cred.Token); err != nil {
		return nil, err
	}
	agora := f.Agora()
	tarefas := []domain.TarefaJira{
		{Chave: "E2E-3", Resumo: "Documentar a entrega", Situacao: "Concluído", Categoria: domain.CategoriaConcluida, Tipo: "Tarefa", AtualizadoEm: agora},
		{Chave: "E2E-2", Resumo: "Revisar testes do XYZ", Situacao: "A fazer", Categoria: domain.CategoriaAFazer, Tipo: "Tarefa", AtualizadoEm: agora},
		{Chave: "E2E-1", Resumo: "[SR-1234- ABC] Ajustar relatório mensal", Situacao: "Em andamento", Categoria: domain.CategoriaEmAndamento, Tipo: "Subtarefa", AtualizadoEm: agora.Add(-time.Hour)},
	}
	domain.OrdenarTarefas(tarefas)
	return tarefas, nil
}
