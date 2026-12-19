package main

import (
	"image"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget/material"
)

// abaTelaTeste é uma aba de tela remota (quer o teclado), sem sessão.
type abaTelaTeste struct{ abaDeTeste }

func (*abaTelaTeste) EhTelaRemota() {}

// Clicar no vazio da tira solta o teclado; clicar numa aba, não.
func TestCliqueNoVazioDaTiraSoltaOTeclado(t *testing.T) {
	b := newTabBar([]Tab{&abaFixaTeste{abaDeTeste{"painel"}}, &abaTelaTeste{abaDeTeste{"pdv"}}})
	soltou := 0
	b.aoClicarVazio = func() { soltou++ }
	th := material.NewTheme()
	var (
		r   input.Router
		ops op.Ops
	)
	quadro := func(evs ...pointer.Event) {
		ops.Reset()
		gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Exact(image.Pt(1000, 40)), Source: r.Source()}
		b.layout(gtx, th, false)
		r.Frame(gtx.Ops)
		for _, e := range evs {
			r.Queue(e)
		}
	}
	clique := func(x float32) {
		p := f32.Pt(x, 20)
		quadro(pointer.Event{Kind: pointer.Move, Position: p, Source: pointer.Mouse})
		quadro(pointer.Event{Kind: pointer.Press, Position: p, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary})
		quadro(pointer.Event{Kind: pointer.Release, Position: p, Source: pointer.Mouse})
		quadro()
	}
	quadro()
	quadro()
	clique(float32(b.largurasAba[0] + 20)) // na aba "pdv"
	if soltou != 0 {
		t.Fatal("clicar numa aba soltou o teclado")
	}
	clique(900) // no vazio
	if soltou != 1 {
		t.Fatalf("clicar no vazio não soltou o teclado (%d)", soltou)
	}
}

// Clicar dentro da tela da sessão devolve o teclado a ela.
func TestCliqueNaSessaoDevolveOTeclado(t *testing.T) {
	est := &estadoJanela{}
	est.tecladoSolto.Store(true)
	aba := &abaTelaTeste{abaDeTeste{"pdv"}}
	tag := new(int)
	var (
		r   input.Router
		ops op.Ops
	)
	quadro := func(evs ...pointer.Event) {
		ops.Reset()
		gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Exact(image.Pt(400, 300)), Source: r.Source()}
		rotearPonteiroEDesenhar(gtx, est, aba, tag, image.Pt(400, 300))
		r.Frame(gtx.Ops)
		for _, e := range evs {
			r.Queue(e)
		}
	}
	p := f32.Pt(200, 150)
	quadro()
	quadro(pointer.Event{Kind: pointer.Move, Position: p, Source: pointer.Mouse})
	quadro(pointer.Event{Kind: pointer.Press, Position: p, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary})
	quadro()
	if est.tecladoSolto.Load() {
		t.Fatal("clicar na tela da sessão não devolveu o teclado")
	}
}
