package main

import (
	"testing"
	"time"
)

// A onda dura ondaDuracao a cada ondaPeriodo; no intervalo não há onda e
// o que volta é quanto falta para a próxima (é quando o próximo quadro é
// pedido — antes disso a janela fica parada).
func TestOndaRitmo(t *testing.T) {
	ini := ondaInicio
	f1, a1, _ := ondaAgora(ini.Add(200 * time.Millisecond))
	f2, a2, _ := ondaAgora(ini.Add(1200 * time.Millisecond))
	if !a1 || !a2 || f2 <= f1 {
		t.Fatalf("durante a onda a frente anda: %v %v %v %v", f1, a1, f2, a2)
	}
	if f1 > 0 {
		t.Fatalf("a frente nasce antes do canto, fora da malha: %v", f1)
	}
	fim, _, _ := ondaAgora(ini.Add(ondaDuracao - time.Millisecond))
	if fim < 1 {
		t.Fatalf("a frente sai depois da borda: %v", fim)
	}
	_, ativa, falta := ondaAgora(ini.Add(ondaDuracao + time.Second))
	if ativa || falta != ondaPeriodo-ondaDuracao-time.Second {
		t.Fatalf("no intervalo: ativa=%v falta=%v", ativa, falta)
	}
}
