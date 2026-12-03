// Command timesheet é o aplicativo desktop que preenche e exporta o timesheet
// mensal (período 16→15).
package main

import (
	"embed"
	"log"
	"os"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"

	"github.com/elias-chacon/timesheet/internal/app"
)

// assets contém o frontend Angular compilado (ng build → frontend/dist).
//
//go:embed all:frontend/dist
var assets embed.FS

// version é preenchida no build com -ldflags "-X main.version=1.MINOR.BUILD" (RNF08).
var version = "dev"

const uniqueID = "io.github.elias-chacon.timesheet"

func main() {
	// Nada com efeito colateral antes de application.New: uma segunda execução
	// roda este trecho antes de encerrar pela instância única (spike, DT-09).
	var janela *application.WebviewWindow
	var aplicacao *application.App
	banco := app.NewBanco(app.AbrirPadrao) // abre só no ServiceStartup

	mostrarJanela := func() {
		application.InvokeSync(func() {
			janela.Show()
			janela.UnMinimise()
			janela.Focus()
		})
	}
	lembrete, servicoDeToast := novoLembrete(banco, func() {
		// Clique no toast: mostra a janela e pede a tela de hoje (RF14, RN14).
		mostrarJanela()
		aplicacao.Event.Emit(app.EventoAbrirDia)
	})

	servicos := []application.Service{
		application.NewService(banco), // primeiro: os demais dependem dele
		application.NewService(app.NewSistemaService(version)),
		application.NewService(app.NewPlanilhaService(banco, time.Now)),
		application.NewService(app.NewPadraoService(banco, time.Now)),
		application.NewService(app.NewDestinatarioService(banco)),
		application.NewService(app.NewExportacaoService(banco,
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
			os.Hostname)),
	}
	if servicoDeToast != nil {
		servicos = append(servicos, application.NewService(servicoDeToast))
	}
	servicos = append(servicos, application.NewService(lembrete)) // depois do banco e do toast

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
				mostrarJanela()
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
		StartState:       estadoInicial(os.Args),
	})

	if err := aplicacao.Run(); err != nil {
		log.Fatal(err)
	}
}

// novoLembrete monta o lembrete (RF13–RF15) com o toast e o início com o
// sistema do Wails; no e2e, com dublês que não tocam no Windows do usuário e
// fazem "Testar notificação" já clicar no toast (DT-14).
func novoLembrete(banco *app.Banco, abrirDia func()) (*app.LembreteService, *notifications.NotificationService) {
	if app.ModoE2E(os.Getenv) {
		notificador := &app.NotificadorE2E{}
		lembrete := app.NewLembreteService(banco, time.Now, notificador, &app.InicioE2E{}, abrirDia)
		notificador.Responder = lembrete.Responder
		return lembrete, nil
	}
	toast := notifications.New()
	lembrete := app.NewLembreteService(banco, time.Now, app.NewToastWails(toast), app.NewInicioWails(), abrirDia)
	toast.OnNotificationResponse(func(r notifications.NotificationResult) {
		lembrete.Responder(app.AcaoDaResposta(r))
	})
	return lembrete, toast
}

// estadoInicial: aberto pelo início com o sistema, a janela sobe minimizada
// (RN15; com a bandeja, no cartão da bandeja, sobe só no ícone).
func estadoInicial(args []string) application.WindowState {
	if app.AbertoPeloSistema(args) {
		return application.WindowStateMinimised
	}
	return application.WindowStateNormal
}
