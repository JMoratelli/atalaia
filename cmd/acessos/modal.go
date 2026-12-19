package main

import (
	"image"
	"sync"
	"time"

	"gioui.org/app"
	"gioui.org/f32"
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

	entra := entradaModal(gtx, d)
	veuVinheta(gtx, size, entra)
	if btnFecharModal.Clicked(gtx) {
		fecharDialogo()
		return layout.Dimensions{}
	}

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
		dims := layout.Inset{Top: 18, Bottom: 22, Left: 24, Right: 18}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					// título e o X no canto, como o diálogo da central
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Flexed(1, negrito(txt(th, fonteTitulo, unit.Sp(19), d.Titulo(), tema.Texto)).Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return botaoFecharDialogo(gtx)
							}),
						)
					}),
					layout.Rigid(layout.Spacer{Height: 12}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return d.Corpo(gtx, th)
						})
					}),
				)
			})
		conteudo := macro.Stop()

		// Cartão sólido, borda de 1px e o peso na SOMBRA — sem brilho nem
		// borda de luz (ver superficieCartao). Na entrada, cresce a partir
		// do centro e aparece junto com o véu.
		if entra < 1 {
			s := 0.96 + 0.04*entra
			c := layout.FPt(dims.Size).Mul(0.5)
			defer op.Affine(f32.Affine2D{}.Scale(c, f32.Pt(s, s))).Push(gtx.Ops).Pop()
			defer paint.PushOpacity(gtx.Ops, entra).Pop()
		}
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

// veuVinheta: o véu atrás do diálogo. Era uma vinheta (mais fechada nas
// bordas, em degradê); desde 2026-12-19 é chapado, como o das centrais do
// ChamadoJá e da HexagonCall: junto do cartão sólido a vinheta lia como
// efeito. a: de 0 a 1, para entrar junto com o cartão.
func veuVinheta(gtx layout.Context, size image.Point, a float32) {
	alfa := float32(0.40)
	if tema.Escuro {
		alfa = 0.55
	}
	paint.FillShape(gtx.Ops, comAlfa(tema.Palco, float64(alfa*a)), clip.Rect{Max: size}.Op())
}

// A entrada do diálogo: aparece e cresce de 96% a 100% em duracaoEntrada,
// saída suave — o "zoom-in" do diálogo da central. Sem movimento no
// sistema (movimento.go), aparece de uma vez. modalEntrou guarda QUAL
// diálogo já entrou: trocar de diálogo (cofre depois do editor de
// conexão, por exemplo) anima o novo.
const duracaoEntrada = 180 * time.Millisecond

var (
	modalEntrou   dialogo
	modalEntrouEm time.Time
	// btnFecharModal: o X do canto do diálogo (o Esc faz o mesmo)
	btnFecharModal widget.Clickable
)

func entradaModal(gtx layout.Context, d dialogo) float32 {
	if d != modalEntrou {
		modalEntrou, modalEntrouEm = d, gtx.Now
	}
	if !movimentoLigado.Load() {
		return 1
	}
	p := float32(gtx.Now.Sub(modalEntrouEm)) / float32(duracaoEntrada)
	if p >= 1 {
		return 1
	}
	gtx.Execute(op.InvalidateCmd{})
	if p < 0 {
		p = 0
	}
	return 1 - (1-p)*(1-p)*(1-p) // saída suave (cúbica)
}

// botaoFecharDialogo é o X do canto do diálogo: discreto (Fraco), com véu
// no hover — fechar um diálogo não destrói nada, então nada de vermelho.
func botaoFecharDialogo(gtx layout.Context) layout.Dimensions {
	return btnFecharModal.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		lado := gtx.Dp(28)
		gtx.Constraints = layout.Exact(image.Pt(lado, lado))
		pointer.CursorPointer.Add(gtx.Ops)
		cor := tema.Fraco
		if btnFecharModal.Hovered() {
			cor = tema.Texto
			superficie(gtx, gtx.Constraints.Min, tinta(tema.Texto, 0.07), transparente, 8)
		}
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return icone(gtx, iconeFechar, cor, 17)
		})
	})
}
