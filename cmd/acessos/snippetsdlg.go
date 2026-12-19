package main

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"acessos-go/internal/massa/model"
	"acessos-go/internal/massa/snippets"

	"gio.tools/icons"
	"gioui.org/app"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// dlgSnippets é a biblioteca de comandos: o mesmo snippets.ini que o app
// original usa, e o mesmo formato do comandos.ini do executor em massa —
// um arquivo só, lido pelos três lugares que precisam dele (aqui, a aba de
// massa e o terminal SSH).
//
// Quando aberto de dentro de um terminal, ganha o botão "inserir": o
// comando vai para a sessão em vez de ser só editado.
type dlgSnippets struct {
	w       *app.Window
	caminho string
	snips   []model.Snippet
	sel     int
	inserir func(string) // != nil quando veio de um terminal SSH

	lista      widget.List
	btnLinha   []widget.Clickable
	btnNovo    widget.Clickable
	btnRemove  widget.Clickable
	btnSalvar  widget.Clickable
	btnInseri  widget.Clickable
	btnFechar  widget.Clickable
	descricao  widget.Editor
	comando    widget.Editor
	root       widget.Clickable
	usaRoot    bool
	btnPlat    [3]widget.Clickable
	plataforma int // 0 linux, 1 windows, 2 ambos
	erro       string

	// guardar cifrado (ver snippetsarq.go): o comando vai selado pelo
	// cofre e aparece mascarado; "mostrar" é para conferir o que se digitou.
	cifrar     widget.Clickable
	usaCifra   bool
	btnMostrar widget.Clickable
	mostrar    bool
}

func abrirSnippets(w *app.Window, caminho string, inserir func(string)) {
	d := &dlgSnippets{w: w, caminho: caminho, sel: -1, inserir: inserir}
	d.lista.Axis = layout.Vertical
	d.descricao.SingleLine = true
	d.recarregar()
	abrirDialogo(d)
}

func (d *dlgSnippets) Titulo() string   { return "Snippets" }
func (d *dlgSnippets) Largura() unit.Dp { return 820 }

func (d *dlgSnippets) recarregar() {
	s, err := snippets.CarregarSnippets(d.caminho)
	if err != nil {
		d.erro = err.Error()
		return
	}
	sort.Slice(s, func(i, j int) bool { return s[i].Descricao < s[j].Descricao })
	d.snips = s
	d.btnLinha = make([]widget.Clickable, len(s))
	if d.sel >= len(s) {
		d.sel = -1
	}
}

func (d *dlgSnippets) escolher(i int) {
	s := d.snips[i]
	texto, err := textoDoSnippet(s)
	if errors.Is(err, errCofreTrancado) && pedirCofreApp != nil {
		// o pedido da senha toma o lugar da biblioteca; ela volta com o
		// snippet escolhido assim que o cofre abrir.
		pedirCofreApp(func() {
			abrirDialogo(d)
			d.escolher(i)
		})
		return
	}
	d.sel = i
	d.erro = ""
	if err != nil {
		// Selado com outra chave (arquivo trazido de outra máquina, troca
		// de senha que não passou por aqui): o comando fica vazio, e quem
		// sabe o conteúdo digita de novo para regravar — ou remove.
		texto = ""
		d.erro = "não deu para abrir este snippet cifrado: " + err.Error()
	}
	d.descricao.SetText(s.Descricao)
	d.comando.SetText(texto)
	d.usaRoot = s.Root
	d.usaCifra, d.mostrar = snippetCifrado(s), false
	d.plataforma = indicePlataforma(s.Plataforma)
}

// idLivre desempata o id de um snippet novo: o id sai da descrição sem
// maiúsculas nem acentos, e "Senha PDV" e "senha pdv" dariam a mesma seção
// — com dois [id] iguais, quem procura pelo id (o terminal, ao digitar um
// cifrado) pode pegar o outro.
func idLivre(base string, todos []model.Snippet) string {
	usado := map[string]bool{}
	for _, s := range todos {
		usado[s.ID] = true
	}
	id := base
	for n := 2; usado[id]; n++ {
		id = fmt.Sprintf("%s_%d", base, n)
	}
	return id
}

func indicePlataforma(p model.Plataforma) int {
	switch p {
	case model.Windows:
		return 1
	case model.Ambos:
		return 2
	}
	return 0
}

func plataformaDoIndice(i int) model.Plataforma {
	switch i {
	case 1:
		return model.Windows
	case 2:
		return model.Ambos
	}
	return model.Linux
}

func (d *dlgSnippets) salvar() {
	desc := strings.TrimSpace(d.descricao.Text())
	cmd := strings.TrimSpace(d.comando.Text())
	if d.usaCifra {
		// segredo vai como foi digitado: espaço no começo ou no fim de uma
		// senha faz parte dela. Só a quebra de linha do fim sai.
		cmd = strings.TrimRight(d.comando.Text(), "\r\n")
	}
	if desc == "" || strings.TrimSpace(cmd) == "" {
		d.erro = "descrição e comando são obrigatórios"
		return
	}
	if d.usaCifra {
		if cofreAberto == nil {
			if pedirCofreApp == nil {
				d.erro = "destranque o cofre para guardar cifrado"
				return
			}
			pedirCofreApp(func() {
				abrirDialogo(d)
				d.salvar()
			})
			return
		}
		selado, err := cofreAberto.Cifrar(cmd)
		if err != nil {
			d.erro = err.Error()
			return
		}
		cmd = selado
	}
	novo := model.Snippet{
		Descricao: desc, Comando: cmd, Root: d.usaRoot,
		Plataforma: plataformaDoIndice(d.plataforma),
	}
	if d.sel >= 0 && d.sel < len(d.snips) {
		novo.ID = d.snips[d.sel].ID
		d.snips[d.sel] = novo
	} else {
		// ID derivado da descrição, como faz o app original: o arquivo é
		// editável à mão, e [id] legível vale mais que um número.
		novo.ID = idLivre(snippets.IDValido(desc), d.snips)
		d.snips = append(d.snips, novo)
	}
	if err := snippets.SalvarSnippets(d.caminho, d.snips); err != nil {
		d.erro = err.Error()
		return
	}
	d.erro = ""
	d.recarregar()
	// a lista volta reordenada pela descrição: a seleção segue o snippet
	// salvo, senão "remover" apontaria para o que caiu no índice antigo.
	d.sel = -1
	for i := range d.snips {
		if d.snips[i].ID == novo.ID {
			d.sel = i
		}
	}
}

func (d *dlgSnippets) Corpo(gtx layout.Context, th *material.Theme) layout.Dimensions {
	for i := range d.btnLinha {
		if d.btnLinha[i].Clicked(gtx) {
			d.escolher(i)
		}
	}
	if d.btnNovo.Clicked(gtx) {
		d.sel = -1
		d.descricao.SetText("")
		d.comando.SetText("")
		d.usaRoot = false
		d.usaCifra, d.mostrar = false, false
		d.erro = ""
	}
	if d.cifrar.Clicked(gtx) {
		d.usaCifra = !d.usaCifra
		d.mostrar = false
	}
	if d.btnMostrar.Clicked(gtx) {
		d.mostrar = !d.mostrar
	}
	d.comando.Mask = 0
	if d.usaCifra && !d.mostrar {
		d.comando.Mask = '•'
	}
	// Enter na descrição salva; no comando, que tem várias linhas, Enter
	// continua sendo quebra de linha.
	if enterConfirma(gtx, &d.descricao) || d.btnSalvar.Clicked(gtx) {
		d.salvar()
	}
	if d.root.Clicked(gtx) {
		d.usaRoot = !d.usaRoot
	}
	for i := range d.btnPlat {
		if d.btnPlat[i].Clicked(gtx) {
			d.plataforma = i
		}
	}
	if d.btnFechar.Clicked(gtx) {
		fecharDialogo()
	}
	if d.btnInseri.Clicked(gtx) && d.inserir != nil {
		d.inserir(d.comando.Text())
		fecharDialogo()
	}
	if d.btnRemove.Clicked(gtx) && d.sel >= 0 && d.sel < len(d.snips) {
		alvo := d.snips[d.sel]
		confirmarDestrutivo(d.w, "Remover snippet", []string{alvo.Descricao},
			"Remover definitivamente", func() {
				resto := append([]model.Snippet{}, d.snips[:d.sel]...)
				resto = append(resto, d.snips[d.sel+1:]...)
				if err := snippets.SalvarSnippets(d.caminho, resto); err != nil {
					fmt.Println(err)
					return
				}
				d.sel = -1
				d.recarregar()
				abrirDialogo(d) // volta para a biblioteca
			})
	}

	alturaMax := gtx.Constraints.Max.Y / 2
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.Y = alturaMax
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					larg := gtx.Dp(300)
					gtx.Constraints.Min.X, gtx.Constraints.Max.X = larg, larg
					// A lista ganha fundo próprio: branco sobre branco com
					// texto cinza não separa nada, e era isso que deixava a
					// tela "opaca". Aqui a coluna tem superfície e borda.
					return layout.Background{}.Layout(gtx,
						func(gtx layout.Context) layout.Dimensions {
							superficie(gtx, gtx.Constraints.Min, tinta(tema.Texto, 0.03), tema.CardBorda, 12)
							return layout.Dimensions{Size: gtx.Constraints.Min}
						},
						func(gtx layout.Context) layout.Dimensions {
							return layout.UniformInset(4).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return d.listaSnips(gtx, th)
							})
						},
					)
				}),
				layout.Rigid(layout.Spacer{Width: 10}.Layout),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return d.editor(gtx, th)
				}),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if d.erro == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: 6}.Layout(gtx, rotulo(th, fonteSans, spRotulo, d.erro, tema.ErroFg))
		}),
		espaco(12),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return botaoSutil(gtx, th, &d.btnNovo, "novo")
				}),
				layout.Rigid(layout.Spacer{Width: 6}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					// remover é destrutivo: vermelho sempre
					return botaoPerigo(gtx, th, &d.btnRemove, "remover")
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Dimensions{Size: gtx.Constraints.Min}
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return botaoNeutro(gtx, th, &d.btnFechar, "Fechar")
				}),
				layout.Rigid(layout.Spacer{Width: 8}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if d.inserir == nil {
						return layout.Dimensions{}
					}
					return layout.Inset{Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return botaoPrimario(gtx, th, &d.btnInseri, "Inserir no terminal")
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return botaoPrimario(gtx, th, &d.btnSalvar, "Salvar")
				}),
			)
		}),
	)
}

var _ = icons.ActionCode

// listaSnips: uma linha por snippet, com a PLATAFORMA visível. Um comando
// de Windows rodando num PDV Linux (e vice-versa) é erro caro, e o arquivo
// guarda essa informação desde sempre — ela só não estava aparecendo.
func (d *dlgSnippets) listaSnips(gtx layout.Context, th *material.Theme) layout.Dimensions {
	return material.List(th, &d.lista).Layout(gtx, len(d.snips), func(gtx layout.Context, i int) layout.Dimensions {
		s := d.snips[i]
		return d.btnLinha[i].Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					fundo, borda := tema.Cartao, transparente
					switch {
					case i == d.sel:
						fundo, borda = tema.AzulFraco, tema.Azul
					case d.btnLinha[i].Hovered():
						fundo, borda = tema.Hover, tema.Borda2
					}
					superficie(gtx, gtx.Constraints.Min, fundo, borda, 8)
					return layout.Dimensions{Size: gtx.Constraints.Min}
				},
				func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return layout.Inset{Top: 6, Bottom: 6, Left: 8, Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return selinhoPlataforma(gtx, th, s.Plataforma)
									}),
									layout.Rigid(layout.Spacer{Width: 6}.Layout),
									layout.Flexed(1, rotulo(th, fonteSans, spCorpo, s.Descricao, tema.Texto)),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										if !s.Root {
											return layout.Dimensions{}
										}
										return rotulo(th, fonteMono, spCardMeta, "root", tema.AtencaoFg)(gtx)
									}),
								)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Inset{Left: 34, Top: 2}.Layout(gtx,
									rotuloLinha(th, fonteMono, spCardMeta, previaSnippet(s), tema.Sec))
							}),
						)
					})
				},
			)
		})
	})
}

// selinhoPlataforma: linux / windows / ambos, com a mesma cor em todo o
// app (ambos = neutro, porque vale para os dois).
func selinhoPlataforma(gtx layout.Context, th *material.Theme, p model.Plataforma) layout.Dimensions {
	rot, fundo, cor := "univ", tinta(tema.Texto, 0.08), tema.Sec
	switch p {
	case model.Linux:
		rot, fundo, cor = "linux", tema.VerdeFraco, tema.Verde
	case model.Windows:
		rot, fundo, cor = "win", tema.AzulFraco, tema.Azul
	}
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			superficie(gtx, gtx.Constraints.Min, fundo, transparente, 4)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 1, Bottom: 1, Left: 5, Right: 5}.Layout(gtx,
				negrito(txt(th, fonteMono, spCardMeta, rot, cor)).Layout)
		},
	)
}

// editor é a coluna direita: descrição, comando e as opções do snippet.
func (d *dlgSnippets) editor(gtx layout.Context, th *material.Theme) layout.Dimensions {
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			superficie(gtx, gtx.Constraints.Min, tema.Cartao, tema.CardBorda, 12)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = gtx.Constraints.Max
			return layout.UniformInset(10).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return caixaEditor(gtx, th, &d.descricao, "descrição", 0)
					}),
					espaco(6),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						alt := unit.Dp(float32(gtx.Constraints.Max.Y) / gtx.Metric.PxPerDp)
						return caixaEditor(gtx, th, &d.comando, "comando", alt)
					}),
					espaco(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return caixaMarcar(gtx, th, &d.root, d.usaRoot, "sugerir root")
							}),
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								return layout.Dimensions{Size: gtx.Constraints.Min}
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return segmentado(gtx, th,
									[]*widget.Clickable{&d.btnPlat[0], &d.btnPlat[1], &d.btnPlat[2]},
									[]string{"linux", "windows", "ambos"}, d.plataforma)
							}),
						)
					}),
					espaco(8),
					layout.Rigid(d.linhaCifra(th)),
				)
			})
		},
	)
}

// linhaCifra: "guardar cifrado" e, marcado, o "mostrar" do conteúdo. Linha
// própria porque a de cima (root + plataforma) já ocupa a largura toda.
func (d *dlgSnippets) linhaCifra(th *material.Theme) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return caixaMarcar(gtx, th, &d.cifrar, d.usaCifra, "guardar cifrado")
			}),
			// a dica é o que encolhe (uma linha, com reticências): o botão
			// "mostrar" nunca pode ser espremido por ela.
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				if !d.usaCifra {
					return layout.Dimensions{Size: gtx.Constraints.Min}
				}
				dims := layout.Inset{Left: 10, Right: 8}.Layout(gtx,
					rotuloLinha(th, fonteSans, spNota, "selado com a senha mestra", tema.Fraco))
				dims.Size.X = gtx.Constraints.Max.X
				return dims
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !d.usaCifra {
					return layout.Dimensions{}
				}
				rot := "mostrar"
				if d.mostrar {
					rot = "esconder"
				}
				return botaoSutil(gtx, th, &d.btnMostrar, rot)
			}),
		)
	}
}
