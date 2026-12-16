package localizacao

import (
	"context"
	"os"
	"testing"
)

func TestLerPosicao(t *testing.T) {
	if c, err := lerPosicao("-25.4284;-49.2733\r\n"); err != nil || c.Lat != -25.4284 || c.Lon != -49.2733 {
		t.Fatalf("posição = %+v, %v", c, err)
	}
	for _, ruim := range []string{"", "1;", "a;b", "1;2;3"} {
		if _, err := lerPosicao(ruim); err == nil {
			t.Errorf("%q passou", ruim)
		}
	}
}

// Lê o serviço de localização de verdade; só com TIMESHEET_TESTE_LOCALIZACAO=1
// (não roda no CI). Não mostra as coordenadas.
func TestPosicaoDoSistemaReal(t *testing.T) {
	if os.Getenv("TIMESHEET_TESTE_LOCALIZACAO") != "1" {
		t.Skip("defina TIMESHEET_TESTE_LOCALIZACAO=1 para ler a localização do Windows")
	}
	ctx, cancel := context.WithTimeout(context.Background(), LimiteSistema)
	defer cancel()
	c, err := PosicaoDoSistema(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if c.Lat < -34 || c.Lat > 6 || c.Lon < -74 || c.Lon > -34 {
		t.Fatal("posição fora do Brasil")
	}
}
