//go:build !windows && !linux

package localizacao

import (
	"context"
	"fmt"
)

// PosicaoDoSistema: no macOS o Core Location exige CGO, e o build é sem CGO
// (DT-21); a detecção vai direto para o IP (RN40, "sistema sem suporte").
func PosicaoDoSistema(context.Context) (Coordenada, error) {
	return Coordenada{}, fmt.Errorf("%w: sistema sem suporte", ErrIndisponivel)
}
