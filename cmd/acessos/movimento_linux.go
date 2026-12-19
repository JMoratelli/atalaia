//go:build linux

package main

import (
	"context"
	"strconv"
	"time"

	"github.com/godbus/dbus/v5"
)

// movimentoDoSistema pergunta ao portal de configurações (o mesmo do
// Flatpak, que responde também fora dele), em três chaves, e basta uma
// pedir menos movimento:
//
//   - org.freedesktop.appearance / reduced-motion = 1: a chave padrão dos
//     portais novos;
//   - org.gnome.desktop.interface / enable-animations = false: o GNOME;
//   - org.kde.kdeglobals.KDE / AnimationDurationFactor = 0: o KDE, onde o
//     controle "velocidade da animação" no mínimo é "sem animação".
//
// Sem portal (ou sem resposta em 2 s), fica ligado.
func movimentoDoSistema() bool {
	conn, err := dbus.SessionBus()
	if err != nil {
		return true
	}
	obj := conn.Object("org.freedesktop.portal.Desktop", "/org/freedesktop/portal/desktop")
	ler := func(ns, chave string) (any, bool) {
		ctx, cancelar := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancelar()
		var v dbus.Variant
		if obj.CallWithContext(ctx, "org.freedesktop.portal.Settings.ReadOne", 0, ns, chave).Store(&v) == nil {
			return v.Value(), true
		}
		// portal antigo: só tem o Read, que devolve a variante embrulhada
		// em outra
		if obj.CallWithContext(ctx, "org.freedesktop.portal.Settings.Read", 0, ns, chave).Store(&v) != nil {
			return nil, false
		}
		if dentro, ok := v.Value().(dbus.Variant); ok {
			return dentro.Value(), true
		}
		return v.Value(), true
	}
	if v, ok := ler("org.freedesktop.appearance", "reduced-motion"); ok {
		if n, ok := v.(uint32); ok && n == 1 {
			return false
		}
	}
	if v, ok := ler("org.gnome.desktop.interface", "enable-animations"); ok {
		if b, ok := v.(bool); ok && !b {
			return false
		}
	}
	if v, ok := ler("org.kde.kdeglobals.KDE", "AnimationDurationFactor"); ok {
		switch x := v.(type) {
		case string:
			if f, err := strconv.ParseFloat(x, 64); err == nil && f == 0 {
				return false
			}
		case float64:
			if x == 0 {
				return false
			}
		}
	}
	return true
}
