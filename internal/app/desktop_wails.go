package app

import (
	"context"
	"log"
	"runtime"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Itens do menu da bandeja (RF16, Especificação §2).
const (
	ItemConfigNotificacoes = "Configurações de notificação"
	ItemInserirTask        = "Inserir task"
	ItemExportarXlsx       = "Exportar xlsx"
	ItemDesativarBandeja   = "Desativar bandeja"
	ItemSair               = "Sair"
)

// AcaoDoMenu liga cada item do menu da bandeja ao Desktop.
func AcaoDoMenu(d *Desktop) map[string]func() {
	return map[string]func(){
		ItemConfigNotificacoes: func() { d.Pedir(PedidoNotificacoes) },
		ItemInserirTask:        func() { d.Pedir(PedidoAbrirDia) },
		ItemExportarXlsx:       func() { d.Pedir(PedidoExportarFechado) },
		ItemDesativarBandeja: func() {
			if err := d.DesativarBandeja(context.Background()); err != nil {
				log.Printf("bandeja: %v", err)
			}
		},
		ItemSair: d.Sair,
	}
}

// OrdemDoMenu é a ordem dos itens; o separador vem antes de Desativar bandeja.
var OrdemDoMenu = []string{ItemConfigNotificacoes, ItemInserirTask, ItemExportarXlsx, "", ItemDesativarBandeja, ItemSair}

// BandejaWails cria o ícone na bandeja do Wails ao mostrar e o destrói ao
// esconder (RF16, RN16). No Windows o ícone é o do executável; nos outros
// sistemas, o PNG do app.
type BandejaWails struct {
	icone  []byte
	acoes  func() map[string]func()
	clique func()

	mu   sync.Mutex
	tray *application.SystemTray
}

// NewBandejaWails recebe o PNG do app, as ações do menu (adiadas: o Desktop é
// criado depois) e o clique no ícone.
func NewBandejaWails(icone []byte, acoes func() map[string]func(), clique func()) *BandejaWails {
	return &BandejaWails{icone: icone, acoes: acoes, clique: clique}
}

func (b *BandejaWails) Mostrar() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.tray != nil {
		return
	}
	acoes := b.acoes()
	menu := application.NewMenu()
	for _, item := range OrdemDoMenu {
		if item == "" {
			menu.AddSeparator()
			continue
		}
		acao := acoes[item]
		menu.Add(item).OnClick(func(*application.Context) { acao() })
	}
	t := application.Get().SystemTray.New()
	t.SetTooltip("Timesheet")
	// Linux: sem rótulo, o Wails publica o Title do StatusNotifierItem como
	// "Wails" e o painel mostra esse nome (visto na validação no Linux,
	// 2026-12-11). No macOS o rótulo apareceria escrito ao lado do ícone.
	if runtime.GOOS == "linux" {
		t.SetLabel("Timesheet")
	}
	if runtime.GOOS != "windows" && len(b.icone) > 0 {
		t.SetIcon(b.icone)
	}
	t.SetMenu(menu)
	// Com o app já rodando, New() inicia o ícone antes do menu existir e o
	// Wails não liga o clique direito sozinho.
	t.OnRightClick(t.OpenMenu)
	t.OnClick(b.clique)
	t.OnDoubleClick(b.clique)
	b.tray = t
}

func (b *BandejaWails) Esconder() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.tray != nil {
		b.tray.Destroy()
		b.tray = nil
	}
}

// JanelaWails é a janela principal do Wails.
type JanelaWails struct {
	Janela func() *application.WebviewWindow
}

func (j JanelaWails) Mostrar() {
	w := j.Janela()
	application.InvokeSync(func() {
		w.Show()
		w.UnMinimise()
		w.Focus()
	})
}

func (j JanelaWails) Esconder()  { j.Janela().Hide() }
func (j JanelaWails) Minimizar() { j.Janela().Minimise() }

// BandejaE2E guarda o ícone em memória: o e2e não põe ícone na bandeja do usuário (DT-14).
type BandejaE2E struct {
	mu      sync.Mutex
	visivel bool
}

func (b *BandejaE2E) Mostrar()  { b.mu.Lock(); b.visivel = true; b.mu.Unlock() }
func (b *BandejaE2E) Esconder() { b.mu.Lock(); b.visivel = false; b.mu.Unlock() }

// Visivel diz se o ícone estaria na bandeja.
func (b *BandejaE2E) Visivel() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.visivel
}
