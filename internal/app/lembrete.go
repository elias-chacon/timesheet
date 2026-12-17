package app

import (
	"context"
	"fmt"
	"log"
	"slices"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/elias-chacon/timesheet/internal/domain"
)

// Textos e identificadores do lembrete (RF14, RF15).
const (
	TituloLembrete    = "Timesheet"
	TextoLembrete     = "No que estamos trabalhando hoje?"
	CategoriaLembrete = "lembrete"
	AcaoAdiar         = "adiar"
	AcaoLancar        = "lancar"
	// ArgSegundoPlano marca a execução pelo início com o sistema (RN15).
	ArgSegundoPlano = "--segundo-plano"
)

// intervaloVerificacao é de quanto em quanto tempo o lembrete confere o relógio.
const intervaloVerificacao = 30 * time.Second

// Notificador mostra o toast do lembrete com a ação Adiar.
type Notificador interface {
	Notificar(id string) error
}

// InicioComSistema liga e desliga a abertura do app no logon (RN15).
type InicioComSistema interface {
	Ativar() error
	Desativar() error
	Ativo() (bool, error)
}

// ConfigNotificacoes é a aba Notificações de Configurações (RF13).
type ConfigNotificacoes struct {
	Modo              string `json:"modo"`    // desligado, logon, horario
	Horario           string `json:"horario"` // HH:MM
	IniciarComSistema bool   `json:"iniciarComSistema"`
	AdiarMin          int    `json:"adiarMin"`
	ToastSegundos     int    `json:"toastSegundos"` // Notificações internas (RNF17); 0 = padrão
}

// LembreteService dispara o lembrete diário (RF13–RF15, RN10–RN12): confere o
// relógio a cada 30 s enquanto o app roda, mostra o toast e trata o clique.
type LembreteService struct {
	banco       *Banco
	agora       func() time.Time
	notificador Notificador
	inicio      InicioComSistema
	abrirDia    func() // mostra a janela e pede a tela de hoje ao frontend (PedidoAbrirDia)
	aoLembrar   func() // ao mostrar o lembrete do dia: consulta o Jira (RF19)

	mu         sync.Mutex
	adiadoPara time.Time
	parar      context.CancelFunc
	pronto     sync.WaitGroup
}

// NewLembreteService cria o serviço; produção passa o toast e o início com o
// sistema do Wails, e abrirDia, que faz o PedidoAbrirDia ao Desktop.
func NewLembreteService(banco *Banco, agora func() time.Time, n Notificador, inicio InicioComSistema, abrirDia func()) *LembreteService {
	return &LembreteService{banco: banco, agora: agora, notificador: n, inicio: inicio, abrirDia: abrirDia}
}

// ServiceStartup confere na hora (modo logon, lembrete perdido) e depois a cada 30 s.
func (s *LembreteService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	ctx, s.parar = context.WithCancel(context.Background())
	s.pronto.Add(1)
	go func() {
		defer s.pronto.Done()
		s.rodar(ctx, intervaloVerificacao)
	}()
	return nil
}

// ServiceShutdown para as verificações.
func (s *LembreteService) ServiceShutdown() error {
	if s.parar != nil {
		s.parar()
		s.pronto.Wait()
	}
	return nil
}

func (s *LembreteService) rodar(ctx context.Context, intervalo time.Duration) {
	relogio := time.NewTicker(intervalo)
	defer relogio.Stop()
	for {
		if err := s.verificar(ctx); err != nil {
			log.Printf("lembrete: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-relogio.C:
		}
	}
}

// verificar mostra o toast adiado vencido ou o lembrete do dia (RN10–RN12).
// O dia é marcado antes do toast: falha ao notificar não repete a cada 30 s.
func (s *LembreteService) verificar(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	agora := s.agora()
	if !s.adiadoPara.IsZero() && !agora.Before(s.adiadoPara) {
		s.adiadoPara = time.Time{}
		return s.notificador.Notificar(idDoToast(agora))
	}
	st, err := s.banco.store()
	if err != nil {
		return nil // banco ainda abrindo ou fechado: tenta na próxima
	}
	hoje := domain.Dia(agora)
	doDia, err := st.LancamentosDaData(ctx, hoje)
	if err != nil {
		return err
	}
	// RN10: feriado ou férias cadastrados também calam o lembrete, mesmo sem a linha preenchida.
	if ausente, err := ausenteNoDia(ctx, s.banco, hoje, agora); err != nil || ausente {
		return err
	}
	lembrar := false
	_, err = s.banco.atualizarPreferencias(ctx, func(p domain.Preferencias) (domain.Preferencias, error) {
		if !domain.DeveLembrar(p, agora, doDia) {
			return p, errSemMudanca
		}
		p.UltimoLembreteEm = hoje.Format(domain.FormatoData)
		lembrar = true
		return p, nil
	})
	if err != nil || !lembrar {
		return err
	}
	if s.aoLembrar != nil {
		s.aoLembrar()
	}
	return s.notificador.Notificar(idDoToast(agora))
}

// AoLembrar registra o que fazer quando o lembrete do dia dispara: as
// sugestões do Jira já ficam prontas quando o usuário clicar (RF19).
func (s *LembreteService) AoLembrar(f func()) { s.aoLembrar = f }

// responder trata o clique no toast: Adiar agenda outro toast (RF15, não conta
// no limite diário); o corpo ou Lançar abre a tela de hoje (RF14).
func (s *LembreteService) responder(ctx context.Context, acao string) {
	if acao != AcaoAdiar {
		s.abrirDia()
		return
	}
	minutos := domain.AdiarPadraoMin
	if st, err := s.banco.store(); err == nil {
		if p, err := st.Preferencias(ctx); err == nil && p.LembreteAdiarMin > 0 {
			minutos = p.LembreteAdiarMin
		}
	}
	s.mu.Lock()
	s.adiadoPara = s.agora().Add(time.Duration(minutos) * time.Minute)
	s.mu.Unlock()
}

// Responder recebe a ação escolhida no toast (resposta do serviço de notificações).
func (s *LembreteService) Responder(acao string) {
	s.responder(context.Background(), acao)
}

// Notificacoes devolve a aba Notificações; Iniciar com o sistema vem do
// registro real do sistema quando disponível (DT-09).
func (s *LembreteService) Notificacoes(ctx context.Context) (ConfigNotificacoes, error) {
	st, err := s.banco.store()
	if err != nil {
		return ConfigNotificacoes{}, err
	}
	p, err := st.Preferencias(ctx)
	if err != nil {
		return ConfigNotificacoes{}, err
	}
	c := ConfigNotificacoes{Modo: string(p.LembreteModo), Horario: p.LembreteHorario,
		IniciarComSistema: p.IniciarComSistema, AdiarMin: p.LembreteAdiarMin, ToastSegundos: p.ToastSegundos}
	if ativo, err := s.inicio.Ativo(); err == nil {
		c.IniciarComSistema = ativo
	}
	return c, nil
}

// SalvarNotificacoes valida e grava o lembrete (RF13) e aplica na hora, sem
// reiniciar. Modo logon liga Iniciar com o sistema (RN11); trocar de modo não
// o desliga (a opção é da aba Sistema, RN15).
func (s *LembreteService) SalvarNotificacoes(ctx context.Context, c ConfigNotificacoes) (ConfigNotificacoes, error) {
	p, err := s.banco.atualizarPreferencias(ctx, func(p domain.Preferencias) (domain.Preferencias, error) {
		antes := p.IniciarComSistema
		p.LembreteModo, p.LembreteHorario, p.ToastSegundos = domain.ModoLembrete(c.Modo), c.Horario, c.ToastSegundos
		p, err := domain.PrepararLembrete(p)
		if err != nil {
			return p, err
		}
		if p.IniciarComSistema && !antes {
			if err := s.inicio.Ativar(); err != nil {
				return p, fmt.Errorf("não foi possível ligar Iniciar com o sistema: %w", err)
			}
		}
		return p, nil
	})
	if err != nil {
		return ConfigNotificacoes{}, err
	}
	return ConfigNotificacoes{Modo: string(p.LembreteModo), Horario: p.LembreteHorario,
		IniciarComSistema: p.IniciarComSistema, AdiarMin: p.LembreteAdiarMin, ToastSegundos: p.ToastSegundos}, nil
}

// TestarNotificacao mostra o toast agora, sem contar como o lembrete do dia (RF13).
func (s *LembreteService) TestarNotificacao() error {
	return s.notificador.Notificar(idDoToast(s.agora()))
}

func idDoToast(agora time.Time) string {
	return "lembrete-" + agora.Format("20060102-150405")
}

// AbertoPeloSistema diz se os argumentos são do início com o sistema (RN15).
func AbertoPeloSistema(args []string) bool { return slices.Contains(args, ArgSegundoPlano) }
