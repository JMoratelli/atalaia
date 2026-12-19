//go:build windows

package main

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// movimentoDoSistema lê o "Mostrar animações no Windows" (Configurações >
// Acessibilidade > Efeitos visuais), que é o SPI_GETCLIENTAREAANIMATION.
// Se a chamada falhar, fica ligado.
func movimentoDoSistema() bool {
	const spiGetClientAreaAnimation = 0x1042
	var ligado int32
	r, _, _ := windows.NewLazySystemDLL("user32.dll").NewProc("SystemParametersInfoW").Call(
		spiGetClientAreaAnimation, 0, uintptr(unsafe.Pointer(&ligado)), 0)
	if r == 0 {
		return true
	}
	return ligado != 0
}
