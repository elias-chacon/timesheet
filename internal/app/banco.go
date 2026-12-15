package app

import (
	"context"
	"errors"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/elias-chacon/timesheet/internal/domain"
	"github.com/elias-chacon/timesheet/internal/store"
)

var errBancoFechado = errors.New("banco de dados ainda não aberto")

// errSemMudanca diz a atualizarPreferencias que não há o que gravar.
var errSemMudanca = errors.New("sem mudança")

// Banco abre o SQLite quando o app inicia e o fecha ao sair. Registrado como
// serviço antes dos demais: o Wails inicia os serviços na ordem da lista. Abrir
// só no ServiceStartup evita mexer no banco numa segunda instância, que encerra
// antes (spike, DT-09).
//
// Guarda o cliente selecionado (RF21): store() devolve o acesso ao que é dele;
// global() ao que é do app (preferências, lista de clientes).
type Banco struct {
	abrir func(ctx context.Context) (*store.Store, error)
	st    *store.Store

	prefs   sync.Mutex // lembrete, abas Sistema e clientes gravam a mesma linha de preferências
	mu      sync.RWMutex
	cliente int64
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

// ServiceStartup abre o banco e volta ao último cliente escolhido (Wails).
func (b *Banco) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	st, err := b.abrir(ctx)
	if err != nil {
		return err
	}
	b.st = st
	return b.selecionarCliente(ctx, 0)
}

// ServiceShutdown fecha o banco (Wails).
func (b *Banco) ServiceShutdown() error {
	if b.st == nil {
		return nil
	}
	return b.st.Fechar()
}

// store devolve o acesso ao cliente selecionado (RN27).
func (b *Banco) store() (*store.Store, error) {
	if b.st == nil {
		return nil, errBancoFechado
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.st.DoCliente(b.cliente), nil
}

// global devolve o acesso ao que é do app: preferências e clientes.
func (b *Banco) global() (*store.Store, error) {
	if b.st == nil {
		return nil, errBancoFechado
	}
	return b.st, nil
}

// selecionarCliente troca o cliente da sessão e lembra a escolha (RF21).
// id 0 ou de cliente que não existe mais = o gravado nas preferências ou, sem
// ele, o primeiro da lista.
func (b *Banco) selecionarCliente(ctx context.Context, id int64) error {
	st, err := b.global()
	if err != nil {
		return err
	}
	clientes, err := st.Clientes(ctx)
	if err != nil {
		return err
	}
	if len(clientes) == 0 {
		return store.ErrUltimoCliente // a migração 0003 sempre cria o cliente 1
	}
	existe := func(id int64) bool {
		for _, c := range clientes {
			if c.ID == id {
				return true
			}
		}
		return false
	}
	_, err = b.atualizarPreferencias(ctx, func(p domain.Preferencias) (domain.Preferencias, error) {
		switch {
		case id != 0 && !existe(id):
			return p, store.ErrNaoEncontrado
		case id == 0 && existe(p.ClienteAtivo):
			id = p.ClienteAtivo
		case id == 0:
			id = clientes[0].ID
		}
		b.mu.Lock()
		b.cliente = id
		b.mu.Unlock()
		if p.ClienteAtivo == id {
			return p, errSemMudanca
		}
		p.ClienteAtivo = id
		return p, nil
	})
	return err
}

// nomeNoArquivo devolve o nome do cliente para o arquivo exportado: vazio com
// um cliente só, como antes dos clientes (RN08, RN27); completo = o nome
// sempre, para o modelo do cliente (RN30).
func (b *Banco) nomeNoArquivo(ctx context.Context, cliente int64, completo bool) (string, error) {
	st, err := b.global()
	if err != nil {
		return "", err
	}
	clientes, err := st.Clientes(ctx)
	if err != nil || (len(clientes) < 2 && !completo) {
		return "", err
	}
	for _, c := range clientes {
		if c.ID == cliente {
			return c.Nome, nil
		}
	}
	return "", nil
}

// clienteSelecionado devolve o ID do cliente da sessão.
func (b *Banco) clienteSelecionado() int64 {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.cliente
}

// atualizarPreferencias lê, muda e grava as preferências sob um só lock, para
// o lembrete e as abas de Configurações não sobrescreverem um ao outro. mudar
// devolve errSemMudanca quando não há o que gravar.
func (b *Banco) atualizarPreferencias(ctx context.Context, mudar func(domain.Preferencias) (domain.Preferencias, error)) (domain.Preferencias, error) {
	st, err := b.global()
	if err != nil {
		return domain.Preferencias{}, err
	}
	b.prefs.Lock()
	defer b.prefs.Unlock()
	p, err := st.Preferencias(ctx)
	if err != nil {
		return domain.Preferencias{}, err
	}
	novo, err := mudar(p)
	if errors.Is(err, errSemMudanca) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	if err := st.SalvarPreferencias(ctx, novo); err != nil {
		return p, err
	}
	return novo, nil
}
