package main

import (
	"image"
	"image/color"
	"sync"
	"time"

	"gio.tools/icons"
	"gioui.org/app"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// AVISOS FLUTUANTES
//
// A confirmação curta de uma ação — "tela copiada", "host copiado",
// "clipboard recebido da sessão" — num cartão no canto de baixo à direita,
// que some sozinho, como os avisos da central do ChamadoJá. Antes cada
// tela avisava de um jeito (texto âmbar no alto do terminal, nota verde na
// barrinha da sessão) e algumas ações não avisavam nada.
//
// Cada aviso tem dono, como o menu e o diálogo: a janela onde a ação
// aconteceu (nil é a principal), e só ela o desenha. Seguro de qualquer
// goroutine — o clipboard recebido chega pela do processo da sessão.

type avisoFlutuante struct {
	dono  *app.Window
	tipo  string // ok | info | atencao | erro
	texto string
	desde time.Time
}

const (
	avisoVida    = 2600 * time.Millisecond
	avisoEntrada = 180 * time.Millisecond
	avisoSaida   = 220 * time.Millisecond
	maxAvisos    = 3
)

var (
	avisosMu sync.Mutex
	avisos   []*avisoFlutuante
)

// avisar mostra um aviso na janela dono (nil ou a principal: na principal).
// O mesmo texto de novo só reinicia o relógio dele, em vez de empilhar.
func avisar(dono *app.Window, tipo, texto string) {
	if dono == janelaPrincipal {
		dono = nil
	}
	avisosMu.Lock()
	agora := time.Now()
	novo := true
	for _, a := range avisos {
		if a.dono == dono && a.texto == texto {
			a.desde, a.tipo, novo = agora, tipo, false
		}
	}
	if novo {
		avisos = append(avisos, &avisoFlutuante{dono: dono, tipo: tipo, texto: texto, desde: agora})
		// muitos de uma vez: os mais velhos saem antes da hora
		var meus []int
		for i, a := range avisos {
			if a.dono == dono {
				meus = append(meus, i)
			}
		}
		for len(meus) > maxAvisos {
			avisos = append(avisos[:meus[0]], avisos[meus[0]+1:]...)
			meus = meus[1:]
			for k := range meus {
				meus[k]--
			}
		}
	}
	avisosMu.Unlock()
	w := dono
	if w == nil {
		w = janelaPrincipal
	}
	if w != nil {
		w.Invalidate()
	}
}

// layoutAvisos desenha os avisos da janela (nil: a principal), empilhados
// a partir do canto de baixo à direita, o mais novo embaixo. Vai no fim do
// quadro, por cima do conteúdo e abaixo do diálogo.
func layoutAvisos(gtx layout.Context, th *material.Theme, janela *app.Window) {
	if janela == janelaPrincipal {
		janela = nil
	}
	avisosMu.Lock()
	var meus []avisoFlutuante
	resto := avisos[:0]
	for _, a := range avisos {
		if gtx.Now.Sub(a.desde) >= avisoVida {
			continue
		}
		resto = append(resto, a)
		if a.dono == janela {
			meus = append(meus, *a)
		}
	}
	avisos = resto
	avisosMu.Unlock()
	if len(meus) == 0 {
		return
	}

	tela := gtx.Constraints.Max
	margem := gtx.Dp(18)
	y := tela.Y - margem
	proximo := time.Duration(-1)
	for i := len(meus) - 1; i >= 0; i-- {
		a := meus[i]
		idade := gtx.Now.Sub(a.desde)
		alfa, desce := float32(1), float32(0)
		if movimentoLigado.Load() {
			if idade < avisoEntrada {
				p := float32(idade) / float32(avisoEntrada)
				p = 1 - (1-p)*(1-p)*(1-p)
				alfa, desce = p, float32(gtx.Dp(10))*(1-p)
				proximo = 0
			} else if falta := avisoVida - idade; falta < avisoSaida {
				p := float32(falta) / float32(avisoSaida)
				alfa, desce = p, float32(gtx.Dp(6))*(1-p)
				proximo = 0
			}
		}
		if proximo != 0 {
			// sem animação em curso: o próximo quadro só quando este
			// começar a sair (ou sumir, sem movimento)
			quando := avisoVida - idade
			if movimentoLigado.Load() {
				quando -= avisoSaida
			}
			if proximo < 0 || quando < proximo {
				proximo = max(quando, 0)
			}
		}

		macro := op.Record(gtx.Ops)
		g := gtx
		g.Constraints = layout.Constraints{Max: image.Pt(min(gtx.Dp(380), tela.X-2*margem), tela.Y)}
		dims := cartaoAviso(g, th, a)
		desenho := macro.Stop()
		y -= dims.Size.Y
		pos := image.Pt(tela.X-margem-dims.Size.X, y+int(desce))
		func() {
			defer op.Offset(pos).Push(gtx.Ops).Pop()
			if alfa < 1 {
				defer paint.PushOpacity(gtx.Ops, alfa).Pop()
			}
			sombraElev(gtx, dims.Size, 12, &elevDialogo)
			superficieCartao(gtx, dims.Size, 12)
			desenho.Add(gtx.Ops)
		}()
		y -= gtx.Dp(8)
	}
	switch {
	case proximo == 0:
		gtx.Execute(op.InvalidateCmd{})
	case proximo > 0:
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(proximo)})
	}
}

func cartaoAviso(gtx layout.Context, th *material.Theme, a avisoFlutuante) layout.Dimensions {
	ic, cor := iconeAviso(a.tipo)
	return layout.Inset{Top: 11, Bottom: 11, Left: 14, Right: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return icone(gtx, ic, cor, 18)
			}),
			layout.Rigid(layout.Spacer{Width: 10}.Layout),
			// Rigid, e não Flexed: o cartão tem o tamanho do texto (até o
			// máximo de quem chama), e não a largura toda
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return paragrafo(th, fonteSansMedia, unit.Sp(13), a.texto, tema.Texto)(gtx)
			}),
		)
	})
}

func iconeAviso(tipo string) (*widget.Icon, color.NRGBA) {
	switch tipo {
	case "ok":
		return icons.ActionCheckCircle, tema.Verde
	case "atencao":
		return icons.AlertWarning, tema.AtencaoFg
	case "erro":
		return icons.AlertError, tema.ErroFg
	}
	return icons.ActionInfo, tema.Azul
}
