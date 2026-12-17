// Command timesheet é o aplicativo desktop que preenche e exporta o timesheet
// mensal (período 16→15).
package main

import (
	"embed"
	"log"
	"os"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"

	"github.com/elias-chacon/timesheet/internal/app"
	"github.com/elias-chacon/timesheet/internal/email"
	"github.com/elias-chacon/timesheet/internal/feriadosapi"
	"github.com/elias-chacon/timesheet/internal/jira"
	"github.com/elias-chacon/timesheet/internal/localizacao"
)

// assets contém o frontend Angular compilado (ng build → frontend/dist).
//
//go:embed all:frontend/dist
var assets embed.FS

// iconeApp é o ícone da bandeja fora do Windows (no Windows vem do executável).
//
//go:embed build/appicon.png
var iconeApp []byte

// version é preenchida no build com -ldflags "-X main.version=1.MINOR.BUILD" (RNF08).
var version = "dev"

const uniqueID = "io.github.elias-chacon.timesheet"

func main() {
	// Nada com efeito colateral antes de application.New: uma segunda execução
	// roda este trecho antes de encerrar pela instância única (spike, DT-09).
	var janela *application.WebviewWindow
	var aplicacao *application.App
	var desktop *app.Desktop
	banco := app.NewBanco(app.AbrirPadrao) // abre só no ServiceStartup
	segundoPlano := app.AbertoPeloSistema(os.Args)

	// No e2e, dublês: nada de ícone na bandeja, toast real ou registro do Windows (DT-14).
	e2e := app.ModoE2E(os.Getenv)
	var bandeja app.Bandeja = &app.BandejaE2E{}
	var inicio app.InicioComSistema = &app.InicioE2E{}
	var cofre app.Cofre = &app.CofreE2E{}
	var fonteJira app.FonteJira = app.FonteJiraE2E{Agora: time.Now}
	var cofreChave app.CofreChave = &app.CofreChaveE2E{}
	var fonteFeriados app.FonteFeriados = app.FonteFeriadosE2E{Agora: time.Now}
	var cofreSMTP app.CofreChave = &app.CofreChaveE2E{}
	testarSMTP := app.TestarSMTP(app.TestarSMTPE2E) // e2e não usa rede nem cofre real
	enviarSMTP := app.EnviarSMTPE2E(os.Getenv)      // e2e grava o e-mail na pasta do teste
	abrirEmail := app.AbrirNoProgramaE2E(os.Getenv) // e2e não abre o programa de e-mail
	abrirURL := func(string) error { return nil }   // e2e não abre o navegador
	if !e2e {
		cofre, fonteJira = app.NewCofreKeyring(), jira.Novo()
		cofreChave, fonteFeriados = app.NewCofreChaveKeyring(), feriadosapi.Novo()
		cofreSMTP, testarSMTP, enviarSMTP = app.NewCofreSMTPKeyring(), email.Testar, email.Enviar
		abrirEmail = func(caminho string) error { return application.Get().Browser.OpenFile(caminho) }
		abrirURL = func(url string) error { return application.Get().Browser.OpenURL(url) }
		bandeja = app.NewBandejaWails(iconeApp,
			func() map[string]func() { return app.AcaoDoMenu(desktop) },
			func() { desktop.MostrarJanela() })
		inicio = app.NewInicioWails()
	}
	desktop = app.NewDesktop(banco, inicio, bandeja,
		app.JanelaWails{Janela: func() *application.WebviewWindow { return janela }},
		func(evento, dado string) { aplicacao.Event.Emit(evento, dado) },
		func() { aplicacao.Quit() },
		segundoPlano)
	// Clique no toast: mostra a janela e pede a tela de hoje (RF14, RN14).
	lembrete, servicoDeToast := novoLembrete(banco, inicio, e2e, func() { desktop.Pedir(app.PedidoAbrirDia) })
	servicoJira := app.NewJiraService(banco, cofre, fonteJira, time.Now, abrirURL)
	// Feriados estaduais e municipais da feriadosapi com a chave do usuário (RN35, RN37).
	carga := app.NewCargaFeriados(banco, cofreChave, fonteFeriados, time.Now,
		func(evento, dado string) { aplicacao.Event.Emit(evento, dado) })
	servicoPlanilhas := app.NewPlanilhaService(banco, time.Now)
	servicoPlanilhas.UsarCarga(carga)
	servicoLocalizacao := app.NewLocalizacaoService(banco, time.Now, app.DeteccaoDe(os.Getenv, localizacao.Novo().Detectar))
	servicoLocalizacao.UsarCarga(carga)
	lembrete.AoLembrar(servicoJira.AtualizarEmSegundoPlano) // sugestões prontas ao clicar (RF19)

	servicos := []application.Service{
		application.NewService(banco), // primeiro: os demais dependem dele
		application.NewService(app.NewSistemaService(version)),
		application.NewService(servicoPlanilhas),
		application.NewService(app.NewPadraoService(banco, time.Now)),
		application.NewService(app.NewColaboradorService(banco, time.Now)),
		application.NewService(app.NewEnvioService(banco, cofreSMTP, testarSMTP)),
		application.NewService(app.NewModeloEmailService(banco)),
		application.NewService(app.NewFeriadoService(banco, time.Now)),
		application.NewService(servicoLocalizacao),
		application.NewService(app.NewChaveFeriadosService(banco, carga, time.Now, abrirURL)),
		application.NewService(app.NewDestinatarioService(banco)),
		application.NewService(app.NewClienteService(banco, servicoJira)),
		application.NewService(app.NewImportacaoService(banco,
			app.EscolhaDeImportacao(os.Getenv, func() (string, error) {
				return application.Get().Dialog.OpenFile().
					SetTitle("Importar xlsx").
					CanChooseFiles(true).
					AddFilter("Planilha do Excel (*.xlsx)", "*.xlsx").
					AttachToWindow(janela).
					PromptForSingleSelection()
			}),
			time.Now)),
		application.NewService(app.ComEnvio(app.NewExportacaoService(banco,
			app.EscolhaDeArquivo(os.Getenv, func(nome, dir string) (string, error) {
				return application.Get().Dialog.SaveFile().
					SetFilename(nome).
					SetDirectory(dir).
					AddFilter("Planilha do Excel (*.xlsx)", "*.xlsx").
					CanCreateDirectories(true).
					AttachToWindow(janela).
					PromptForSingleSelection()
			}),
			func(caminho string) error { return application.Get().Env.OpenFileManager(caminho, true) },
			os.Hostname, time.Now),
			app.EnvioDoEmail{Cofre: cofreSMTP, Enviar: enviarSMTP, Abrir: abrirEmail})),
	}
	if servicoDeToast != nil {
		servicos = append(servicos, application.NewService(servicoDeToast))
	}
	servicos = append(servicos,
		application.NewService(lembrete), // depois do banco e do toast
		application.NewService(servicoJira),
		application.NewService(app.NewDesktopService(desktop)))

	aplicacao = application.New(application.Options{
		Name:        "Timesheet",
		Description: "Preenchimento e exportação do timesheet mensal",
		Services:    servicos,
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: app.IdentificadorInstancia(uniqueID, os.Getenv), // e2e convive com o app aberto
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				desktop.MostrarJanela()
			},
		},
		Windows: application.WindowsOptions{
			AdditionalBrowserArgs: app.ArgumentosNavegadorE2E(os.Getenv), // só com TIMESHEET_E2E_CDP_PORT
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	janela = aplicacao.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "Timesheet " + version,
		Width:            1366,
		Height:           800,
		MinWidth:         1024,
		MinHeight:        680,
		BackgroundColour: application.NewRGB(245, 247, 250),
		URL:              "/",
		Hidden:           segundoPlano, // RN15: Desktop.JanelaInicial decide depois
	})
	// Minimizar e X com "Minimizar para a bandeja" só escondem a janela (RN13).
	janela.OnWindowEvent(events.Common.WindowMinimise, func(*application.WindowEvent) { desktop.AoMinimizar() })
	janela.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if desktop.AoFechar() {
			e.Cancel()
		}
	})
	aplicacao.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		desktop.JanelaInicial()
	})

	if err := aplicacao.Run(); err != nil {
		app.AvisarFalha(app.MensagemDeFalha(err))
		log.Fatal(err)
	}
}

// novoLembrete monta o lembrete (RF13–RF15) com o toast do Wails; no e2e, com
// um dublê que não mostra nada e faz "Testar notificação" já clicar (DT-14).
func novoLembrete(banco *app.Banco, inicio app.InicioComSistema, e2e bool, abrirDia func()) (*app.LembreteService, *notifications.NotificationService) {
	if e2e {
		notificador := &app.NotificadorE2E{}
		lembrete := app.NewLembreteService(banco, time.Now, notificador, inicio, abrirDia)
		notificador.Responder = lembrete.Responder
		return lembrete, nil
	}
	toast := notifications.New()
	lembrete := app.NewLembreteService(banco, time.Now, app.NewToastWails(toast), inicio, abrirDia)
	toast.OnNotificationResponse(func(r notifications.NotificationResult) {
		lembrete.Responder(app.AcaoDaResposta(r))
	})
	return lembrete, toast
}
