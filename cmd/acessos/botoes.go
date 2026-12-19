package main

import (
	"image/color"

	"gio.tools/icons"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// TODO botão do app nasce aqui. Peso visual é informação, não enfeite, e
// só se lê como informação se for o MESMO em todas as telas:
//
//	primário   — a ação que a tela existe para fazer (salvar, executar).
//	            cheio, cor de acento.
//	neutro     — recuo e saída segura (cancelar, fechar, voltar). NUNCA
//	            vermelho: pintar a saída de vermelho apaga o significado
//	            da cor no botão ao lado.
//	perigo     — o que destrói (remover, abortar, encerrar). Vermelho
//	            SÓLIDO, sempre, não só no hover, e acompanhado de
//	            confirmação com contagem quando não tem desfazer.
//	sutil      — ação de barra/filtro, terciária. Só vidro e contorno.
//
// Nenhuma tela escreve cor de botão direto: mexeu em botão, mexe aqui.

type pesoBotao int

const (
	pesoPrimario pesoBotao = iota
	pesoNeutro
	pesoPerigo
	pesoSutil
)

func (p pesoBotao) cores(hover bool) (fundo, borda, texto color.NRGBA) {
	switch p {
	case pesoPrimario:
		f := tema.AzulCheio
		if hover {
			f = tema.AzulCheioH
		}
		return f, transparente, hex(0xffffff)
	case pesoPerigo:
		f := tema.ErroFg
		if hover {
			f = tema.ErroH
		}
		return f, transparente, hex(0xffffff)
	case pesoSutil:
		// sem borda: só texto, com fundo no hover (o "ghost" da central)
		f := transparente
		if hover {
			f = tinta(tema.Texto, 0.07)
		}
		return f, transparente, tema.Sec
	default: // neutro
		// como o botão da central: o hover escurece a BORDA, não o fundo
		b := tema.CardBorda
		if hover {
			b = tema.Sec
		}
		return tema.Elevado, b, tema.Texto
	}
}

// botao desenha um botão de texto com o peso pedido. desligado deixa o
// botão apagado e inerte (a caixa continua igual: estado muda cor, nunca
// dimensão).
func botao(gtx layout.Context, th *material.Theme, btn *widget.Clickable,
	rot string, peso pesoBotao, desligado bool) layout.Dimensions {

	if desligado {
		if peso == pesoPerigo {
			// Destrutivo é vermelho SEMPRE, inclusive esperando a
			// contagem da confirmação em lote: cinza ali apagava o aviso
			// justamente nos 3s em que a pessoa está lendo o que vai
			// sumir. Vermelho apagado (fundo de erro, texto de erro) diz
			// "perigoso, ainda não" sem parecer clicável.
			return caixaBotao(gtx, th, nil, rot, tema.ErroBg, comAlfa(tema.ErroFg, 0.45), tema.ErroFg)
		}
		return caixaBotao(gtx, th, nil, rot, tinta(tema.Texto, 0.04), tema.CardBorda, tema.Fraco)
	}
	f0, b0, t0 := peso.cores(false)
	f1, b1, t1 := peso.cores(true)
	h := progressoHover(gtx, btn, btn.Hovered())
	return caixaBotao(gtx, th, btn, rot, misturarCor(f0, f1, h), misturarCor(b0, b1, h), misturarCor(t0, t1, h))
}

func caixaBotao(gtx layout.Context, th *material.Theme, btn *widget.Clickable,
	rot string, fundo, borda, texto color.NRGBA) layout.Dimensions {

	// 36 de altura, raio 10, rótulo em Space Grotesk centrado (a largura
	// pode vir fixa, de botaoLargura) — a mesma família dos botões da
	// barra do Painel, um degrau menor por morar dentro de diálogo.
	conteudo := func(gtx layout.Context) layout.Dimensions {
		if btn != nil {
			pointer.CursorPointer.Add(gtx.Ops)
		}
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				superficieRelevo(gtx, gtx.Constraints.Min, fundo, borda, 10)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.Y = gtx.Dp(36)
				return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 16, Right: 16}.Layout(gtx,
						negrito(txt(th, fonteSans, unit.Sp(13), rot, texto)).Layout)
				})
			},
		)
	}
	if btn == nil {
		return conteudo(gtx)
	}
	return btn.Layout(gtx, conteudo)
}

// Atalhos de leitura. São os nomes usados pelas telas.
func botaoPrimario(gtx layout.Context, th *material.Theme, b *widget.Clickable, rot string) layout.Dimensions {
	return botao(gtx, th, b, rot, pesoPrimario, false)
}

func botaoNeutro(gtx layout.Context, th *material.Theme, b *widget.Clickable, rot string) layout.Dimensions {
	return botao(gtx, th, b, rot, pesoNeutro, false)
}

func botaoPerigo(gtx layout.Context, th *material.Theme, b *widget.Clickable, rot string) layout.Dimensions {
	return botao(gtx, th, b, rot, pesoPerigo, false)
}

func botaoSutil(gtx layout.Context, th *material.Theme, b *widget.Clickable, rot string) layout.Dimensions {
	return botao(gtx, th, b, rot, pesoSutil, false)
}

// botaoIconePerigo é o botaoPerigo sem rótulo, para quando só cabe um
// ícone (ex: lixeira numa barra estreita) — mesmo vermelho SÓLIDO,
// sempre, não só no hover; a regra de peso não muda por faltar o texto.
func botaoIconePerigo(gtx layout.Context, b *widget.Clickable, ic *widget.Icon) layout.Dimensions {
	fundo, _, cor := pesoPerigo.cores(b.Hovered())
	return b.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				superficie(gtx, gtx.Constraints.Min, fundo, transparente, 10)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(10).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return icone(gtx, ic, cor, 16)
				})
			},
		)
	})
}

// botaoLargura força uma largura fixa — usado onde o rótulo muda (a
// contagem regressiva das ações destrutivas) e o botão não pode pular.
func botaoLargura(gtx layout.Context, larg unit.Dp) layout.Context {
	l := gtx.Dp(larg)
	gtx.Constraints.Min.X, gtx.Constraints.Max.X = l, l
	return gtx
}

// fundoLinha é o fundo de uma linha clicável de lista (máquina da massa,
// arquivo do SFTP...): o mesmo cartão de sempre, e sob o mouse a borda
// escurece e o fundo puxa um tom — como o botão neutro e as linhas da
// central. Cartão grande que sobe no hover é o do Painel (dashTab.card);
// linha de lista não sobe, para a coluna não "dançar" com o ponteiro.
func fundoLinha(gtx layout.Context, btn *widget.Clickable, raio unit.Dp) layout.Dimensions {
	sz := gtx.Constraints.Min
	h := progressoHover(gtx, btn, btn.Hovered())
	fundo := misturarCor(tema.CardTinta, misturarCor(tema.CardTinta, tema.Texto, 0.04), h)
	borda := misturarCor(tema.CardBorda, tema.Sec, h*0.6)
	pointer.CursorPointer.Add(gtx.Ops)
	sombra(gtx, sz, raio)
	superficie(gtx, sz, fundo, borda, raio)
	return layout.Dimensions{Size: sz}
}

// fundoItem é o fundo de um item de lista DENTRO de um painel (snippet da
// massa, snippet do terminal): sem cartão em volta, só um tom sob o mouse
// e o azul fraco com fio azul quando é o escolhido — como os itens da
// barra lateral da central. Linha que é cartão por si (máquina da massa)
// usa fundoLinha.
func fundoItem(gtx layout.Context, btn *widget.Clickable, escolhido bool) layout.Dimensions {
	sz := gtx.Constraints.Min
	h := progressoHover(gtx, btn, btn.Hovered())
	fundo, borda := tinta(tema.Texto, 0.06*float64(h)), transparente
	if escolhido {
		fundo, borda = tema.AzulFraco, tema.Azul
	}
	pointer.CursorPointer.Add(gtx.Ops)
	superficie(gtx, sz, fundo, borda, 8)
	return layout.Dimensions{Size: sz}
}

// campoFiltro é a busca com lupa (pasta do SFTP, snippets do terminal):
// o campo afundado de sempre, texto em sans.
func campoFiltro(gtx layout.Context, th *material.Theme, ed *widget.Editor, dica string) layout.Dimensions {
	ed.SingleLine = true
	marcarFoco(gtx.Focused(ed))
	return layout.Stack{}.Layout(gtx,
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			fundoCampo(gtx, gtx.Constraints.Min, gtx.Focused(ed))
			return layout.Dimensions{Size: gtx.Constraints.Min}
		}),
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Inset{Top: 8, Bottom: 8, Left: 10, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return icone(gtx, icons.ActionSearch, tema.Fraco, 16)
					}),
					layout.Rigid(layout.Spacer{Width: 8}.Layout),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						es := material.Editor(th, ed, dica)
						es.Font = fonteSans
						es.TextSize = unit.Sp(12.5)
						es.Color = tema.Texto
						es.HintColor = tema.Fraco
						return es.Layout(gtx)
					}),
				)
			})
		}),
	)
}
