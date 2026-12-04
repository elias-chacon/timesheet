package app

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/elias-chacon/timesheet/internal/domain"
)

type janelaFalsa struct {
	mu     sync.Mutex
	passos []string
}

func (j *janelaFalsa) anotar(p string) { j.mu.Lock(); j.passos = append(j.passos, p); j.mu.Unlock() }
func (j *janelaFalsa) Mostrar()        { j.anotar("mostrar") }
func (j *janelaFalsa) Esconder()       { j.anotar("esconder") }
func (j *janelaFalsa) Minimizar()      { j.anotar("minimizar") }
func (j *janelaFalsa) lidos() []string {
	j.mu.Lock()
	defer j.mu.Unlock()
	return slices.Clone(j.passos)
}

type desktopTeste struct {
	d       *Desktop
	banco   *Banco
	bandeja *BandejaE2E
	janela  *janelaFalsa
	inicio  *inicioFalso
	eventos []string
	saiu    bool
}

func novoDesktop(t *testing.T, segundoPlano bool) *desktopTeste {
	t.Helper()
	_, banco := novoServico(t)
	dt := &desktopTeste{banco: banco, bandeja: &BandejaE2E{}, janela: &janelaFalsa{}, inicio: &inicioFalso{}}
	dt.d = NewDesktop(banco, dt.inicio, dt.bandeja, dt.janela,
		func(evento, dado string) { dt.eventos = append(dt.eventos, evento+"="+dado) },
		func() { dt.saiu = true }, segundoPlano)
	return dt
}

func (dt *desktopTeste) prefs(t *testing.T, mudar func(*domain.Preferencias)) {
	t.Helper()
	if _, err := dt.banco.atualizarPreferencias(context.Background(), func(p domain.Preferencias) (domain.Preferencias, error) {
		mudar(&p)
		return p, nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestDesktopPadraoBandejaEMinimizar(t *testing.T) {
	dt := novoDesktop(t, false)
	ctx := context.Background()
	if err := NewDesktopService(dt.d).ServiceStartup(ctx, application.ServiceOptions{}); err != nil {
		t.Fatal(err)
	}
	if !dt.bandeja.Visivel() {
		t.Fatal("bandeja ligada por padrão deve mostrar o ícone")
	}
	dt.d.JanelaInicial() // aberto pelo usuário: janela normal, nada a fazer
	dt.d.AoMinimizar()
	if !dt.d.AoFechar() {
		t.Error("X com Minimizar para a bandeja deve ser cancelado (RN13)")
	}
	if got := dt.janela.lidos(); !slices.Equal(got, []string{"esconder", "esconder"}) {
		t.Errorf("janela = %v", got)
	}
}

func TestDesktopSemMinimizarXEncerra(t *testing.T) {
	dt := novoDesktop(t, false)
	dt.prefs(t, func(p *domain.Preferencias) { p.MinimizarParaBandeja = false })
	if err := dt.d.Iniciar(context.Background()); err != nil {
		t.Fatal(err)
	}
	dt.d.AoMinimizar()
	if dt.d.AoFechar() {
		t.Error("X sem Minimizar para a bandeja encerra o app (RN13)")
	}
	if got := dt.janela.lidos(); len(got) != 0 {
		t.Errorf("janela não deve mudar: %v", got)
	}
	dt.d.Sair()
	if !dt.saiu {
		t.Error("Sair deve encerrar")
	}
}

func TestDesktopJanelaInicial(t *testing.T) {
	// Com bandeja: só o ícone.
	dt := novoDesktop(t, true)
	if err := dt.d.Iniciar(context.Background()); err != nil {
		t.Fatal(err)
	}
	dt.d.JanelaInicial()
	if got := dt.janela.lidos(); len(got) != 0 {
		t.Errorf("com bandeja a janela fica escondida: %v", got)
	}
	// Sem bandeja: janela minimizada na barra de tarefas (RN15).
	dt = novoDesktop(t, true)
	dt.prefs(t, func(p *domain.Preferencias) { p.MostrarBandeja = false })
	if err := dt.d.Iniciar(context.Background()); err != nil {
		t.Fatal(err)
	}
	dt.d.JanelaInicial()
	if got := dt.janela.lidos(); !slices.Equal(got, []string{"mostrar", "minimizar"}) {
		t.Errorf("sem bandeja = %v", got)
	}
	if dt.bandeja.Visivel() {
		t.Error("sem bandeja não há ícone")
	}
}

func TestDesktopIniciarComBancoFechado(t *testing.T) {
	d := NewDesktop(NewBanco(nil), &InicioE2E{}, &BandejaE2E{}, &janelaFalsa{}, func(string, string) {}, func() {}, false)
	if err := d.Iniciar(context.Background()); !errors.Is(err, errBancoFechado) {
		t.Errorf("Iniciar = %v", err)
	}
	if err := NewDesktopService(d).ServiceStartup(context.Background(), application.ServiceOptions{}); err != nil {
		t.Errorf("ServiceStartup não deve impedir o app de abrir: %v", err)
	}
	if _, err := d.sistema(context.Background()); !errors.Is(err, errBancoFechado) {
		t.Errorf("sistema = %v", err)
	}
}

func TestDesktopPedidos(t *testing.T) {
	dt := novoDesktop(t, false)
	s := NewDesktopService(dt.d)
	if p := s.ProximoPedido(); p != "" {
		t.Fatalf("sem pedido = %q", p)
	}
	acoes := AcaoDoMenu(dt.d)
	for _, item := range OrdemDoMenu {
		if item != "" && acoes[item] == nil {
			t.Errorf("item %q sem ação", item)
		}
	}
	acoes[ItemInserirTask]()
	acoes[ItemConfigNotificacoes]()
	if p := s.ProximoPedido(); p != PedidoNotificacoes {
		t.Errorf("pedido = %q: vale o último", p)
	}
	if p := s.ProximoPedido(); p != "" {
		t.Errorf("pedido já entregue = %q", p)
	}
	acoes[ItemExportarXlsx]()
	if p := s.ProximoPedido(); p != PedidoExportarFechado {
		t.Errorf("pedido = %q", p)
	}
	want := []string{EventoPedido + "=" + PedidoAbrirDia, EventoPedido + "=" + PedidoNotificacoes, EventoPedido + "=" + PedidoExportarFechado}
	if !slices.Equal(dt.eventos, want) {
		t.Errorf("eventos = %v", dt.eventos)
	}
	if got := dt.janela.lidos(); len(got) != 3 || got[0] != "mostrar" {
		t.Errorf("cada pedido mostra a janela: %v", got)
	}
	dt.d.Pedir("outra-coisa")
	if p := s.ProximoPedido(); p != "" {
		t.Errorf("pedido desconhecido = %q", p)
	}
	acoes[ItemSair]()
	if !dt.saiu {
		t.Error("Sair")
	}
}

func TestDesktopDesativarBandeja(t *testing.T) {
	dt := novoDesktop(t, false)
	ctx := context.Background()
	if err := dt.d.Iniciar(ctx); err != nil {
		t.Fatal(err)
	}
	AcaoDoMenu(dt.d)[ItemDesativarBandeja]()
	if dt.bandeja.Visivel() {
		t.Error("ícone deve sair (RN16)")
	}
	if got := dt.janela.lidos(); !slices.Equal(got, []string{"mostrar"}) {
		t.Errorf("janela antes de tirar o ícone = %v", got)
	}
	c, err := NewDesktopService(dt.d).Sistema(ctx)
	if err != nil || c.MostrarBandeja || c.MinimizarParaBandeja {
		t.Errorf("Sistema = %+v, %v", c, err)
	}
	if dt.d.AoFechar() {
		t.Error("sem bandeja o X encerra")
	}
	// Banco fechado: erro sem tirar o ícone.
	d := NewDesktop(NewBanco(nil), &InicioE2E{}, &BandejaE2E{}, &janelaFalsa{}, func(string, string) {}, func() {}, false)
	if err := d.DesativarBandeja(ctx); !errors.Is(err, errBancoFechado) {
		t.Errorf("DesativarBandeja = %v", err)
	}
	AcaoDoMenu(d)[ItemDesativarBandeja]() // só registra o erro
}

func TestSalvarSistema(t *testing.T) {
	dt := novoDesktop(t, false)
	s := NewDesktopService(dt.d)
	ctx := context.Background()
	c, err := s.Sistema(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if c.IniciarComSistema || !c.MostrarBandeja || !c.MinimizarParaBandeja {
		t.Fatalf("padrão = %+v", c)
	}

	// Liga o início e tira a bandeja: minimizar desliga junto (RN16).
	c, err = s.SalvarSistema(ctx, ConfigSistema{IniciarComSistema: true, MinimizarParaBandeja: true})
	if err != nil {
		t.Fatal(err)
	}
	if ativo, _ := dt.inicio.Ativo(); !ativo || !c.IniciarComSistema || c.MinimizarParaBandeja || dt.bandeja.Visivel() {
		t.Fatalf("salvo = %+v, início %v, ícone %v", c, ativo, dt.bandeja.Visivel())
	}

	// Modo logon não deixa desligar o início (RN11).
	if _, err := NewLembreteService(dt.banco, agoraTeste, &notificadorFalso{}, dt.inicio, func() {}).
		SalvarNotificacoes(ctx, ConfigNotificacoes{Modo: "logon"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SalvarSistema(ctx, ConfigSistema{MostrarBandeja: true}); !errors.Is(err, domain.ErrInicioExigido) {
		t.Fatalf("logon sem início = %v", err)
	}
	if ativo, _ := dt.inicio.Ativo(); !ativo {
		t.Error("recusa não pode desligar o início")
	}

	// Fora do logon, desliga o início e volta a bandeja.
	dt.prefs(t, func(p *domain.Preferencias) { p.LembreteModo = domain.LembreteDesligado })
	c, err = s.SalvarSistema(ctx, ConfigSistema{MostrarBandeja: true, MinimizarParaBandeja: true})
	if err != nil {
		t.Fatal(err)
	}
	if ativo, _ := dt.inicio.Ativo(); ativo || !dt.bandeja.Visivel() || !c.MinimizarParaBandeja {
		t.Errorf("salvo = %+v, início %v", c, ativo)
	}

	// Falha ao gravar o início não grava as preferências.
	dt.inicio.erro = errors.New("sem acesso")
	if _, err := s.SalvarSistema(ctx, ConfigSistema{IniciarComSistema: true, MostrarBandeja: true}); err == nil {
		t.Error("falha do início deve voltar como erro")
	}
	if c, _ := s.Sistema(ctx); c.IniciarComSistema {
		t.Errorf("preferência gravada mesmo com falha: %+v", c)
	}
	if _, err := NewDesktopService(NewDesktop(NewBanco(nil), dt.inicio, dt.bandeja, dt.janela, nil, nil, false)).
		SalvarSistema(ctx, ConfigSistema{}); !errors.Is(err, errBancoFechado) {
		t.Errorf("banco fechado = %v", err)
	}
}

type inicioQuebrado struct{ InicioE2E }

func (*inicioQuebrado) Ativo() (bool, error) { return false, errors.New("registro ilegível") }
func (*inicioQuebrado) Desativar() error     { return errors.New("sem acesso") }

func TestAjustarInicioSemSaberOEstado(t *testing.T) {
	_, banco := novoServico(t)
	d := NewDesktop(banco, &inicioQuebrado{}, &BandejaE2E{}, &janelaFalsa{}, func(string, string) {}, func() {}, false)
	// Sem ler o registro, desligar tenta remover e devolve a falha.
	if _, err := d.salvarSistema(context.Background(), ConfigSistema{MostrarBandeja: true}); err == nil {
		t.Error("falha ao desligar deve voltar como erro")
	}
	// A aba mostra a preferência gravada quando o registro não pode ser lido.
	if c, err := d.sistema(context.Background()); err != nil || c.IniciarComSistema {
		t.Errorf("sistema = %+v, %v", c, err)
	}
}

func TestExportarUltimoFechado(t *testing.T) {
	s, _, escolha, _, id := novaExportacao(t)
	ctx := context.Background()
	if _, err := s.ExportarUltimoFechado(ctx); !errors.Is(err, domain.ErrSemPeriodoFechado) {
		t.Fatalf("período ainda aberto = %v", err)
	}
	s.agora = func() time.Time { return time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC) }
	escolha.resposta = t.TempDir() + `/fechado.xlsx`
	r, err := s.ExportarUltimoFechado(ctx)
	if err != nil || r.Arquivo != "fechado.xlsx" {
		t.Fatalf("ExportarUltimoFechado = %+v, %v (planilha %d)", r, err, id)
	}
	if _, err := NewExportacaoService(NewBanco(nil), nil, nil, nil, time.Now).ExportarUltimoFechado(ctx); !errors.Is(err, errBancoFechado) {
		t.Errorf("banco fechado = %v", err)
	}
}
