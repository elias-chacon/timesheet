package domain

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// NomeDoArquivo monta o nome do xlsx exportado (RN08):
// timesheet-[<cliente>-]<aaaa>-<mm-dd inicial>-ate-<mm-dd final>-<colaborador>-<computador>.xlsx.
// O ano é o da data inicial (P12); cliente (só quando há mais de um, RN27) e
// colaborador em minúsculas, sem acento, com hífen no lugar de espaços;
// computador como o Windows informa, só sem caracteres proibidos em nome de
// arquivo. Partes vazias são omitidas.
func NomeDoArquivo(p Planilha, cliente, computador string) string {
	partes := []string{"timesheet"}
	if c := slug(cliente); c != "" {
		partes = append(partes, c)
	}
	partes = append(partes,
		p.Inicio.Format("2006"),
		p.Inicio.Format("01-02"),
		"ate",
		p.Fim.Format("01-02"),
	)
	if c := slug(p.Cabecalho.Colaborador); c != "" {
		partes = append(partes, c)
	}
	if h := nomeDoComputador(computador); h != "" {
		partes = append(partes, h)
	}
	return strings.Join(partes, "-") + ".xlsx"
}

// slug deixa só letras ASCII minúsculas, dígitos e hífens simples.
func slug(texto string) string {
	var b strings.Builder
	hifen := false
	for _, r := range norm.NFD.String(strings.ToLower(texto)) {
		switch {
		case unicode.Is(unicode.Mn, r): // acento separado pela NFD
		case r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)):
			b.WriteRune(r)
			hifen = false
		case b.Len() > 0 && !hifen:
			b.WriteByte('-')
			hifen = true
		}
	}
	return strings.TrimSuffix(b.String(), "-")
}

// nomeDoComputador troca o que o Windows não aceita em nome de arquivo por hífen.
func nomeDoComputador(nome string) string {
	nome = strings.TrimSpace(nome)
	return strings.Trim(strings.Map(func(r rune) rune {
		if r < ' ' || strings.ContainsRune(`<>:"/\|?* `, r) {
			return '-'
		}
		return r
	}, nome), "-.")
}
