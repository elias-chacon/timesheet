package app

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"

	"github.com/elias-chacon/timesheet/internal/domain"
)

type notificadorFalso struct {
	mu   sync.Mutex
	ids  []string
	erro error
}

func (n *notificadorFalso) Notificar(id string) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.ids = append(n.ids, id)
	return n.erro
}

func (n *notificadorFalso) total() int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return len(n.ids)
}

type inicioFalso struct {
	InicioE2E
	erro error
}

func (i *inicioFalso) Ativar() error {
	if i.erro != nil {
		return i.erro
	}
	return i.InicioE2E.Ativar()
}

type relogio struct {
	mu sync.Mutex
	t  time.Time
}

func (r *relogio) agora() time.Time { r.mu.Lock(); defer r.mu.Unlock(); return r.t }
func (r *relogio) ir(texto string) {
	t, err := time.Parse("2006-01-02 15:04", texto)
	if err != nil {
		panic(err)
	}
	r.mu.Lock()
	r.t = t
	r.mu.Unlock()
}

func novoLembreteTeste(t *testing.T) (*LembreteService, *notificadorFalso, *inicioFalso, *relogio, *int) {
	t.Helper()
	_, banco := novoServico(t)
	r := &relogio{}
	r.ir("2026-10-20 09:00") // terça
	n, inicio, aberturas := &notificadorFalso{}, &inicioFalso{}, new(int)
	s := NewLembreteService(banco, r.agora, n, inicio, func() { *aberturas++ })
	return s, n, inicio, r, aberturas
}

func TestLembreteHorario(t *testing.T) {
	s, n, _, r, _ := novoLembreteTeste(t)
	ctx := context.Background()
	if _, err := s.SalvarNotificacoes(ctx, ConfigNotificacoes{Modo: "horario", Horario: "9:30"}); err != nil {
		t.Fatal(err)
	}
	for _, passo := range []struct {
		hora  string
		total int
	}{
		{"2026-10-20 09:29", 0},
		{"2026-10-20 09:30", 1}, // no horário
		{"2026-10-20 11:00", 1}, // no máximo um por dia (RN10)
		{"2026-10-24 10:00", 1}, // sábado
		{"2026-10-26 08:00", 1}, // segunda antes do horário
		{"2026-10-26 15:00", 2}, // perdido: sai na verificação seguinte do dia (RN12)
	} {
		r.ir(passo.hora)
		if err := s.verificar(ctx); err != nil {
			t.Fatal(err)
		}
		if n.total() != passo.total {
			t.Fatalf("%s: %d toasts, esperado %d", passo.hora, n.total(), passo.total)
		}
	}
	if c, _ := s.Notificacoes(ctx); c.Modo != "horario" || c.Horario != "09:30" || c.AdiarMin != 30 || c.IniciarComSistema || c.ToastSegundos != 2 {
		t.Fatalf("config = %+v", c)
	}
}

func TestLembreteAusenciaNaoLembra(t *testing.T) {
	s, n, _, r, _ := novoLembreteTeste(t)
	ctx := context.Background()
	planilhas := NewPlanilhaService(s.banco, r.agora)
	nova, err := planilhas.NovaPlanilha(ctx)
	if err != nil {
		t.Fatal(err)
	}
	linha := linhaDe(t, painelDe(t, planilhas, nova.ID), "2026-10-20")[0]
	linha.Atividade = "feriado"
	if _, err := planilhas.SalvarLinha(ctx, linha); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SalvarNotificacoes(ctx, ConfigNotificacoes{Modo: "logon"}); err != nil {
		t.Fatal(err)
	}
	if err := s.verificar(ctx); err != nil || n.total() != 0 {
		t.Fatalf("feriado lembrou: %d, %v", n.total(), err)
	}
}

// RN10: feriado cadastrado ou férias calam o lembrete mesmo sem planilha.
func TestLembreteFeriadoEFeriasCadastrados(t *testing.T) {
	s, n, _, r, _ := novoLembreteTeste(t)
	ctx := context.Background()
	if _, err := s.SalvarNotificacoes(ctx, ConfigNotificacoes{Modo: "logon"}); err != nil {
		t.Fatal(err)
	}
	feriados := NewFeriadoService(s.banco, r.agora)
	if _, err := feriados.SalvarFeriado(ctx, FeriadoTela{Data: "2026-10-20", Motivo: "Ponte"}); err != nil {
		t.Fatal(err)
	}
	if err := s.verificar(ctx); err != nil || n.total() != 0 {
		t.Fatalf("feriado lembrou: %d, %v", n.total(), err)
	}
	r.ir("2026-11-02 09:00") // Finados, calculado
	if err := s.verificar(ctx); err != nil || n.total() != 0 {
		t.Fatalf("Finados lembrou: %d, %v", n.total(), err)
	}
	if _, err := feriados.SalvarFerias(ctx, FeriasTela{Inicio: "2026-11-03", Fim: "2026-11-04"}); err != nil {
		t.Fatal(err)
	}
	r.ir("2026-11-03 09:00")
	if err := s.verificar(ctx); err != nil || n.total() != 0 {
		t.Fatalf("férias lembraram: %d, %v", n.total(), err)
	}
	r.ir("2026-11-05 09:00")
	if err := s.verificar(ctx); err != nil || n.total() != 1 {
		t.Fatalf("dia comum: %d, %v", n.total(), err)
	}
}

func TestLembreteAdiarELancar(t *testing.T) {
	s, n, _, r, aberturas := novoLembreteTeste(t)
	ctx := context.Background()
	if _, err := s.SalvarNotificacoes(ctx, ConfigNotificacoes{Modo: "logon"}); err != nil {
		t.Fatal(err)
	}
	if err := s.verificar(ctx); err != nil || n.total() != 1 {
		t.Fatalf("logon = %d, %v", n.total(), err)
	}
	s.Responder(AcaoAdiar) // 09:00 → 09:30 (RF15)
	r.ir("2026-10-20 09:29")
	_ = s.verificar(ctx)
	if n.total() != 1 {
		t.Fatal("adiado saiu antes da hora")
	}
	r.ir("2026-10-20 09:30")
	if err := s.verificar(ctx); err != nil || n.total() != 2 {
		t.Fatalf("adiado = %d, %v", n.total(), err)
	}
	r.ir("2026-10-20 10:30")
	_ = s.verificar(ctx)
	if n.total() != 2 {
		t.Fatal("adiamento é de uma vez só")
	}
	s.Responder(AcaoLancar)
	s.Responder("DEFAULT_ACTION")
	if *aberturas != 2 {
		t.Fatalf("abrir dia = %d", *aberturas)
	}
}

func TestLembreteFalhaAoNotificarNaoRepete(t *testing.T) {
	s, n, _, _, _ := novoLembreteTeste(t)
	ctx := context.Background()
	if _, err := s.SalvarNotificacoes(ctx, ConfigNotificacoes{Modo: "logon"}); err != nil {
		t.Fatal(err)
	}
	n.erro = errors.New("notificações desativadas")
	if err := s.verificar(ctx); err == nil {
		t.Fatal("erro do toast deveria voltar")
	}
	if err := s.verificar(ctx); err != nil || n.total() != 1 {
		t.Fatalf("repetiu: %d, %v", n.total(), err)
	}
}

func TestSalvarNotificacoes(t *testing.T) {
	s, n, inicio, _, _ := novoLembreteTeste(t)
	ctx := context.Background()
	if _, err := s.SalvarNotificacoes(ctx, ConfigNotificacoes{Modo: "horario", Horario: "25:00"}); !errors.Is(err, domain.ErrHorarioInvalido) {
		t.Fatalf("horário inválido = %v", err)
	}
	inicio.erro = errors.New("registro negado")
	if _, err := s.SalvarNotificacoes(ctx, ConfigNotificacoes{Modo: "logon"}); err == nil {
		t.Fatal("falha ao ligar o início deveria voltar")
	}
	if c, _ := s.Notificacoes(ctx); c.Modo != "desligado" {
		t.Fatalf("gravou mesmo com erro: %+v", c)
	}
	inicio.erro = nil
	// RN11: logon liga Iniciar com o sistema; voltar a Horário não desliga.
	c, err := s.SalvarNotificacoes(ctx, ConfigNotificacoes{Modo: "logon"})
	if ativo, _ := inicio.Ativo(); err != nil || !c.IniciarComSistema || !ativo {
		t.Fatalf("logon = %+v, %v", c, err)
	}
	if c, _ = s.SalvarNotificacoes(ctx, ConfigNotificacoes{Modo: "horario", Horario: "08:00"}); !c.IniciarComSistema {
		t.Fatalf("horário desligou o início: %+v", c)
	}
	// Notificacoes lê o registro real (desligado por fora do app).
	_ = inicio.Desativar()
	if c, _ = s.Notificacoes(ctx); c.IniciarComSistema {
		t.Fatalf("deveria refletir o registro: %+v", c)
	}
	if err := s.TestarNotificacao(); err != nil || n.total() != 1 {
		t.Fatalf("testar = %d, %v", n.total(), err)
	}
	fechado := NewLembreteService(NewBanco(nil), time.Now, n, inicio, func() {})
	if _, err := fechado.Notificacoes(ctx); !errors.Is(err, errBancoFechado) {
		t.Fatalf("fechado = %v", err)
	}
	if _, err := fechado.SalvarNotificacoes(ctx, ConfigNotificacoes{}); !errors.Is(err, errBancoFechado) {
		t.Fatalf("fechado = %v", err)
	}
	if err := fechado.verificar(ctx); err != nil {
		t.Fatalf("banco fechado só espera: %v", err)
	}
}

// Ao iniciar, confere na hora (modo logon) e para no desligamento.
func TestLembreteServiceStartup(t *testing.T) {
	s, n, _, _, _ := novoLembreteTeste(t)
	ctx := context.Background()
	if _, err := s.SalvarNotificacoes(ctx, ConfigNotificacoes{Modo: "logon"}); err != nil {
		t.Fatal(err)
	}
	if err := s.ServiceStartup(ctx, application.ServiceOptions{}); err != nil {
		t.Fatal(err)
	}
	limite := time.Now().Add(5 * time.Second)
	for n.total() == 0 && time.Now().Before(limite) {
		time.Sleep(20 * time.Millisecond)
	}
	if err := s.ServiceShutdown(); err != nil || n.total() != 1 {
		t.Fatalf("startup = %d, %v", n.total(), err)
	}
	if err := (&LembreteService{}).ServiceShutdown(); err != nil {
		t.Fatal(err)
	}
}

type toastFalso struct {
	categorias []notifications.NotificationCategory
	enviados   []notifications.NotificationOptions
	erro       error
}

func (f *toastFalso) RegisterNotificationCategory(c notifications.NotificationCategory) error {
	f.categorias = append(f.categorias, c)
	return f.erro
}

func (f *toastFalso) SendNotificationWithActions(o notifications.NotificationOptions) error {
	f.enviados = append(f.enviados, o)
	return nil
}

func TestToastWails(t *testing.T) {
	f := &toastFalso{}
	toast := NewToastWails(f)
	for range 2 {
		if err := toast.Notificar("x"); err != nil {
			t.Fatal(err)
		}
	}
	if len(f.categorias) != 1 || f.categorias[0].Actions[0].ID != AcaoAdiar || f.categorias[0].Actions[0].Title != "Adiar 30 min" {
		t.Fatalf("categoria = %+v", f.categorias)
	}
	if len(f.enviados) != 2 || f.enviados[0].Title != "Timesheet" || f.enviados[0].Body != "No que estamos trabalhando hoje?" || f.enviados[0].CategoryID != CategoriaLembrete {
		t.Fatalf("toast = %+v", f.enviados)
	}
	ruim := NewToastWails(&toastFalso{erro: errors.New("sem COM")})
	if err := ruim.Notificar("x"); err == nil {
		t.Fatal("erro da categoria deveria voltar")
	}

	resposta := func(acao string, erro error) notifications.NotificationResult {
		return notifications.NotificationResult{Response: notifications.NotificationResponse{ActionIdentifier: acao}, Error: erro}
	}
	if AcaoDaResposta(resposta(AcaoAdiar, nil)) != AcaoAdiar ||
		AcaoDaResposta(resposta(notifications.DefaultActionIdentifier, nil)) != AcaoLancar ||
		AcaoDaResposta(resposta(AcaoAdiar, errors.New("x"))) != AcaoLancar {
		t.Fatal("tradução da resposta")
	}
}

type autostartFalso struct {
	opcoes application.AutostartOptions
	ativo  bool
}

func (a *autostartFalso) EnableWithOptions(o application.AutostartOptions) error {
	a.opcoes, a.ativo = o, true
	return nil
}
func (a *autostartFalso) Disable() error           { a.ativo = false; return nil }
func (a *autostartFalso) IsEnabled() (bool, error) { return a.ativo, nil }

func TestInicioWailsEArgumentos(t *testing.T) {
	falso := &autostartFalso{}
	inicio := &InicioWails{gerenciador: func() gerenciadorAutostart { return falso }}
	if err := inicio.Ativar(); err != nil || len(falso.opcoes.Arguments) != 1 || falso.opcoes.Arguments[0] != ArgSegundoPlano {
		t.Fatalf("ativar = %+v, %v", falso.opcoes, err)
	}
	if ativo, _ := inicio.Ativo(); !ativo {
		t.Fatal("ativo")
	}
	if err := inicio.Desativar(); err != nil || falso.ativo {
		t.Fatal("desativar")
	}
	if NewInicioWails() == nil {
		t.Fatal("construtor")
	}
	if !AbertoPeloSistema([]string{"timesheet.exe", ArgSegundoPlano}) || AbertoPeloSistema([]string{"timesheet.exe"}) {
		t.Fatal("argumento de segundo plano")
	}
	respostas := make(chan string, 1)
	if err := (&NotificadorE2E{Responder: func(a string) { respostas <- a }}).Notificar("x"); err != nil || <-respostas != AcaoLancar {
		t.Fatal("dublê do e2e clica no toast")
	}
	if !ModoE2E(func(string) string { return "9222" }) || ModoE2E(func(string) string { return "" }) {
		t.Fatal("modo e2e")
	}
}

func TestTempoDoToast(t *testing.T) {
	s, _, _, _, _ := novoLembreteTeste(t)
	ctx := context.Background()
	c, err := s.SalvarNotificacoes(ctx, ConfigNotificacoes{Modo: "desligado", ToastSegundos: 5})
	if err != nil || c.ToastSegundos != 5 {
		t.Fatalf("salvo = %+v, %v", c, err)
	}
	if lido, _ := s.Notificacoes(ctx); lido.ToastSegundos != 5 {
		t.Fatalf("lido = %+v", lido)
	}
	if _, err := s.SalvarNotificacoes(ctx, ConfigNotificacoes{Modo: "desligado", ToastSegundos: 31}); !errors.Is(err, domain.ErrTempoToast) {
		t.Fatalf("31 s = %v", err)
	}
	if lido, _ := s.Notificacoes(ctx); lido.ToastSegundos != 5 {
		t.Fatalf("recusado mudou o tempo: %+v", lido)
	}
}
