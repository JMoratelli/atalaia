package main

import (
	"image"
	"sync"

	"gioui.org/app"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// Um modal por vez, guardado num global porque a janela é uma só. Enquanto
// há modal aberto, o teclado cru do Wayland NÃO vai para a aba (senão o que
// se digita na senha mestra cairia dentro da sessão VNC/RDP) — ver main.go.
//
// O acesso é protegido por mutex porque o runner da execução em massa
// abre diálogo DE OUTRA GOROUTINE (ele bloqueia esperando a resposta do
// operador); sem isso haveria corrida com o layout, que roda na goroutine
// da janela.
var (
	modalMu    sync.Mutex
	modalAtual dialogo
	// modalDono é a janela que desenha o modal; nil é a principal. Uma
	// aba destacada (janelasessao.go) abre os diálogos dela na própria
	// janela, por abrirDialogoEm — senão a confirmação de excluir do SFTP
	// destacado aparecia na janela principal, talvez escondida atrás.
	// Cada janela desenha só o modal que é dela, como o menu (menu.go).
	modalDono *app.Window
)

// dialogo é o que um modal precisa saber fazer. O corpo é desenhado dentro
// de um cartão OPACO e centralizado: vidro em modal deixa o conteúdo da
// janela aparecer atrás do texto que se precisa ler (gtk.md §8).
type dialogo interface {
	Titulo() string
	Corpo(gtx layout.Context, th *material.Theme) layout.Dimensions
	Largura() unit.Dp
}

func abrirDialogo(d dialogo) { abrirDialogoEm(nil, d) }

// abrirDialogoEm abre o diálogo na janela dono (nil ou a principal: na
// principal).
func abrirDialogoEm(dono *app.Window, d dialogo) {
	if dono == janelaPrincipal {
		dono = nil
	}
	modalMu.Lock()
	modalAtual, modalDono = d, dono
	modalMu.Unlock()
}

func fecharDialogo() {
	modalMu.Lock()
	modalAtual, modalDono = nil, nil
	modalMu.Unlock()
}

// devolverDialogo leva para a janela principal o diálogo que era da
// janela w, que está fechando: sem quem o desenhe, ele ficaria aberto e
// invisível, e com modal aberto o teclado não chega a aba nenhuma.
func devolverDialogo(w *app.Window) {
	modalMu.Lock()
	if modalDono == w {
		modalDono = nil
	}
	modalMu.Unlock()
}

// dialogoDa devolve o modal se ele é da janela w (nil: a principal).
func dialogoDa(w *app.Window) dialogo {
	modalMu.Lock()
	defer modalMu.Unlock()
	if modalDono != w {
		return nil
	}
	return modalAtual
}

func dialogoAtual() dialogo {
	modalMu.Lock()
	defer modalMu.Unlock()
	return modalAtual
}

func temDialogo() bool { return dialogoAtual() != nil }

var tagModal = new(int)

// layoutModal desenha o véu e o cartão por cima de TUDO. O véu também
// engole os eventos de ponteiro: sem isso dá pra clicar num card do painel
// com o diálogo aberto na frente.
func layoutModal(gtx layout.Context, th *material.Theme) layout.Dimensions {
	return layoutModalEm(gtx, th, nil)
}

// layoutModalEm desenha o modal da janela w (nil: a principal).
func layoutModalEm(gtx layout.Context, th *material.Theme, w *app.Window) layout.Dimensions {
	d := dialogoDa(w)
	if d == nil {
		return layout.Dimensions{}
	}
	size := gtx.Constraints.Max

	// Esc fecha QUALQUER diálogo, aqui, uma vez só — antes só cofre e
	// credenciais efêmeras tinham a própria saída, e o resto (conexão,
	// chaveiro, snippets, ajustes) prendia a pessoa até ela achar o
	// Cancelar. Os que já tratam Esc continuam tratando: fecharDialogo
	// duas vezes no mesmo quadro é inofensivo (a segunda não acha nada).
	for {
		ev, ok := gtx.Event(key.Filter{Name: key.NameEscape})
		if !ok {
			break
		}
		if ke, isKey := ev.(key.Event); isKey && ke.State == key.Press {
			fecharDialogo()
			return layout.Dimensions{}
		}
	}

	veuVinheta(gtx, size)

	area := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, tagModal)
	area.Pop()
	for {
		ev, ok := gtx.Source.Event(pointer.Filter{
			Target: tagModal,
			Kinds:  pointer.Press | pointer.Release | pointer.Move | pointer.Drag | pointer.Scroll,
		})
		if !ok || ev == nil {
			break
		}
	}

	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		larg := gtx.Dp(d.Largura())
		if larg > size.X-gtx.Dp(24) {
			larg = size.X - gtx.Dp(24)
		}
		gtx.Constraints.Min.X = larg
		gtx.Constraints.Max.X = larg
		gtx.Constraints.Min.Y = 0

		macro := op.Record(gtx.Ops)
		dims := layout.Inset{Top: 20, Bottom: 20, Left: 22, Right: 22}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(negrito(txt(th, fonteTitulo, unit.Sp(17), d.Titulo(), tema.Texto)).Layout),
					layout.Rigid(layout.Spacer{Height: 14}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return d.Corpo(gtx, th)
					}),
				)
			})
		conteudo := macro.Stop()

		// peso vem da SOMBRA, não de vidro: o cartão é opaco.
		sombraElev(gtx, dims.Size, 16, &elevDialogo)
		superficieCartao(gtx, dims.Size, 16)
		conteudo.Add(gtx.Ops)
		return dims
	})
}

// campoSenha é o editor mascarado dos diálogos de senha.
func campoSenha(gtx layout.Context, th *material.Theme, ed *widget.Editor, dica string) layout.Dimensions {
	marcarFoco(gtx.Focused(ed))
	ed.SingleLine = true
	ed.Submit = true
	ed.Mask = '•'
	focado := gtx.Focused(ed)
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			fundoCampo(gtx, gtx.Constraints.Min, focado)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Inset{Top: 9, Bottom: 9, Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				e := material.Editor(th, ed, dica)
				e.Font = fonteMono
				e.TextSize = spCorpo
				e.Color = tema.Texto
				e.HintColor = tema.Fraco
				return e.Layout(gtx)
			})
		},
	)
}

// espaco devolve um separador vertical simples.
func espaco(h unit.Dp) layout.FlexChild {
	return layout.Rigid(layout.Spacer{Height: h}.Layout)
}

var _ = image.Point{}

// veuVinheta: o véu atrás do diálogo, mais fechado nas bordas que no
// meio. Escurecimento chapado lia como uma película por cima do app; com
// a vinheta o olho vai sozinho para o centro, onde o diálogo está, e o
// app atrás continua reconhecível.
func veuVinheta(gtx layout.Context, size image.Point) {
	veu := tema.Palco
	veu.A = 120
	paint.FillShape(gtx.Ops, veu, clip.Rect{Max: size}.Op())
	borda := tema.Palco
	borda.A = 80
	// gradCSS usa a convenção de ângulo do CSS: 180° desce do topo, 0°
	// sobe da base, 90° vai da esquerda, 270° vem da direita.
	gradCSS(gtx, size, 180, borda, 0, transparente, 0.4)
	gradCSS(gtx, size, 0, borda, 0, transparente, 0.4)
	gradCSS(gtx, size, 90, borda, 0, transparente, 0.3)
	gradCSS(gtx, size, 270, borda, 0, transparente, 0.3)
}
