package domain

import (
	"strings"
	"testing"
	"time"
)

func TestPeriodoDoTitulo(t *testing.T) {
	p, ok := PeriodoDoTitulo(" 16-10-2026 a 15-11-2026 ")
	if !ok || p.Titulo() != "16-10-2026 a 15-11-2026" {
		t.Fatalf("válido = %v, %v", p, ok)
	}
	// Outro dia de início e o período curto da troca de dia (RN28).
	for _, titulo := range []string{"01-10-2026 a 31-10-2026", "16-01-2027 a 31-01-2027", "05-02-2027 a 04-03-2027"} {
		if _, ok := PeriodoDoTitulo(titulo); !ok {
			t.Errorf("%q recusado", titulo)
		}
	}
	for _, titulo := range []string{"Resumo", "16-10-2026", "16-10-2026 a 16-11-2026", "15-10-2026 a 15-11-2026",
		"16/10/2026 a 15/11/2026", "16-10-2026 a xx", "16-10-2026 a 16-10-2026", "16-10-2026 a 01-10-2026"} {
		if _, ok := PeriodoDoTitulo(titulo); ok {
			t.Errorf("%q aceito", titulo)
		}
	}
}

func TestPrepararAba(t *testing.T) {
	agora := time.Date(2026, 12, 3, 12, 0, 0, 0, time.FixedZone("BRT", -3*3600))
	aba := AbaImportada{
		Nome:      "16-10-2026 a 15-11-2026",
		Cabecalho: Cabecalho{Titulo: "Timesheet", Colaborador: "Pessoa", Projeto: "ABC", Perfil: "Dev"},
		Logo:      &Logo{Conteudo: []byte{1}},
		Projetos:  []string{"ABC"},
		Linhas: []LinhaImportada{
			{Linha: 8, Data: data("2026-10-16"), Ticket: " ABC-1 ", Ajuste: "+1h", Atividade: "Dev"},
			{Linha: 9, Data: data("2026-10-16"), Ticket: "123456"},
			{Linha: 10, Data: data("2026-10-17"), Atividade: "ferias"},
			{Linha: 11, Data: data("2026-10-18"), Ticket: "ABC-2", Ajuste: "uma hora"},
			{Linha: 12, Data: data("2026-10-19"), Ticket: "ABC-3", Ajuste: "-9h"},
			{Linha: 13, Data: data("2026-10-20"), Ticket: strings.Repeat("x", 51)},
			{Linha: 14, DataTexto: "amanhã", Atividade: "sem data"},
			{Linha: 15},
			{Linha: 40, Data: data("2026-11-17"), Atividade: "passou do dia 15"},
			{Linha: 41, Data: data("2025-11-15"), Atividade: "ano errado"},
		},
	}
	r := PrepararAba(aba, 480, agora)
	if r.Ignorada != "" {
		t.Fatalf("ignorada: %s", r.Ignorada)
	}
	p := r.Planilha
	if p.Titulo != "16-10-2026 a 15-11-2026" || p.ColunaInicial != "B" || p.Origem != OrigemImportada ||
		p.Cabecalho.Colaborador != "Pessoa" || !p.CriadaEm.Equal(agora) || p.CriadaEm.Location() != time.UTC {
		t.Errorf("planilha = %+v", p)
	}
	if r.Logo == nil || len(r.Projetos) != 1 {
		t.Errorf("logo/projetos = %v %v", r.Logo, r.Projetos)
	}
	// 31 dias; 16/10 com duas linhas; 20/10 descartada vira dia completado.
	if len(r.Lancamentos) != 32 || r.Completados != 31-4 {
		t.Fatalf("linhas = %d, completados = %d", len(r.Lancamentos), r.Completados)
	}
	l := r.Lancamentos
	if l[0].Ticket != "ABC-1" || l[0].Ordem != 1 || l[0].Ajuste != "+1h" || l[1].Ticket != "123456" || l[1].Ordem != 2 {
		t.Errorf("16/10 = %+v %+v", l[0], l[1])
	}
	if l[2].Atividade != "Férias" || l[3].Ajuste != "" || l[3].Ticket != "ABC-2" || l[4].Ajuste != "" {
		t.Errorf("17–19/10 = %+v %+v %+v", l[2], l[3], l[4])
	}
	if l[5].Data != data("2026-10-20") || l[5].Ticket != "" || l[31].Data != data("2026-11-15") {
		t.Errorf("completados = %+v %+v", l[5], l[31])
	}

	esperado := []struct {
		linha      int
		data       string
		motivo     string
		descartada bool
	}{
		{11, "18/10/2026", `ajuste ignorado: "uma hora"`, false},
		{12, "19/10/2026", `ajuste ignorado: "-9h"`, false},
		{13, "20/10/2026", "texto acima do limite", true},
		{14, "amanhã", MotivoSemData, true},
		{40, "17/11/2026", MotivoForaDoPeriodo, true},
		{41, "15/11/2025", MotivoForaDoPeriodo, true},
	}
	o := r.Ocorrencias
	if len(o) != len(esperado) {
		t.Fatalf("ocorrências = %+v", o)
	}
	// Ordem do relatório: descartes da leitura primeiro, depois os da gravação.
	porLinha := map[int]Ocorrencia{}
	for _, x := range o {
		porLinha[x.Linha] = x
		if x.Aba != aba.Nome {
			t.Errorf("aba = %q", x.Aba)
		}
	}
	for _, e := range esperado {
		x := porLinha[e.linha]
		if x.Data != e.data || !strings.HasPrefix(x.Motivo, e.motivo) || x.Descartada != e.descartada {
			t.Errorf("linha %d = %+v", e.linha, x)
		}
	}
}

func TestPrepararAbaIgnorada(t *testing.T) {
	if r := PrepararAba(AbaImportada{Nome: "Resumo"}, 480, time.Now()); r.Ignorada != MotivoAbaSemPeriodo {
		t.Errorf("sem período = %q", r.Ignorada)
	}
	if r := PrepararAba(AbaImportada{Nome: "16-10-2026 a 15-11-2026", Problema: "sem tabela"}, 480, time.Now()); r.Ignorada != "sem tabela" {
		t.Errorf("problema = %q", r.Ignorada)
	}
	r := PrepararAba(AbaImportada{Nome: "16-02-2026 a 15-03-2026", ColunaInicial: "C"}, 480, time.Now())
	if r.Ignorada != "" || r.Planilha.ColunaInicial != "C" || len(r.Lancamentos) != 28 || r.Completados != 28 {
		t.Errorf("aba sem linhas = %+v", r)
	}
}

func TestJuntarProjetos(t *testing.T) {
	lista, novos := JuntarProjetos([]string{"ABC", "XYZ"}, []string{"abc", " DEF ", ""}, []string{"DEF", "GHI"})
	if strings.Join(lista, ",") != "ABC,XYZ,DEF,GHI" || strings.Join(novos, ",") != "DEF,GHI" {
		t.Errorf("lista = %v, novos = %v", lista, novos)
	}
	if lista, novos := JuntarProjetos(nil); len(lista) != 0 || novos != nil {
		t.Errorf("vazio = %v %v", lista, novos)
	}
}

func TestPadraoVazio(t *testing.T) {
	if !PadraoVazio(Padrao{Cabecalho: Cabecalho{Titulo: "Timesheet"}}) || PadraoVazio(Padrao{Cabecalho: Cabecalho{Perfil: "Dev"}}) ||
		!PadraoVazio(Padrao{Cabecalho: Cabecalho{Colaborador: "Fulano"}}) {
		t.Error("PadraoVazio")
	}
}
