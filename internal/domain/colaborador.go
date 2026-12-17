package domain

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// Colaborador é a pessoa que apontou as horas: um por app, vale para todos os
// clientes (RN43). O e-mail é o remetente do envio (RF33).
type Colaborador struct {
	Nome  string
	Email string
}

// PrepararColaborador normaliza e valida antes de gravar (RF33): nome
// obrigatório até 100 caracteres, como os campos do cabeçalho; e-mail
// opcional (só o envio exige), no mesmo formato dos destinatários (RF08).
func PrepararColaborador(c Colaborador) (Colaborador, error) {
	c.Nome = strings.TrimSpace(c.Nome)
	if c.Nome == "" {
		return Colaborador{}, fmt.Errorf("%w: nome do colaborador", ErrCampoObrigatorio)
	}
	if n := utf8.RuneCountInString(c.Nome); n > maxCampoCabecalho {
		return Colaborador{}, fmt.Errorf("%w: nome do colaborador com %d caracteres (máximo %d)", ErrTextoLongo, n, maxCampoCabecalho)
	}
	c.Email = strings.TrimSpace(c.Email)
	if c.Email != "" && !emailValido(c.Email) {
		return Colaborador{}, ErrEmailInvalido
	}
	return c, nil
}
