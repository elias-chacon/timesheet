//go:build !windows

package app

// AvisarFalha não mostra nada fora do Windows: no Linux e no macOS o app aberto
// pelo terminal já mostra o log, e main encerra com ele.
func AvisarFalha(string) {}
