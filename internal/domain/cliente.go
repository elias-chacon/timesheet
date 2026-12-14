package domain

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// MaxNomeCliente é o tamanho máximo do nome do cliente (RN27).
const MaxNomeCliente = 60

// ErrNomeCliente indica nome de cliente vazio.
var ErrNomeCliente = errors.New("informe o nome do cliente")

// PrepararNomeCliente tira os espaços das pontas e valida o nome (RN27); a
// unicidade ignorando maiúsculas fica no banco.
func PrepararNomeCliente(nome string) (string, error) {
	nome = strings.Join(strings.Fields(nome), " ")
	if nome == "" {
		return "", ErrNomeCliente
	}
	if n := utf8.RuneCountInString(nome); n > MaxNomeCliente {
		return "", fmt.Errorf("%w: nome do cliente com %d caracteres (máximo %d)", ErrTextoLongo, n, MaxNomeCliente)
	}
	return nome, nil
}
