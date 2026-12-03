package app

import (
	"context"
	"errors"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/elias-chacon/timesheet/internal/store"
)

var errBancoFechado = errors.New("banco de dados ainda não aberto")

// Banco abre o SQLite quando o app inicia e o fecha ao sair. Registrado como
// serviço antes dos demais: o Wails inicia os serviços na ordem da lista. Abrir
// só no ServiceStartup evita mexer no banco numa segunda instância, que encerra
// antes (spike, DT-09).
type Banco struct {
	abrir func(ctx context.Context) (*store.Store, error)
	st    *store.Store
}

// NewBanco recebe como abrir o banco (produção: store.CaminhoPadrao + store.Abrir).
func NewBanco(abrir func(ctx context.Context) (*store.Store, error)) *Banco {
	return &Banco{abrir: abrir}
}

// AbrirPadrao abre o banco na pasta de configuração do usuário.
func AbrirPadrao(ctx context.Context) (*store.Store, error) {
	caminho, err := store.CaminhoPadrao()
	if err != nil {
		return nil, err
	}
	return store.Abrir(ctx, caminho)
}

// ServiceStartup abre o banco (Wails).
func (b *Banco) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	st, err := b.abrir(ctx)
	if err != nil {
		return err
	}
	b.st = st
	return nil
}

// ServiceShutdown fecha o banco (Wails).
func (b *Banco) ServiceShutdown() error {
	if b.st == nil {
		return nil
	}
	return b.st.Fechar()
}

func (b *Banco) store() (*store.Store, error) {
	if b.st == nil {
		return nil, errBancoFechado
	}
	return b.st, nil
}
