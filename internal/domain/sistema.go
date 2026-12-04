package domain

import (
	"errors"
	"time"
)

// Erros da aba Sistema (RF17) e da exportação pela bandeja (RF16).
var (
	ErrInicioExigido     = errors.New(`o lembrete "Ao entrar no Windows" exige Iniciar com o Windows ligado`)
	ErrSemPeriodoFechado = errors.New("nenhum período fechado para exportar")
)

// PrepararSistema valida a aba Sistema (RF17): o modo logon exige Iniciar com
// o sistema (RN11) e Minimizar para a bandeja exige o ícone na bandeja (RN16).
func PrepararSistema(p Preferencias) (Preferencias, error) {
	if p.LembreteModo == LembreteLogon && !p.IniciarComSistema {
		return p, ErrInicioExigido
	}
	if !p.MostrarBandeja {
		p.MinimizarParaBandeja = false
	}
	return p, nil
}

// DesativarBandeja é o item "Desativar bandeja" (RN16): tira o ícone e, sem
// ele, Minimizar para a bandeja não vale mais.
func DesativarBandeja(p Preferencias) Preferencias {
	p.MostrarBandeja, p.MinimizarParaBandeja = false, false
	return p
}

// EscondeNaBandeja diz se minimizar ou fechar (X) a janela só a esconde,
// deixando o ícone (RN13); senão minimizar é o normal e o X encerra.
func EscondeNaBandeja(p Preferencias) bool {
	return p.MostrarBandeja && p.MinimizarParaBandeja
}

// UltimoPeriodoFechado escolhe a planilha que a bandeja exporta (RF16, P18):
// a de fim mais recente antes de hoje.
func UltimoPeriodoFechado(planilhas []Planilha, agora time.Time) (Planilha, error) {
	hoje := Dia(agora)
	var escolhida Planilha
	achou := false
	for _, p := range planilhas {
		if Dia(p.Fim).Before(hoje) && (!achou || p.Fim.After(escolhida.Fim)) {
			escolhida, achou = p, true
		}
	}
	if !achou {
		return Planilha{}, ErrSemPeriodoFechado
	}
	return escolhida, nil
}
