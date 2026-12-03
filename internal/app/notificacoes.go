package app

import (
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
)

// servicoDeToast é a parte do serviço de notificações do Wails usada aqui (DT-09).
type servicoDeToast interface {
	RegisterNotificationCategory(notifications.NotificationCategory) error
	SendNotificationWithActions(notifications.NotificationOptions) error
}

// ToastWails mostra o lembrete pelo serviço de notificações do Wails (toast no
// Windows), com o botão "Adiar 30 min" (RF14, RF15).
type ToastWails struct {
	servico      servicoDeToast
	categoria    sync.Once
	errCategoria error
}

// NewToastWails usa o serviço de notificações já registrado no app.
func NewToastWails(servico servicoDeToast) *ToastWails {
	return &ToastWails{servico: servico}
}

// Notificar registra a categoria com o botão Adiar na primeira vez (o serviço
// só aceita depois de iniciado) e mostra o toast.
func (t *ToastWails) Notificar(id string) error {
	t.categoria.Do(func() {
		t.errCategoria = t.servico.RegisterNotificationCategory(notifications.NotificationCategory{
			ID:      CategoriaLembrete,
			Actions: []notifications.NotificationAction{{ID: AcaoAdiar, Title: "Adiar 30 min"}},
		})
	})
	if t.errCategoria != nil {
		return t.errCategoria
	}
	return t.servico.SendNotificationWithActions(notifications.NotificationOptions{
		ID: id, Title: TituloLembrete, Body: TextoLembrete, CategoryID: CategoriaLembrete,
	})
}

// AcaoDaResposta traduz a resposta do toast: só "adiar" adia; clique no corpo
// (DefaultActionIdentifier) ou qualquer outra ação abre a tela de hoje.
func AcaoDaResposta(r notifications.NotificationResult) string {
	if r.Error == nil && r.Response.ActionIdentifier == AcaoAdiar {
		return AcaoAdiar
	}
	return AcaoLancar
}

// gerenciadorAutostart é a parte de application.AutostartManager usada aqui.
type gerenciadorAutostart interface {
	EnableWithOptions(application.AutostartOptions) error
	Disable() error
	IsEnabled() (bool, error)
}

// InicioWails grava o início com o sistema pelo Wails (HKCU\...\Run no Windows,
// ~/.config/autostart no Linux), abrindo com ArgSegundoPlano (RN15, DT-09).
type InicioWails struct {
	gerenciador func() gerenciadorAutostart
}

// NewInicioWails usa o AutostartManager do app em execução.
func NewInicioWails() *InicioWails {
	return &InicioWails{gerenciador: func() gerenciadorAutostart { return application.Get().Autostart }}
}

func (i *InicioWails) Ativar() error {
	return i.gerenciador().EnableWithOptions(application.AutostartOptions{Arguments: []string{ArgSegundoPlano}})
}

func (i *InicioWails) Desativar() error { return i.gerenciador().Disable() }

func (i *InicioWails) Ativo() (bool, error) { return i.gerenciador().IsEnabled() }

// NotificadorE2E substitui o toast no e2e: não mostra nada no Windows e
// responde como se o usuário clicasse no corpo (DT-14).
type NotificadorE2E struct {
	Responder func(acao string)
}

func (n *NotificadorE2E) Notificar(string) error {
	go n.Responder(AcaoLancar)
	return nil
}

// InicioE2E guarda o início com o sistema em memória: o e2e não grava no registro.
type InicioE2E struct {
	mu    sync.Mutex
	ativo bool
}

func (i *InicioE2E) Ativar() error    { i.mu.Lock(); i.ativo = true; i.mu.Unlock(); return nil }
func (i *InicioE2E) Desativar() error { i.mu.Lock(); i.ativo = false; i.mu.Unlock(); return nil }
func (i *InicioE2E) Ativo() (bool, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.ativo, nil
}
