package app

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/elias-chacon/timesheet/internal/domain"
	"github.com/elias-chacon/timesheet/internal/store"
)

// linhaNoDia devolve a única linha da data no painel.
func linhaNoDia(t *testing.T, s *PlanilhaService, planilha int64, data string) Linha {
	t.Helper()
	linhas := linhaDe(t, painelDe(t, s, planilha), data)
	if len(linhas) != 1 {
		t.Fatalf("%s: %d linhas", data, len(linhas))
	}
	return linhas[0]
}

func feriadoPorMotivo(t *testing.T, aba AbaFeriados, motivo string) FeriadoTela {
	t.Helper()
	for _, f := range aba.Nacionais {
		if f.Motivo == motivo {
			return f
		}
	}
	t.Fatalf("feriado %q não está na aba: %+v", motivo, aba.Nacionais)
	return FeriadoTela{}
}

// Feriados nacionais (RF23, RN32, RN39) e preenchimento automático (RF26, RN33).
func TestFeriadosNacionaisPreenchem(t *testing.T) {
	planilhas, banco := novoServico(t)
	s := NewFeriadoService(banco, agoraTeste)
	ctx := context.Background()
	nova, err := planilhas.NovaPlanilha(ctx) // 16-10 a 15-11-2026
	if err != nil {
		t.Fatal(err)
	}
	if l := linhaNoDia(t, planilhas, nova.ID, "2026-11-02"); l.Atividade != "Feriado" || l.Tarefa != "Finados" {
		t.Fatalf("Finados na planilha nova = %+v", l)
	}

	aba, err := s.AbaFeriados(ctx, 2020) // ano passado vira o corrente (RN42)
	if err != nil || aba.Ano != 2026 || aba.AnoAtual != 2026 || len(aba.Nacionais) != 14 || len(aba.Ferias) != 0 {
		t.Fatalf("aba = %+v, %v", aba, err)
	}
	if f := feriadoPorMotivo(t, aba, "Carnaval"); !f.Facultativo || f.Origem != "calculado" {
		t.Fatalf("Carnaval = %+v", f)
	}

	// Incluir: preenche o dia; editar: limpa o antigo e preenche o novo.
	r, err := s.SalvarFeriado(ctx, FeriadoTela{Data: "2026-11-03", Motivo: " Ponte "})
	if err != nil || r.Preenchidos != 1 {
		t.Fatalf("incluir = %+v, %v", r, err)
	}
	ponte := feriadoPorMotivo(t, mustAba(t, s, 2026), "Ponte")
	ponte.Data = "2026-11-04"
	if r, err = s.SalvarFeriado(ctx, ponte); err != nil || r.Preenchidos != 1 || r.Limpos != 1 {
		t.Fatalf("editar = %+v, %v", r, err)
	}
	if l := linhaNoDia(t, planilhas, nova.ID, "2026-11-03"); l.Atividade != "" {
		t.Fatalf("dia antigo da ponte = %+v", l)
	}
	l := linhaNoDia(t, planilhas, nova.ID, "2026-11-04")
	if l.Atividade != "Feriado" || l.Tarefa != "Ponte" {
		t.Fatalf("dia novo da ponte = %+v", l)
	}
	// O usuário edita a linha: ela deixa de ser automática e fica ao excluir o feriado.
	l.Tarefa = "Ponte (combinado)"
	if _, err := planilhas.SalvarLinha(ctx, l); err != nil {
		t.Fatal(err)
	}
	if r, err = s.ExcluirFeriado(ctx, ponte.ID); err != nil || r.Limpos != 0 {
		t.Fatalf("excluir ponte = %+v, %v", r, err)
	}
	if l := linhaNoDia(t, planilhas, nova.ID, "2026-11-04"); l.Tarefa != "Ponte (combinado)" {
		t.Fatalf("linha editada = %+v", l)
	}

	// Calculado excluído: limpa e não volta naquele ano, nem pelo Aplicar (RN32).
	finados := feriadoPorMotivo(t, mustAba(t, s, 2026), "Finados")
	if r, err = s.ExcluirFeriado(ctx, finados.ID); err != nil || r.Limpos != 1 {
		t.Fatalf("excluir Finados = %+v, %v", r, err)
	}
	if r, err = s.AplicarFeriados(ctx); err != nil || r.Preenchidos != 0 {
		t.Fatalf("aplicar = %+v, %v", r, err)
	}
	if l := linhaNoDia(t, planilhas, nova.ID, "2026-11-02"); l.Atividade != "" {
		t.Fatalf("Finados voltou: %+v", l)
	}
	if len(mustAba(t, s, 2026).Nacionais) != 13 {
		t.Fatal("Finados excluído continua na aba")
	}
	if _, err := s.ExcluirFeriado(ctx, finados.ID); !errors.Is(err, store.ErrNaoEncontrado) {
		t.Fatalf("excluir de novo = %v", err)
	}

	// Calculado editado vira manual.
	natal := feriadoPorMotivo(t, mustAba(t, s, 2026), "Natal")
	natal.Motivo = "Natal (editado)"
	if _, err := s.SalvarFeriado(ctx, natal); err != nil {
		t.Fatal(err)
	}
	if f := feriadoPorMotivo(t, mustAba(t, s, 2026), "Natal (editado)"); f.Origem != "manual" {
		t.Fatalf("calculado editado = %+v", f)
	}

	// Recusas: ano passado, repetido, data inválida.
	if _, err := s.SalvarFeriado(ctx, FeriadoTela{Data: "2025-12-31", Motivo: "x"}); !errors.Is(err, ErrAnoPassado) {
		t.Fatalf("ano passado = %v", err)
	}
	if _, err := s.SalvarFeriado(ctx, FeriadoTela{Data: "2026-12-25", Motivo: "x"}); !errors.Is(err, domain.ErrFeriadoRepetido) {
		t.Fatalf("repetido = %v", err)
	}
	if _, err := s.SalvarFeriado(ctx, FeriadoTela{Data: "25/12/2026", Motivo: "x"}); err == nil {
		t.Fatal("data fora do formato passou")
	}
}

func mustAba(t *testing.T, s *FeriadoService, ano int) AbaFeriados {
	t.Helper()
	aba, err := s.AbaFeriados(context.Background(), ano)
	if err != nil {
		t.Fatal(err)
	}
	return aba
}

// Feriado que repete aparece em todos os anos a partir do seu (RN32).
func TestFeriadoQueRepete(t *testing.T) {
	_, banco := novoServico(t)
	s := NewFeriadoService(banco, agoraTeste)
	ctx := context.Background()
	if _, err := s.SalvarFeriado(ctx, FeriadoTela{Data: "2026-01-24", Motivo: "Aniversário", Repete: true}); err != nil {
		t.Fatal(err)
	}
	f := feriadoPorMotivo(t, mustAba(t, s, 2028), "Aniversário")
	if f.Data != "2028-01-24" || !f.Repete {
		t.Fatalf("em 2028 = %+v", f)
	}
	// Editar o motivo vendo 2028 mantém o início em 2026.
	f.Motivo = "Aniversário da cidade"
	if _, err := s.SalvarFeriado(ctx, f); err != nil {
		t.Fatal(err)
	}
	if g := feriadoPorMotivo(t, mustAba(t, s, 2026), "Aniversário da cidade"); g.Data != "2026-01-24" {
		t.Fatalf("em 2026 depois de editar = %+v", g)
	}
}

// Férias (RF25): dias úteis com "Férias"; dia do usuário não é alterado e
// aparece no aviso; excluir limpa; período passado não muda (RN42).
func TestFeriasPreenchem(t *testing.T) {
	planilhas, banco := novoServico(t)
	s := NewFeriadoService(banco, agoraTeste)
	ctx := context.Background()
	nova, err := planilhas.NovaPlanilha(ctx)
	if err != nil {
		t.Fatal(err)
	}
	l := linhaNoDia(t, planilhas, nova.ID, "2026-10-28")
	l.Ticket = "ABC-1"
	if _, err := planilhas.SalvarLinha(ctx, l); err != nil {
		t.Fatal(err)
	}
	r, err := s.SalvarFerias(ctx, FeriasTela{Inicio: "2026-10-26", Fim: "2026-11-01", Observacao: "Viagem"})
	if err != nil || r.Preenchidos != 4 || strings.Join(r.NaoAlterados, ",") != "28/10/2026" {
		t.Fatalf("férias = %+v, %v", r, err)
	}
	if l := linhaNoDia(t, planilhas, nova.ID, "2026-10-26"); l.Atividade != "Férias" || l.Tarefa != "Viagem" {
		t.Fatalf("26/10 = %+v", l)
	}
	if l := linhaNoDia(t, planilhas, nova.ID, "2026-10-31"); l.Atividade != "" {
		t.Fatalf("sábado = %+v", l)
	}
	aba := mustAba(t, s, 2026)
	if len(aba.Ferias) != 1 || aba.Ferias[0].DiasUteis != 5 {
		t.Fatalf("aba férias = %+v", aba.Ferias)
	}
	if _, err := s.SalvarFerias(ctx, FeriasTela{Inicio: "2026-10-30", Fim: "2026-11-05"}); !errors.Is(err, domain.ErrFeriasInvalidas) {
		t.Fatalf("sobreposta = %v", err)
	}
	if _, err := s.SalvarFerias(ctx, FeriasTela{Inicio: "2025-12-01", Fim: "2025-12-05"}); !errors.Is(err, ErrAnoPassado) {
		t.Fatalf("ano passado = %v", err)
	}

	// Um mês depois, 16-10 a 15-11 já é passado: nada muda nele (RN42).
	depois := NewFeriadoService(banco, func() time.Time { return time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC) })
	if r, err = depois.ExcluirFerias(ctx, aba.Ferias[0].ID); err != nil || r.Limpos != 0 {
		t.Fatalf("excluir com o período passado = %+v, %v", r, err)
	}
	if l := linhaNoDia(t, planilhas, nova.ID, "2026-10-26"); l.Atividade != "Férias" {
		t.Fatalf("período passado mudou: %+v", l)
	}

	// No presente, excluir limpa.
	if _, err := s.SalvarFerias(ctx, FeriasTela{Inicio: "2026-11-09", Fim: "2026-11-10"}); err != nil {
		t.Fatal(err)
	}
	aba = mustAba(t, s, 2026)
	if r, err = s.ExcluirFerias(ctx, aba.Ferias[0].ID); err != nil || r.Limpos != 2 {
		t.Fatalf("excluir = %+v, %v", r, err)
	}
	if _, err := s.ExcluirFerias(ctx, aba.Ferias[0].ID); !errors.Is(err, store.ErrNaoEncontrado) {
		t.Fatalf("excluir de novo = %v", err)
	}
}

func TestFeriadoServiceBancoFechado(t *testing.T) {
	s := NewFeriadoService(NewBanco(nil), agoraTeste)
	ctx := context.Background()
	if _, err := s.AbaFeriados(ctx, 2026); !errors.Is(err, errBancoFechado) {
		t.Errorf("aba = %v", err)
	}
	if _, err := s.AplicarFeriados(ctx); !errors.Is(err, errBancoFechado) {
		t.Errorf("aplicar = %v", err)
	}
	if _, err := s.SalvarFeriado(ctx, FeriadoTela{}); !errors.Is(err, errBancoFechado) {
		t.Errorf("salvar = %v", err)
	}
	if _, err := s.SalvarFerias(ctx, FeriasTela{}); !errors.Is(err, errBancoFechado) {
		t.Errorf("salvar férias = %v", err)
	}
	if _, err := s.ExcluirFeriado(ctx, 1); !errors.Is(err, errBancoFechado) {
		t.Errorf("excluir = %v", err)
	}
	if _, err := s.ExcluirFerias(ctx, 1); !errors.Is(err, errBancoFechado) {
		t.Errorf("excluir férias = %v", err)
	}
}
