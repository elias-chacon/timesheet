package domain

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func dadosDoNome() DadosDoNome {
	return DadosDoNome{
		Planilha: Planilha{
			Inicio: time.Date(2026, 12, 16, 0, 0, 0, 0, time.Local),
			Fim:    time.Date(2027, 1, 15, 0, 0, 0, 0, time.Local),
			Cabecalho: Cabecalho{
				Titulo: "Timesheet", Colaborador: "Fulano de Tal", Projeto: "Projeto Ação", Perfil: "Dev",
			},
		},
		Cliente:    "Projeto A",
		Computador: "PC-01",
	}
}

func TestNomeDoModelo(t *testing.T) {
	casos := []struct{ modelo, nome string }{
		{"TS_{colaborador:_}_{inicio:aaaamm}", "TS_Fulano_de_Tal_202612.xlsx"},                               // exemplo da RN30
		{"{cliente:slug}-timesheet-{fim:mm-aaaa}", "projeto-a-timesheet-01-2027.xlsx"},                       // período no ano seguinte
		{"{projeto:maiusculas} {inicio:dd.mm.aa} a {fim:DD.MM.AA}", "PROJETO AÇÃO 16.12.26 a 15.01.27.xlsx"}, // formato em maiúsculas também vale
		{"{inicio}_{fim}", "2026-12-16_2027-01-15.xlsx"},                                                     // data sem formato
		{"{ Colaborador :minusculas}", "fulano de tal.xlsx"},                                                 // espaços e maiúsculas no nome do campo
		{"relatorio.XLSX", "relatorio.XLSX"},                                                                 // extensão já presente
		{"{titulo}-{perfil}-{computador}", "Timesheet-Dev-PC-01.xlsx"},
	}
	for _, c := range casos {
		if _, err := PrepararModeloArquivo(c.modelo); err != nil {
			t.Errorf("PrepararModeloArquivo(%q): %v", c.modelo, err)
		}
		nome, err := NomeDoModelo(c.modelo, dadosDoNome())
		if err != nil || nome != c.nome {
			t.Errorf("NomeDoModelo(%q) = %q, %v; quer %q", c.modelo, nome, err, c.nome)
		}
	}
}

func TestNomeDoModeloTrocaCaracteresProibidosDosValores(t *testing.T) {
	d := dadosDoNome()
	d.Cliente = `A/B: "C"?`
	nome, err := NomeDoModelo("{cliente}", d)
	if err != nil || nome != "A-B- -C--.xlsx" {
		t.Errorf("nome = %q, %v", nome, err)
	}
}

func TestNomeDoModeloVazioPelosDados(t *testing.T) {
	d := dadosDoNome()
	d.Computador = ""
	if _, err := NomeDoModelo("{computador}", d); !errors.Is(err, ErrModeloArquivo) {
		t.Errorf("nome vazio: erro = %v", err)
	}
	// Campo vazio no meio só some; o resto do nome fica.
	if nome, err := NomeDoModelo("ts-{computador}-{inicio:aaaa}", d); err != nil || nome != "ts--2026.xlsx" {
		t.Errorf("nome = %q, %v", nome, err)
	}
}

func TestPrepararModeloArquivoRecusa(t *testing.T) {
	casos := map[string]string{
		"{nome}":            "campo desconhecido",
		"{inicio":           `"{" sem "}"`,
		"ts}":               `"}" sem "{"`,
		"{in{icio}":         `"{" sem "}"`,
		"ts/{inicio}":       "não vale em nome de arquivo",
		"{inicio:aaaa/mm}":  "não vale em nome de arquivo",
		"{inicio:yyyy}":     "aaaa, aa, mm, dd",
		"{inicio:aaaa1}":    "aaaa, aa, mm, dd",
		"{cliente:capital}": "slug, maiusculas, minusculas ou _",
		"ts\t{inicio}":      "não vale em nome de arquivo",
	}
	for modelo, motivo := range casos {
		_, err := PrepararModeloArquivo(modelo)
		if !errors.Is(err, ErrModeloArquivo) || !strings.Contains(err.Error(), motivo) {
			t.Errorf("PrepararModeloArquivo(%q) = %v; quer %q", modelo, err, motivo)
		}
	}
	if _, err := PrepararModeloArquivo(strings.Repeat("a", MaxModeloArquivo+1)); !errors.Is(err, ErrTextoLongo) {
		t.Errorf("modelo longo: %v", err)
	}
	if m, err := PrepararModeloArquivo("  {inicio}  "); err != nil || m != "{inicio}" {
		t.Errorf("espaços nas pontas: %q, %v", m, err)
	}
	if m, err := PrepararModeloArquivo("   "); err != nil || m != "" {
		t.Errorf("vazio: %q, %v", m, err)
	}
}

func TestPrepararPadraoConfereModelo(t *testing.T) {
	p := padraoValido()
	p.ModeloArquivo = " {cliente}-{inicio:aaaamm} "
	pronto, err := PrepararPadrao(p)
	if err != nil || pronto.ModeloArquivo != "{cliente}-{inicio:aaaamm}" {
		t.Fatalf("PrepararPadrao: %q, %v", pronto.ModeloArquivo, err)
	}
	p.ModeloArquivo = "{nada}"
	if _, err := PrepararPadrao(p); !errors.Is(err, ErrModeloArquivo) {
		t.Errorf("modelo inválido: %v", err)
	}
}
