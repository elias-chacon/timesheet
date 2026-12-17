package domain

import (
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"unicode/utf8"
)

// Limites do cadastro de destinatários (RF08).
const (
	maxNomeDestinatario = 100
	// maxEmail segue o limite prático de endereço (RFC 5321).
	maxEmail = 254
)

// ErrEmailInvalido indica e-mail fora do formato nome@dominio.tld (RF08).
var ErrEmailInvalido = errors.New("e-mail inválido")

// PrepararDestinatario normaliza e valida o destinatário antes de gravar
// (RF08): nome obrigatório até 100 caracteres; e-mail obrigatório, sem nome de
// exibição, com domínio que tenha ponto, até 254 caracteres. Sem regex
// (Diretriz 1.6): o formato vem de net/mail. Clientes sem repetição (DT-24).
func PrepararDestinatario(d Destinatario) (Destinatario, error) {
	d.Nome = strings.TrimSpace(d.Nome)
	if d.Nome == "" {
		return Destinatario{}, fmt.Errorf("%w: nome", ErrCampoObrigatorio)
	}
	if n := utf8.RuneCountInString(d.Nome); n > maxNomeDestinatario {
		return Destinatario{}, fmt.Errorf("%w: nome com %d caracteres (máximo %d)", ErrTextoLongo, n, maxNomeDestinatario)
	}
	d.Email = strings.TrimSpace(d.Email)
	if d.Email == "" {
		return Destinatario{}, fmt.Errorf("%w: e-mail", ErrCampoObrigatorio)
	}
	if !emailValido(d.Email) {
		return Destinatario{}, ErrEmailInvalido
	}
	d.Clientes = vinculosUnicos(d.Clientes)
	return d, nil
}

// vinculosUnicos tira cliente zerado e repetido (fica o primeiro, principal se
// algum dos repetidos for) e devolve lista vazia, não nil.
func vinculosUnicos(vinculos []VinculoDestinatario) []VinculoDestinatario {
	saida := make([]VinculoDestinatario, 0, len(vinculos))
	posicao := map[int64]int{}
	for _, v := range vinculos {
		if v.ClienteID <= 0 {
			continue
		}
		if i, ok := posicao[v.ClienteID]; ok {
			saida[i].Principal = saida[i].Principal || v.Principal
			continue
		}
		posicao[v.ClienteID] = len(saida)
		saida = append(saida, v)
	}
	return saida
}

func emailValido(email string) bool {
	if len(email) > maxEmail || strings.ContainsAny(email, " <>\"") {
		return false
	}
	endereco, err := mail.ParseAddress(email)
	if err != nil || endereco.Name != "" || endereco.Address != email {
		return false
	}
	arroba := strings.LastIndexByte(email, '@')
	dominio := email[arroba+1:]
	ponto := strings.LastIndexByte(dominio, '.')
	return ponto > 0 && ponto < len(dominio)-1
}
