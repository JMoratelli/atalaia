package main

import (
	"image"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

type abaFixaTeste struct{ abaDeTeste }

func (*abaFixaTeste) Pinned() bool { return true }

type abaContaFechar struct {
	abaDeTeste
	fechou *bool
}

func (a *abaContaFechar) Close() { *a.fechou = true }

func ordemAbas(b *tabBar) string {
	var n []string
	for _, t := range b.tabs {
		n = append(n, t.Title())
	}
	return strings.Join(n, ",")
}

func barraDeTeste(nomes ...string) *tabBar {
	tabs := []Tab{&abaFixaTeste{abaDeTeste{"painel"}}}
	for _, n := range nomes {
		tabs = append(tabs, &abaDeTeste{n})
	}
	b := newTabBar(tabs)
	b.largurasAba = make([]int, len(tabs))
	for i := range b.largurasAba {
		b.largurasAba[i] = 100
	}
	return b
}

// A aba levada troca com a vizinha quando o cursor passa do MEIO dela, a
// seleção vai junto, e ninguém passa à frente do Painel.
func TestArrastarAbaTrocaPeloMeio(t *testing.T) {
	b := barraDeTeste("a", "b", "c")
	b.segurando, b.arrasto, b.pressX = true, 1, 150 // apertou no meio de "a"

	b.arrastar(155, 0, 8, 56) // dentro do limiar: continua clique
	if b.reordenando || ordemAbas(b) != "painel,a,b,c" {
		t.Fatalf("limiar: %v %s", b.reordenando, ordemAbas(b))
	}
	b.arrastar(240, 0, 8, 56) // passou do limiar, mas não do meio de "b" (250)
	if !b.reordenando || ordemAbas(b) != "painel,a,b,c" || b.idx != 1 {
		t.Fatalf("antes do meio: %s idx=%d", ordemAbas(b), b.idx)
	}
	b.arrastar(260, 0, 8, 56)
	if ordemAbas(b) != "painel,b,a,c" || b.idx != 2 || b.arrasto != 2 {
		t.Fatalf("depois do meio de b: %s idx=%d arrasto=%d", ordemAbas(b), b.idx, b.arrasto)
	}
	b.arrastar(390, 0, 8, 56) // de uma vez para o fim
	if ordemAbas(b) != "painel,b,c,a" || b.idx != 3 {
		t.Fatalf("até o fim: %s idx=%d", ordemAbas(b), b.idx)
	}
	b.arrastar(5, 0, 8, 56) // por cima do Painel: para logo depois dele
	if ordemAbas(b) != "painel,a,b,c" || b.idx != 1 {
		t.Fatalf("o Painel não sai do começo: %s idx=%d", ordemAbas(b), b.idx)
	}

	// o Painel não se arrasta
	b.soltar(false)
	b.segurando, b.arrasto, b.pressX = true, 0, 50
	b.arrastar(350, 0, 8, 56)
	if ordemAbas(b) != "painel,a,b,c" {
		t.Fatalf("Painel arrastado: %s", ordemAbas(b))
	}
}

// De ponta a ponta pelo roteador do Gio, no caminho perigoso: apertar no X
// da aba "a", levá-la até o fim e voltar, soltando no MESMO ponto do
// aperto. A aba "a" parou uma casa à direita, e o X que está sob o cursor
// agora é o da "b" — o Clickable é da posição, ficou apertado desde o
// começo e veria ali um clique completo. Sem a guarda do update, soltar
// fechava a "b".
func TestArrastarAbaPeloRoteador(t *testing.T) {
	fechouA, fechouB := false, false
	tabs := []Tab{
		&abaFixaTeste{abaDeTeste{"painel"}},
		&abaContaFechar{abaDeTeste{"a"}, &fechouA},
		&abaContaFechar{abaDeTeste{"b"}, &fechouB},
		&abaDeTeste{"c"},
	}
	b := newTabBar(tabs)
	th := material.NewTheme()
	var (
		r   input.Router
		ops op.Ops
	)
	quadro := func(evs ...pointer.Event) {
		ops.Reset()
		gtx := layout.Context{
			Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Exact(image.Pt(1000, 40)), Source: r.Source(),
		}
		b.layout(gtx, th, false)
		r.Frame(gtx.Ops)
		for _, e := range evs {
			r.Queue(e)
		}
	}
	quadro()
	quadro()
	// o X da aba "a": canto direito dela, no meio da altura
	ini := b.largurasAba[0]
	x := float32(ini + b.largurasAba[1] - int(abaEspaco) - 15)
	y := float32(20)
	ev := func(k pointer.Kind, x float32, bt pointer.Buttons) pointer.Event {
		return pointer.Event{Kind: k, Position: f32.Pt(x, y), Source: pointer.Mouse, Buttons: bt}
	}
	quadro(ev(pointer.Move, x, 0))
	quadro(ev(pointer.Press, x, pointer.ButtonPrimary))
	fim := float32(b.largurasAba[0]+b.largurasAba[1]+b.largurasAba[2]+b.largurasAba[3]) - 5
	// o roteador transforma Move com o botão apertado em Drag
	for _, px := range []float32{x + 20, x + 80, fim, fim - 60, x} {
		quadro(ev(pointer.Move, px, pointer.ButtonPrimary))
	}
	quadro(ev(pointer.Release, x, 0))
	quadro()
	quadro()
	if fechouA || fechouB {
		t.Fatalf("soltar a aba arrastada fechou uma aba (a=%v, b=%v)", fechouA, fechouB)
	}
	if got := ordemAbas(b); got != "painel,b,a,c" {
		t.Fatalf("ordem depois do arrasto: %s", got)
	}
	if b.tabs[b.idx].Title() != "a" {
		t.Fatalf("a aba arrastada não ficou à vista: idx=%d", b.idx)
	}

	// passada a folga, o X volta a fechar com um clique parado
	b.fimReordenar = b.fimReordenar.Add(-folgaCliqueArrasto)
	quadro(ev(pointer.Move, x, 0))
	quadro(ev(pointer.Press, x, pointer.ButtonPrimary))
	quadro(ev(pointer.Release, x, 0))
	quadro()
	if !fechouB || ordemAbas(b) != "painel,a,c" {
		t.Fatalf("clique parado no X não fechou: b=%v ordem=%s", fechouB, ordemAbas(b))
	}
	_ = widget.Clickable{}
}

// Arrastar para longe da tira e soltar destaca a aba; voltar para perto
// antes de soltar, não; o sistema cancelar o ponteiro, também não. Fora da
// tira a ordem não muda.
func TestArrastarAbaParaFora(t *testing.T) {
	b := barraDeTeste("a", "b", "c")
	b.alturaTira = 40
	var destacada Tab
	b.aoSoltarFora = func(t Tab) { destacada = t }
	segurar := func(i int) {
		b.segurando, b.arrasto, b.pressX, b.pressY = true, i, float32(i*100+50), 20
	}

	segurar(2)
	b.arrastar(260, 120, 8, 56) // 80 abaixo da tira: fora
	if !b.fora || ordemAbas(b) != "painel,a,b,c" {
		t.Fatalf("fora: %v %s", b.fora, ordemAbas(b))
	}
	b.soltar(false)
	if destacada == nil || destacada.Title() != "b" || b.fora || b.segurando {
		t.Fatalf("soltar fora não destacou a b: %v", destacada)
	}

	destacada = nil
	segurar(1)
	b.arrastar(150, 140, 8, 56)
	b.arrastar(150, 30, 8, 56) // voltou para a tira
	b.soltar(false)
	if destacada != nil {
		t.Fatal("voltou para a tira e ainda destacou")
	}

	segurar(1)
	b.arrastar(150, 200, 8, 56)
	b.soltar(true) // cancelado pelo sistema
	if destacada != nil {
		t.Fatal("ponteiro cancelado destacou a aba")
	}

	segurar(0) // o Painel não sai
	b.arrastar(50, 200, 8, 56)
	b.soltar(false)
	if destacada != nil {
		t.Fatal("o Painel foi destacado")
	}
}

// O mesmo pelo roteador do Gio: apertar numa aba, descer o ponteiro bem
// abaixo da tira e soltar chama quem destaca, com a aba certa.
func TestArrastarAbaParaForaPeloRoteador(t *testing.T) {
	tabs := []Tab{&abaFixaTeste{abaDeTeste{"painel"}}, &abaDeTeste{"a"}, &abaDeTeste{"b"}}
	b := newTabBar(tabs)
	var destacada Tab
	b.aoSoltarFora = func(t Tab) { destacada = t }
	th := material.NewTheme()
	var (
		r   input.Router
		ops op.Ops
	)
	quadro := func(evs ...pointer.Event) {
		ops.Reset()
		gtx := layout.Context{
			Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Exact(image.Pt(1000, 40)), Source: r.Source(),
		}
		b.layout(gtx, th, false)
		r.Frame(gtx.Ops)
		for _, e := range evs {
			r.Queue(e)
		}
	}
	quadro()
	quadro()
	x := float32(b.largurasAba[0] + b.largurasAba[1] + 20) // no título da "b"
	ev := func(k pointer.Kind, x, y float32, bt pointer.Buttons) pointer.Event {
		return pointer.Event{Kind: k, Position: f32.Pt(x, y), Source: pointer.Mouse, Buttons: bt}
	}
	quadro(ev(pointer.Move, x, 20, 0))
	quadro(ev(pointer.Press, x, 20, pointer.ButtonPrimary))
	for _, y := range []float32{40, 90, 160} {
		quadro(ev(pointer.Move, x, y, pointer.ButtonPrimary))
	}
	quadro(ev(pointer.Release, x, 160, 0))
	quadro()
	if destacada == nil || destacada.Title() != "b" {
		t.Fatalf("soltar abaixo da tira não destacou a b: %v", destacada)
	}
	if ordemAbas(b) != "painel,a,b" {
		t.Fatalf("a ordem mudou: %s", ordemAbas(b))
	}
}

// Perto da borda do "fora" um tremor da mão não pode ficar acendendo e
// apagando o fantasma: entra longe (limiarFora) e só sai bem perto da
// tira (metade dele).
func TestArrastarAbaForaTemFolga(t *testing.T) {
	b := barraDeTeste("a", "b")
	b.alturaTira = 40
	b.aoSoltarFora = func(Tab) {}
	b.segurando, b.arrasto, b.pressX, b.pressY = true, 1, 150, 20
	b.arrastar(150, 94, 8, 56) // 54 abaixo: ainda não
	if b.fora {
		t.Fatal("fora cedo demais")
	}
	b.arrastar(150, 97, 8, 56) // 57 abaixo: fora
	if !b.fora {
		t.Fatal("não entrou em fora")
	}
	b.arrastar(150, 80, 8, 56) // 40 abaixo: ainda fora (sai só abaixo de 28)
	if !b.fora {
		t.Fatal("saiu do fora num tremor")
	}
	b.arrastar(150, 60, 8, 56) // 20 abaixo: voltou
	if b.fora {
		t.Fatal("voltar para perto da tira não desistiu")
	}
}
