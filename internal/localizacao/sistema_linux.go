//go:build linux

package localizacao

import (
	"context"
	"fmt"

	"github.com/godbus/dbus/v5"
)

const (
	geoclue = "org.freedesktop.GeoClue2"
	// desktopID casa com /usr/share/applications/timesheet.desktop dos pacotes:
	// o GeoClue autoriza o app por ele.
	desktopID = "timesheet"
	// precisaoCidade é GCLUE_ACCURACY_LEVEL_CITY: basta a cidade (RN40).
	precisaoCidade = uint32(4)
)

// PosicaoDoSistema lê a posição pelo GeoClue (D-Bus do sistema), sem CGO (DT-21).
func PosicaoDoSistema(ctx context.Context) (Coordenada, error) {
	conn, err := dbus.ConnectSystemBus(dbus.WithContext(ctx))
	if err != nil {
		return Coordenada{}, fmt.Errorf("%w: D-Bus do sistema", ErrIndisponivel)
	}
	defer conn.Close()
	var caminho dbus.ObjectPath
	if err := conn.Object(geoclue, "/org/freedesktop/GeoClue2/Manager").
		CallWithContext(ctx, geoclue+".Manager.GetClient", 0).Store(&caminho); err != nil {
		return Coordenada{}, fmt.Errorf("%w: GeoClue", ErrIndisponivel)
	}
	cliente := conn.Object(geoclue, caminho)
	if err := cliente.SetProperty(geoclue+".Client.DesktopId", dbus.MakeVariant(desktopID)); err != nil {
		return Coordenada{}, fmt.Errorf("%w: GeoClue", ErrIndisponivel)
	}
	if err := cliente.SetProperty(geoclue+".Client.RequestedAccuracyLevel", dbus.MakeVariant(precisaoCidade)); err != nil {
		return Coordenada{}, fmt.Errorf("%w: GeoClue", ErrIndisponivel)
	}
	sinais := make(chan *dbus.Signal, 4)
	conn.Signal(sinais)
	if err := conn.AddMatchSignal(dbus.WithMatchObjectPath(caminho), dbus.WithMatchInterface(geoclue+".Client"),
		dbus.WithMatchMember("LocationUpdated")); err != nil {
		return Coordenada{}, fmt.Errorf("%w: GeoClue", ErrIndisponivel)
	}
	if err := cliente.CallWithContext(ctx, geoclue+".Client.Start", 0).Err; err != nil {
		return Coordenada{}, fmt.Errorf("%w: localização desligada ou negada", ErrIndisponivel)
	}
	defer cliente.CallWithContext(context.WithoutCancel(ctx), geoclue+".Client.Stop", 0)
	for {
		select {
		case <-ctx.Done():
			return Coordenada{}, fmt.Errorf("%w: GeoClue sem resposta", ErrIndisponivel)
		case s := <-sinais:
			if s.Name != geoclue+".Client.LocationUpdated" || len(s.Body) < 2 {
				continue
			}
			novo, ok := s.Body[1].(dbus.ObjectPath)
			if !ok {
				continue
			}
			return lerLocalizacao(conn.Object(geoclue, novo))
		}
	}
}

func lerLocalizacao(obj dbus.BusObject) (Coordenada, error) {
	lat, err1 := obj.GetProperty(geoclue + ".Location.Latitude")
	lon, err2 := obj.GetProperty(geoclue + ".Location.Longitude")
	if err1 != nil || err2 != nil {
		return Coordenada{}, ErrIndisponivel
	}
	la, ok1 := lat.Value().(float64)
	lo, ok2 := lon.Value().(float64)
	if !ok1 || !ok2 {
		return Coordenada{}, ErrIndisponivel
	}
	return Coordenada{Lat: la, Lon: lo}, nil
}
