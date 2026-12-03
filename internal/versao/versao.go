// Package versao implementa a versão 1.MINOR.BUILD do Timesheet (RNF08, DT-11):
// MAJOR fixo em 1, MINOR +1 por regra de negócio concluída, BUILD +1 a cada build
// e nunca zera.
package versao

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Major é fixo; só o usuário decide mudá-lo.
const Major = 1

// maxComponente é o limite de cada número no recurso de versão do executável Windows.
const maxComponente = 65535

var (
	// ErrFormato indica texto fora do formato MAJOR.MINOR.BUILD com números inteiros.
	ErrFormato = errors.New("versão fora do formato MAJOR.MINOR.BUILD")
	// ErrMajor indica MAJOR diferente de 1.
	ErrMajor = fmt.Errorf("MAJOR deve ser %d", Major)
	// ErrLimite indica número acima do aceito pelo Windows.
	ErrLimite = fmt.Errorf("número acima de %d", maxComponente)
)

// Versao é uma versão 1.MINOR.BUILD válida.
type Versao struct {
	Minor int
	Build int
}

// Parse lê "1.MINOR.BUILD" (espaços nas pontas são ignorados).
func Parse(texto string) (Versao, error) {
	partes := strings.Split(strings.TrimSpace(texto), ".")
	if len(partes) != 3 {
		return Versao{}, fmt.Errorf("%w: %q", ErrFormato, texto)
	}
	numeros := make([]int, 3)
	for i, parte := range partes {
		n, err := strconv.Atoi(parte)
		if err != nil || n < 0 || strings.HasPrefix(parte, "+") {
			return Versao{}, fmt.Errorf("%w: %q", ErrFormato, texto)
		}
		if n > maxComponente {
			return Versao{}, fmt.Errorf("%w: %q", ErrLimite, texto)
		}
		numeros[i] = n
	}
	if numeros[0] != Major {
		return Versao{}, fmt.Errorf("%w: %q", ErrMajor, texto)
	}
	return Versao{Minor: numeros[1], Build: numeros[2]}, nil
}

// String devolve "1.MINOR.BUILD".
func (v Versao) String() string {
	return fmt.Sprintf("%d.%d.%d", Major, v.Minor, v.Build)
}

// ProximoBuild devolve a versão do próximo build.
func (v Versao) ProximoBuild() (Versao, error) {
	return v.com(v.Minor, v.Build+1)
}

// ProximoMinor devolve a versão após concluir uma regra de negócio; BUILD não muda.
func (v Versao) ProximoMinor() (Versao, error) {
	return v.com(v.Minor+1, v.Build)
}

// Posterior informa se v vem depois de outra.
func (v Versao) Posterior(outra Versao) bool {
	if v.Minor != outra.Minor {
		return v.Minor > outra.Minor
	}
	return v.Build > outra.Build
}

func (v Versao) com(minor, build int) (Versao, error) {
	if minor > maxComponente || build > maxComponente {
		return Versao{}, fmt.Errorf("%w: %d.%d.%d", ErrLimite, Major, minor, build)
	}
	return Versao{Minor: minor, Build: build}, nil
}
