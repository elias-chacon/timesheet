package app

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/elias-chacon/timesheet/internal/domain"
	"github.com/elias-chacon/timesheet/internal/store"
)

func novoServico(t *testing.T) (*PlanilhaService, *Banco) {
	t.Helper()
	ctx := context.Background()
	caminho := filepath.Join(t.TempDir(), "timesheet.db")
	banco := NewBanco(func(ctx context.Context) (*store.Store, error) { return store.Abrir(ctx, caminho) })
	if err := banco.ServiceStartup(ctx, application.ServiceOptions{}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = banco.ServiceShutdown() })
	return NewPlanilhaService(banco, agoraTeste), banco
}

// agoraTeste é o "agora" fixo dos testes: 20/10/2026, no período 16-10 a 15-11.
func agoraTeste() time.Time { return time.Date(2026, 10, 20, 9, 0, 0, 0, time.UTC) }

func painelDe(t *testing.T, s *PlanilhaService, id int64) Painel {
	t.Helper()
	p, err := s.Painel(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func linhaDe(t *testing.T, p Painel, data string) []Linha {
	t.Helper()
	var doDia []Linha
	for _, l := range p.Linhas {
		if l.Data == data {
			doDia = append(doDia, l)
		}
	}
	return doDia
}

func TestBancoFechado(t *testing.T) {
	s := NewPlanilhaService(NewBanco(nil), time.Now)
	ctx := context.Background()
	if _, err := s.Planilhas(ctx); !errors.Is(err, errBancoFechado) {
		t.Fatalf("Planilhas = %v", err)
	}
	if _, err := s.NovaPlanilha(ctx); !errors.Is(err, errBancoFechado) {
		t.Fatalf("NovaPlanilha = %v", err)
	}
	if _, err := s.Painel(ctx, 1); !errors.Is(err, errBancoFechado) {
		t.Fatalf("Linhas = %v", err)
	}
	if _, err := s.SalvarLinha(ctx, Linha{}); !errors.Is(err, errBancoFechado) {
		t.Fatalf("SalvarLinha = %v", err)
	}
	if _, err := s.DividirDia(ctx, 1); !errors.Is(err, errBancoFechado) {
		t.Fatalf("DividirDia = %v", err)
	}
	if _, err := s.ExcluirLinha(ctx, 1); !errors.Is(err, errBancoFechado) {
		t.Fatalf("ExcluirLinha = %v", err)
	}
	if _, err := s.ProjetosSistemas(ctx); !errors.Is(err, errBancoFechado) {
		t.Fatalf("ProjetosSistemas = %v", err)
	}
	if err := NewBanco(nil).ServiceShutdown(); err != nil {
		t.Fatalf("ServiceShutdown sem banco = %v", err)
	}
}

func TestBancoErroAoAbrir(t *testing.T) {
	falha := errors.New("falhou")
	b := NewBanco(func(context.Context) (*store.Store, error) { return nil, falha })
	if err := b.ServiceStartup(context.Background(), application.ServiceOptions{}); !errors.Is(err, falha) {
		t.Fatalf("ServiceStartup = %v", err)
	}
}

func TestNovaPlanilhaSegueOUltimoPeriodo(t *testing.T) {
	s, _ := novoServico(t)
	ctx := context.Background()
	primeira, err := s.NovaPlanilha(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if primeira.Inicio != "2026-10-16" || primeira.Fim != "2026-11-15" || primeira.Titulo != "16-10-2026 a 15-11-2026" {
		t.Fatalf("primeira = %+v", primeira)
	}
	segunda, err := s.NovaPlanilha(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if segunda.Inicio != "2026-11-16" || segunda.Fim != "2026-12-15" {
		t.Fatalf("segunda = %+v", segunda)
	}
	lista, err := s.Planilhas(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(lista) != 2 || lista[0].ID != segunda.ID || lista[1].ID != primeira.ID {
		t.Fatalf("lista = %+v", lista)
	}
	painel, err := s.Painel(ctx, primeira.ID)
	if err != nil {
		t.Fatal(err)
	}
	linhas := painel.Linhas
	if painel.Planilha.ID != primeira.ID || painel.Cabecalho.Titulo != "Timesheet" || len(painel.Dias) != 31 {
		t.Fatalf("painel = %+v", painel.Planilha)
	}
	// 02/11 (Finados, segunda) já vem preenchido como Feriado (RF26): 20 pendências e 160 h previstas.
	if painel.Indicadores.DiasUteis != 21 || painel.Indicadores.Pendencias != 20 || painel.Indicadores.HorasPrevistas != "160:00" ||
		painel.Indicadores.Ausencias != 1 {
		t.Fatalf("indicadores = %+v", painel.Indicadores)
	}
	if len(linhas) != 31 || linhas[0].Dia != "sex" || linhas[1].FimDeSemana != true || linhas[0].Horas != "" {
		t.Fatalf("linhas = %d, %+v", len(linhas), linhas[:2])
	}
}

func TestSalvarDividirExcluir(t *testing.T) {
	s, _ := novoServico(t)
	ctx := context.Background()
	p, err := s.NovaPlanilha(ctx)
	if err != nil {
		t.Fatal(err)
	}
	linhas := painelDe(t, s, p.ID)
	dia := linhaDe(t, linhas, "2026-10-20")[0]

	dia.Ticket, dia.Atividade, dia.Tarefa = " PROJ-7 ", "desenvolvimento", " código "
	linhas, err = s.SalvarLinha(ctx, dia)
	if err != nil {
		t.Fatal(err)
	}
	salva := linhaDe(t, linhas, "2026-10-20")[0]
	if salva.Ticket != "PROJ-7" || salva.Tarefa != "código" || salva.Horas != "08:00" {
		t.Fatalf("salva = %+v", salva)
	}

	linhas, err = s.DividirDia(ctx, salva.ID)
	if err != nil {
		t.Fatal(err)
	}
	doDia := linhaDe(t, linhas, "2026-10-20")
	if len(doDia) != 2 || doDia[1].Ordem != 2 {
		t.Fatalf("dividido = %+v", doDia)
	}
	nova := doDia[1]
	nova.Ticket, nova.Ajuste = "PROJ-8", "+1h"
	linhas, err = s.SalvarLinha(ctx, nova)
	if err != nil {
		t.Fatal(err)
	}
	doDia = linhaDe(t, linhas, "2026-10-20")
	if doDia[0].Horas != "04:00" || doDia[1].Horas != "05:00" {
		t.Fatalf("horas divididas = %s, %s", doDia[0].Horas, doDia[1].Horas)
	}

	linhas, err = s.ExcluirLinha(ctx, doDia[1].ID)
	if err != nil {
		t.Fatal(err)
	}
	doDia = linhaDe(t, linhas, "2026-10-20")
	if len(doDia) != 1 || doDia[0].Horas != "08:00" {
		t.Fatalf("após excluir = %+v", doDia)
	}

	// Única linha do dia (RN25): excluir limpa os campos e salva; o dia continua.
	unica := doDia[0]
	unica.ProjetoSistema, unica.ElementoPEP, unica.Atividade, unica.Tarefa, unica.Ajuste = "ABC", "PEP-1", "Revisão", "Detalhe", "+1h"
	if linhas, err = s.SalvarLinha(ctx, unica); err != nil {
		t.Fatal(err)
	}
	linhas, err = s.ExcluirLinha(ctx, unica.ID)
	if err != nil {
		t.Fatalf("excluir única = %v", err)
	}
	doDia = linhaDe(t, linhas, "2026-10-20")
	if len(doDia) != 1 || doDia[0].ID != unica.ID {
		t.Fatalf("o dia deveria continuar com a mesma linha: %+v", doDia)
	}
	if l := doDia[0]; l.Ticket != "" || l.ProjetoSistema != "" || l.ElementoPEP != "" || l.Atividade != "" ||
		l.Tarefa != "" || l.Ajuste != "" || l.Horas != "" || l.SituacaoDia != "pendente" {
		t.Fatalf("linha não ficou limpa: %+v", l)
	}
}

func TestSalvarLinhaMudaDeData(t *testing.T) {
	s, _ := novoServico(t)
	ctx := context.Background()
	p, _ := s.NovaPlanilha(ctx)
	linhas := painelDe(t, s, p.ID)
	linhas, _ = s.DividirDia(ctx, linhaDe(t, linhas, "2026-10-20")[0].ID)
	movida := linhaDe(t, linhas, "2026-10-20")[1]
	movida.Data = "2026-10-21"
	linhas, err := s.SalvarLinha(ctx, movida)
	if err != nil {
		t.Fatal(err)
	}
	destino := linhaDe(t, linhas, "2026-10-21")
	if len(destino) != 2 || destino[1].ID != movida.ID || destino[1].Ordem != 2 {
		t.Fatalf("destino = %+v", destino)
	}
}

func TestSalvarLinhaRecusa(t *testing.T) {
	s, _ := novoServico(t)
	ctx := context.Background()
	p, _ := s.NovaPlanilha(ctx)
	linhas := painelDe(t, s, p.ID)
	base := linhas.Linhas[0]

	foraDoPeriodo := base
	foraDoPeriodo.Data = "2026-11-16"
	if _, err := s.SalvarLinha(ctx, foraDoPeriodo); !errors.Is(err, domain.ErrForaDoPeriodo) {
		t.Errorf("fora do período = %v", err)
	}
	dataRuim := base
	dataRuim.Data = "16/10/2026"
	if _, err := s.SalvarLinha(ctx, dataRuim); err == nil {
		t.Error("data inválida aceita")
	}
	inexistente := base
	inexistente.ID = 99999
	if _, err := s.SalvarLinha(ctx, inexistente); !errors.Is(err, store.ErrNaoEncontrado) {
		t.Errorf("inexistente = %v", err)
	}
	if _, err := s.DividirDia(ctx, 99999); !errors.Is(err, store.ErrNaoEncontrado) {
		t.Errorf("dividir inexistente = %v", err)
	}
	if _, err := s.ExcluirLinha(ctx, 99999); !errors.Is(err, store.ErrNaoEncontrado) {
		t.Errorf("excluir inexistente = %v", err)
	}
}

func TestProjetosSistemas(t *testing.T) {
	s, banco := novoServico(t)
	ctx := context.Background()
	if nomes, err := s.ProjetosSistemas(ctx); err != nil || len(nomes) != 0 {
		t.Fatalf("banco novo: %v, %v", nomes, err)
	}
	st, err := banco.store()
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SalvarProjetosSistemas(ctx, []string{"ABC", "XYZ"}); err != nil {
		t.Fatal(err)
	}
	if nomes, err := s.ProjetosSistemas(ctx); err != nil || strings.Join(nomes, ",") != "ABC,XYZ" {
		t.Fatalf("ProjetosSistemas = %v, %v", nomes, err)
	}
}

func TestPainelComLogoEInexistente(t *testing.T) {
	s, banco := novoServico(t)
	ctx := context.Background()
	st, _ := banco.store()
	padrao, err := st.Padrao(ctx)
	if err != nil {
		t.Fatal(err)
	}
	padrao.Logo = &domain.Logo{Conteudo: []byte("png"), Mime: "image/png"}
	if err := st.SalvarPadrao(ctx, padrao); err != nil {
		t.Fatal(err)
	}
	p, err := s.NovaPlanilha(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if logo := painelDe(t, s, p.ID).Logo; logo != "data:image/png;base64,cG5n" {
		t.Fatalf("logo = %q", logo)
	}
	if _, err := s.Painel(ctx, 99999); !errors.Is(err, store.ErrNaoEncontrado) {
		t.Fatalf("inexistente = %v", err)
	}
}

func TestPreviaHoras(t *testing.T) {
	s, _ := novoServico(t)
	ctx := context.Background()
	p, _ := s.NovaPlanilha(ctx)
	dia := linhaDe(t, painelDe(t, s, p.ID), "2026-10-20")[0]

	previa, err := s.PreviaHoras(ctx, dia)
	if err != nil || previa.Horas != "" || previa.Motivo != "sem ticket: linha não soma horas" {
		t.Fatalf("sem ticket = %+v, %v", previa, err)
	}

	painel, _ := s.DividirDia(ctx, dia.ID)
	dia.Ticket, dia.Ajuste = "PROJ-1", "+1h"
	previa, err = s.PreviaHoras(ctx, dia)
	if err != nil || previa.Horas != "05:00" || previa.Motivo != "8h ÷ 2 linhas no dia + 1h" || previa.ErroAjuste != "" {
		t.Fatalf("dividido = %+v, %v", previa, err)
	}

	dia.Ajuste = "1h"
	if previa, err = s.PreviaHoras(ctx, dia); err != nil || previa.ErroAjuste == "" || previa.Horas != "" {
		t.Fatalf("ajuste inválido = %+v, %v", previa, err)
	}
	dia.Ajuste = "-6h"
	if previa, _ = s.PreviaHoras(ctx, dia); previa.ErroAjuste == "" {
		t.Fatalf("horas negativas = %+v", previa)
	}
	if len(painel.Linhas) == 0 {
		t.Fatal("painel vazio")
	}
	if _, err := s.PreviaHoras(ctx, Linha{ID: 99999}); !errors.Is(err, store.ErrNaoEncontrado) {
		t.Fatalf("inexistente = %v", err)
	}
	if got := s.Ausencias(); len(got) != 5 || got[0] != "Férias" {
		t.Fatalf("ausências = %v", got)
	}
}

// Clique no lembrete (RN14): cria a planilha de hoje se faltar e escolhe a linha do dia.
func TestAbrirHoje(t *testing.T) {
	s, banco := novoServico(t)
	ctx := context.Background()
	st, _ := banco.store()
	// Lacuna: só existe um período antigo; cria o de hoje (16-10), não o seguinte ao antigo.
	antiga, linhas := domain.NovaPlanilha(nil, time.Date(2026, 8, 20, 0, 0, 0, 0, time.UTC), agoraTeste(), domain.Padrao{})
	if _, err := st.CriarPlanilha(ctx, antiga, linhas); err != nil {
		t.Fatal(err)
	}

	r, err := s.AbrirHoje(ctx)
	if err != nil || !r.Criada || r.Planilha.Titulo != "16-10-2026 a 15-11-2026" || r.Aviso != "" {
		t.Fatalf("primeira = %+v, %v", r, err)
	}
	linha := linhaPorID(t, painelDe(t, s, r.Planilha.ID), r.LinhaID)
	if linha.Data != "2026-10-20" {
		t.Fatalf("linha de hoje = %+v", linha)
	}

	// Dia com ticket: abre a última linha do dia, com aviso.
	linha.Ticket = "PROJ-1"
	if _, err := s.SalvarLinha(ctx, linha); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DividirDia(ctx, linha.ID); err != nil {
		t.Fatal(err)
	}
	r, err = s.AbrirHoje(ctx)
	if err != nil || r.Criada || r.LinhaID == linha.ID ||
		r.Aviso != "Dia já tem 1 lançamento(s). Use Dividir dia para incluir outra task" {
		t.Fatalf("com ticket = %+v, %v", r, err)
	}
	if d := linhaPorID(t, painelDe(t, s, r.Planilha.ID), r.LinhaID); d.Data != "2026-10-20" || d.Ordem != 2 {
		t.Fatalf("última linha = %+v", d)
	}
	if _, err := NewPlanilhaService(NewBanco(nil), agoraTeste).AbrirHoje(ctx); !errors.Is(err, errBancoFechado) {
		t.Fatalf("banco fechado = %v", err)
	}
}

func linhaPorID(t *testing.T, p Painel, id int64) Linha {
	t.Helper()
	for _, l := range p.Linhas {
		if l.ID == id {
			return l
		}
	}
	t.Fatalf("linha %d não está no painel", id)
	return Linha{}
}
