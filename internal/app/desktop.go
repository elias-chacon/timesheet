package app

import (
	"context"
	"fmt"
	"log"
	"slices"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/elias-chacon/timesheet/internal/domain"
)

// Pedidos que a bandeja e o toast fazem à tela (RF14, RF16). Vão no evento
// EventoPedido e ficam guardados até o frontend buscar com ProximoPedido: com
// a janela ainda não aberta, o WebView só sobe depois e perderia o evento.
const (
	EventoPedido          = "janela:pedido"
	PedidoAbrirDia        = "abrir-dia"
	PedidoNotificacoes    = "configuracoes:notificacoes"
	PedidoExportarFechado = "exportar-fechado"
)

var pedidosValidos = []string{PedidoAbrirDia, PedidoNotificacoes, PedidoExportarFechado}

// Bandeja é o ícone na bandeja com o menu (RF16); as duas operações são idempotentes.
type Bandeja interface {
	Mostrar()
	Esconder()
}

// Janela é a janela principal.
type Janela interface {
	Mostrar() // mostra, tira do minimizado e dá foco
	Esconder()
	Minimizar()
}

// ConfigSistema é a aba Sistema de Configurações (RF17).
type ConfigSistema struct {
	IniciarComSistema    bool `json:"iniciarComSistema"`
	MostrarBandeja       bool `json:"mostrarBandeja"`
	MinimizarParaBandeja bool `json:"minimizarParaBandeja"`
}

// Desktop junta bandeja, janela e início com o sistema (RF16, RF17, RN13,
// RN15, RN16). main liga os eventos nativos a ele; o frontend fala com ele
// pelo DesktopService.
type Desktop struct {
	banco        *Banco
	inicio       InicioComSistema
	bandeja      Bandeja
	janela       Janela
	emitir       func(evento, dado string)
	sair         func()
	segundoPlano bool // aberto pelo início com o sistema (RN15)

	mu         sync.Mutex
	pedido     string
	esconde    bool // domain.EscondeNaBandeja das preferências gravadas
	comBandeja bool // ícone na bandeja
}

// NewDesktop cria o Desktop; produção passa a bandeja e a janela do Wails, o
// Event.Emit e o Quit do app.
func NewDesktop(banco *Banco, inicio InicioComSistema, bandeja Bandeja, janela Janela,
	emitir func(evento, dado string), sair func(), segundoPlano bool) *Desktop {
	return &Desktop{banco: banco, inicio: inicio, bandeja: bandeja, janela: janela,
		emitir: emitir, sair: sair, segundoPlano: segundoPlano}
}

// Iniciar põe o ícone na bandeja conforme a preferência (ServiceStartup,
// depois do banco).
func (d *Desktop) Iniciar(ctx context.Context) error {
	st, err := d.banco.store()
	if err != nil {
		return err
	}
	p, err := st.Preferencias(ctx)
	if err != nil {
		return err
	}
	d.aplicar(p)
	return nil
}

// JanelaInicial decide a janela do início com o sistema (RN15), já com o app
// rodando: main cria a janela escondida com ArgSegundoPlano; com bandeja fica
// só o ícone; sem bandeja, a janela vai minimizada para a barra de tarefas.
func (d *Desktop) JanelaInicial() {
	d.mu.Lock()
	soIcone := d.comBandeja
	d.mu.Unlock()
	if d.segundoPlano && !soIcone {
		d.janela.Mostrar()
		d.janela.Minimizar()
	}
}

// aplicar mostra ou tira o ícone e guarda o que minimizar e o X fazem.
func (d *Desktop) aplicar(p domain.Preferencias) {
	d.mu.Lock()
	d.esconde, d.comBandeja = domain.EscondeNaBandeja(p), p.MostrarBandeja
	d.mu.Unlock()
	if p.MostrarBandeja {
		d.bandeja.Mostrar()
	} else {
		d.bandeja.Esconder()
	}
}

// Pedir mostra a janela e pede uma ação à tela (menu da bandeja, clique no toast).
func (d *Desktop) Pedir(pedido string) {
	d.janela.Mostrar()
	d.mu.Lock()
	d.pedido = pedido
	d.mu.Unlock()
	d.emitir(EventoPedido, pedido)
}

// proximoPedido devolve o pedido guardado e o esquece ("" = nenhum).
func (d *Desktop) proximoPedido() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	p := d.pedido
	d.pedido = ""
	return p
}

// AoMinimizar esconde a janela (só o ícone fica) com Minimizar para a bandeja (RN13).
func (d *Desktop) AoMinimizar() {
	if d.escondeNaBandeja() {
		d.janela.Esconder()
	}
}

// AoFechar diz se o X deve ser cancelado: com Minimizar para a bandeja, a
// janela só se esconde; senão o X encerra o app (RN13).
func (d *Desktop) AoFechar() (cancelar bool) {
	if !d.escondeNaBandeja() {
		return false
	}
	d.janela.Esconder()
	return true
}

func (d *Desktop) escondeNaBandeja() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.esconde
}

// MostrarJanela é o clique no ícone da bandeja.
func (d *Desktop) MostrarJanela() { d.janela.Mostrar() }

// DesativarBandeja é o item do menu (RN16): mostra a janela antes de tirar o
// ícone (o app nunca fica invisível) e grava a preferência.
func (d *Desktop) DesativarBandeja(ctx context.Context) error {
	d.janela.Mostrar()
	p, err := d.banco.atualizarPreferencias(ctx, func(p domain.Preferencias) (domain.Preferencias, error) {
		return domain.DesativarBandeja(p), nil
	})
	if err != nil {
		return err
	}
	d.aplicar(p)
	return nil
}

// Sair é o item Sair da bandeja: sempre encerra (RN13).
func (d *Desktop) Sair() { d.sair() }

// sistema monta a aba Sistema; Iniciar com o sistema vem do registro real (DT-09).
func (d *Desktop) sistema(ctx context.Context) (ConfigSistema, error) {
	st, err := d.banco.store()
	if err != nil {
		return ConfigSistema{}, err
	}
	p, err := st.Preferencias(ctx)
	if err != nil {
		return ConfigSistema{}, err
	}
	if ativo, err := d.inicio.Ativo(); err == nil {
		p.IniciarComSistema = ativo
	}
	return paraConfigSistema(p), nil
}

// salvarSistema valida (RN11, RN16), liga ou desliga o início com o sistema
// conforme o registro real, grava e aplica na hora, sem reiniciar (RF17).
func (d *Desktop) salvarSistema(ctx context.Context, c ConfigSistema) (ConfigSistema, error) {
	p, err := d.banco.atualizarPreferencias(ctx, func(p domain.Preferencias) (domain.Preferencias, error) {
		p.IniciarComSistema, p.MostrarBandeja, p.MinimizarParaBandeja = c.IniciarComSistema, c.MostrarBandeja, c.MinimizarParaBandeja
		p, err := domain.PrepararSistema(p)
		if err != nil {
			return p, err
		}
		return p, d.ajustarInicio(p.IniciarComSistema)
	})
	if err != nil {
		return ConfigSistema{}, err
	}
	d.aplicar(p)
	return paraConfigSistema(p), nil
}

// ajustarInicio grava ou remove o início com o sistema só quando muda (RN15).
func (d *Desktop) ajustarInicio(ligar bool) error {
	ativo, err := d.inicio.Ativo()
	if err != nil {
		ativo = !ligar // sem saber o estado, aplica
	}
	switch {
	case ligar && !ativo:
		if err := d.inicio.Ativar(); err != nil {
			return fmt.Errorf("não foi possível ligar Iniciar com o sistema: %w", err)
		}
	case !ligar && ativo:
		if err := d.inicio.Desativar(); err != nil {
			return fmt.Errorf("não foi possível desligar Iniciar com o sistema: %w", err)
		}
	}
	return nil
}

func paraConfigSistema(p domain.Preferencias) ConfigSistema {
	return ConfigSistema{IniciarComSistema: p.IniciarComSistema, MostrarBandeja: p.MostrarBandeja,
		MinimizarParaBandeja: p.MinimizarParaBandeja}
}

// DesktopService expõe ao frontend a aba Sistema e os pedidos da bandeja e do
// toast; o resto do Desktop é ligado pelo main aos eventos nativos.
type DesktopService struct {
	d *Desktop
}

// NewDesktopService registra o Desktop como serviço do Wails.
func NewDesktopService(d *Desktop) *DesktopService { return &DesktopService{d: d} }

// ServiceStartup aplica a bandeja e a janela do início (depois do banco).
func (s *DesktopService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	if err := s.d.Iniciar(ctx); err != nil {
		log.Printf("bandeja: %v", err)
	}
	return nil
}

// Sistema devolve a aba Sistema (RF17).
func (s *DesktopService) Sistema(ctx context.Context) (ConfigSistema, error) {
	return s.d.sistema(ctx)
}

// SalvarSistema grava a aba Sistema e aplica na hora (RF17).
func (s *DesktopService) SalvarSistema(ctx context.Context, c ConfigSistema) (ConfigSistema, error) {
	return s.d.salvarSistema(ctx, c)
}

// ProximoPedido devolve o pedido da bandeja ou do toast ainda não atendido
// ("" = nenhum); a tela chama ao abrir e a cada EventoPedido.
func (s *DesktopService) ProximoPedido() string {
	p := s.d.proximoPedido()
	if !slices.Contains(pedidosValidos, p) {
		return ""
	}
	return p
}
