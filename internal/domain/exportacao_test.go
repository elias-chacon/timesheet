package domain

import "testing"

func TestNomeDoArquivo(t *testing.T) {
	p := Planilha{
		Inicio:    data("2026-10-16"),
		Fim:       data("2026-11-15"),
		Cabecalho: Cabecalho{Colaborador: "  Fulano  de Tal Ção  "},
	}
	if got := NomeDoArquivo(p, "", "PC-01"); got != "timesheet-2026-10-16-ate-11-15-fulano-de-tal-cao-PC-01.xlsx" {
		t.Fatalf("nome = %s", got)
	}
	// Ano da data inicial quando o período vira o ano (P12).
	p.Inicio, p.Fim = data("2025-12-16"), data("2026-01-15")
	if got := NomeDoArquivo(p, "", `meu pc:1`); got != "timesheet-2025-12-16-ate-01-15-fulano-de-tal-cao-meu-pc-1.xlsx" {
		t.Fatalf("virada de ano = %s", got)
	}
	p.Cabecalho.Colaborador = " ¿? "
	if got := NomeDoArquivo(p, "", ""); got != "timesheet-2025-12-16-ate-01-15.xlsx" {
		t.Fatalf("sem colaborador nem computador = %s", got)
	}
	// Com mais de um cliente, o nome dele logo depois de "timesheet" (RN27).
	if got := NomeDoArquivo(p, " Empresa Ação/XYZ ", "PC"); got != "timesheet-empresa-acao-xyz-2025-12-16-ate-01-15-PC.xlsx" {
		t.Fatalf("com cliente = %s", got)
	}
}
