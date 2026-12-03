package domain

import (
	"strings"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// Ausencias são as atividades sem ticket reconhecidas, na grafia canônica (RN04).
var Ausencias = []string{"Férias", "Feriado", "Atestado", "Declaração", "Sem Atuação"}

// AtividadeCanonica devolve a grafia canônica quando a atividade é uma ausência,
// ignorando maiúsculas, acentos e espaços extras ("sem atuacao" → "Sem Atuação");
// outras atividades voltam só sem espaços nas pontas.
func AtividadeCanonica(atividade string) string {
	texto := strings.TrimSpace(atividade)
	chave := chaveComparacao(texto)
	for _, a := range Ausencias {
		if chaveComparacao(a) == chave {
			return a
		}
	}
	return texto
}

// EhAusencia informa se a atividade é uma das ausências da RN04.
func EhAusencia(atividade string) bool {
	canonica := AtividadeCanonica(atividade)
	for _, a := range Ausencias {
		if a == canonica {
			return true
		}
	}
	return false
}

// chaveComparacao: minúsculas, sem acentos e com espaços internos únicos.
func chaveComparacao(texto string) string {
	semAcento, _, err := transform.String(transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC), texto)
	if err != nil {
		semAcento = texto
	}
	return strings.Join(strings.Fields(strings.ToLower(semAcento)), " ")
}
