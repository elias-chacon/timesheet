package localizacao

import (
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

// scriptPosicao lê o serviço de localização do Windows pela API de
// localização do .NET (GeoCoordinateWatcher), sem CGO (DT-21). Saída
// "lat;lon" ou código 2 (desligado ou negado) / 3 (sem posição).
const scriptPosicao = `$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Device
$w = New-Object System.Device.Location.GeoCoordinateWatcher
if (-not $w.TryStart($true, [TimeSpan]::FromSeconds(8)) -or $w.Permission -eq 'Denied') { exit 2 }
$fim = (Get-Date).AddSeconds(8)
while ($w.Position.Location.IsUnknown -and (Get-Date) -lt $fim) { Start-Sleep -Milliseconds 200 }
$c = $w.Position.Location
$w.Stop()
if ($c.IsUnknown) { exit 3 }
$ci = [Globalization.CultureInfo]::InvariantCulture
[Console]::Out.Write($c.Latitude.ToString($ci) + ';' + $c.Longitude.ToString($ci))`

// PosicaoDoSistema lê a posição do serviço de localização do Windows.
func PosicaoDoSistema(ctx context.Context) (Coordenada, error) {
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass",
		"-Command", scriptPosicao)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
	saida, err := cmd.Output()
	if err != nil {
		return Coordenada{}, fmt.Errorf("%w: serviço de localização do Windows", ErrIndisponivel)
	}
	return lerPosicao(string(saida))
}

func lerPosicao(texto string) (Coordenada, error) {
	partes := strings.Split(strings.TrimSpace(texto), ";")
	if len(partes) != 2 {
		return Coordenada{}, ErrIndisponivel
	}
	lat, err1 := strconv.ParseFloat(partes[0], 64)
	lon, err2 := strconv.ParseFloat(partes[1], 64)
	if err1 != nil || err2 != nil {
		return Coordenada{}, ErrIndisponivel
	}
	return Coordenada{Lat: lat, Lon: lon}, nil
}
