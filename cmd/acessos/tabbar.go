package main

import (
	"image"
	"image/color"
	"time"

	"gio.tools/icons"
	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/pointer"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// As medidas da aba (altura, raio, curvas) estão em moldura.go: desde a
// 2.9 a tira de abas mora dentro do topo, e a aba ativa se funde à folha.
const (
	abaEspaco = unit.Dp(4) // entre uma aba e a seguinte
)

// tabBar é a tira de abas-documento (padrão B). Desde a 2.9 mora dentro do
// topo: aba em repouso sem fundo, sob o mouse um véu com os cantos de cima
// redondos, e a ativa pintada com a folha e contornada (ver layoutAba).
type tabBar struct {
	// tagRolagem/acumulado: trocar de aba com a rodinha. Mouse de alta
	// resolução manda dezenas de eventos fracionários por volta do
	// dente — somamos até completar um "click" inteiro e só então
	// andamos UMA aba, senão uma rodada varre a tira toda.
	tagRolagem    *int
	acumulado     float32
	ultimaRolagem time.Time
	largurasAba   []int

	// chaves identifica O QUE cada aba é (protocolo + máquina) para não
	// abrir duas vezes a mesma coisa. Fica FORA do rótulo porque o rótulo
	// de uma conexão salva mostra só o nome da máquina — o protocolo já
	// está no selo colorido ao lado.
	chaves    map[Tab]string
	tabs      []Tab
	selectBtn []widget.Clickable
	closeBtn  []widget.Clickable
	idx       int

	// Arrastar para reordenar: apertar numa aba e arrastar leva a aba
	// junto, e ela troca de lugar com a vizinha quando o cursor passa do
	// meio dela. arrasto é o índice ATUAL da aba levada e pressX, onde o
	// botão desceu; reordenando só liga depois de passar do limiar, para
	// um clique com a mão tremida continuar sendo clique. Os Clickables
	// ficam com a POSIÇÃO, e não com a aba: o Gio entrega os eventos pelo
	// endereço deles, e trocá-los no meio de um aperto deixaria o clique
	// preso na aba errada.
	segurando    bool
	reordenando  bool
	arrasto      int
	pressX       float32
	pressY       float32
	fimReordenar time.Time

	// Arrastar para FORA da tira (para baixo, até a área da sessão, ou
	// para cima, além da janela) e soltar destaca a aba em janela própria:
	// fora diz que o ponteiro está longe o bastante, e aoSoltarFora é
	// quem destaca (main.go). Enquanto está fora a ordem não muda, e a
	// aba levada fica translúcida — é o aviso de que soltar ali a tira
	// da tira. alturaTira vem do último desenho.
	fora         bool
	aoSoltarFora func(Tab)
	alturaTira   int

	// aoClicarVazio: clique no vazio da tira, onde não há aba (main.go
	// solta o teclado da sessão — ver estadoJanela.tecladoSolto).
	aoClicarVazio func()
}

// Rolagem da tira: UM passo por gesto.
//
// Roda de alta definição não manda "um dente": manda uma enxurrada de
// deltas fracionários, dezenas por volta. Só somar e dividir por um passo
// fazia uma rodada varrer a tira inteira. Então valem as duas coisas: um
// mínimo de deslocamento (para o toque leve não contar) E um intervalo
// mínimo entre trocas (para a enxurrada contar como um gesto só).
const (
	passoRolagem     = 8                      // pixels que já valem um passo
	intervaloRolagem = 140 * time.Millisecond // uma aba por gesto

	// limiarArrasto: quanto o ponteiro anda, apertado, antes de virar
	// arrasto. folgaCliqueArrasto: depois de soltar uma aba arrastada, o
	// clique que o Clickable dela ainda entrega não conta.
	limiarArrasto      = unit.Dp(8)
	folgaCliqueArrasto = 300 * time.Millisecond
	// limiarFora: quanto além da tira (acima ou abaixo) o ponteiro tem de
	// ir para o soltar destacar. Folgado de propósito: reordenar com a mão
	// escorregando um pouco para baixo não pode virar janela nova.
	limiarFora = unit.Dp(56)
)

func newTabBar(tabs []Tab) *tabBar {
	return &tabBar{
		tagRolagem: new(int),
		tabs:       tabs,
		selectBtn:  make([]widget.Clickable, len(tabs)),
		closeBtn:   make([]widget.Clickable, len(tabs)),
	}
}

// append adiciona uma aba no fim e já foca nela (é o que se espera ao
// clicar num card do painel).
// appendFundo adiciona a aba SEM focar nela (botão do meio no card).
func (b *tabBar) appendFundo(t Tab, chave string) {
	idx := b.idx
	b.appendCom(t, chave)
	b.idx = idx
}

// appendCom adiciona a aba com uma chave de identidade própria.
func (b *tabBar) appendCom(t Tab, chave string) {
	b.append(t)
	if b.chaves == nil {
		b.chaves = map[Tab]string{}
	}
	b.chaves[t] = chave
}

// chave devolve a identidade da aba (cai no rótulo quando não há uma).
func (b *tabBar) chave(t Tab) string {
	if c, ok := b.chaves[t]; ok {
		return c
	}
	return t.Title()
}

func (b *tabBar) append(t Tab) {
	b.tabs = append(b.tabs, t)
	b.selectBtn = append(b.selectBtn, widget.Clickable{})
	b.closeBtn = append(b.closeBtn, widget.Clickable{})
	b.idx = len(b.tabs) - 1
}

// prependPinned insere t no início (índice 0) e seleciona-o — usado só
// para a aba Painel, na montagem inicial.
func (b *tabBar) prependPinned(t Tab) {
	b.tabs = append([]Tab{t}, b.tabs...)
	b.selectBtn = append([]widget.Clickable{{}}, b.selectBtn...)
	b.closeBtn = append([]widget.Clickable{{}}, b.closeBtn...)
	b.idx = 0
}

func (b *tabBar) active() Tab {
	if b.idx < 0 || b.idx >= len(b.tabs) {
		return nil
	}
	return b.tabs[b.idx]
}

func (b *tabBar) selectIndex(i int) {
	if i >= 0 && i < len(b.tabs) {
		b.idx = i
	}
}

// closeActive fecha a aba selecionada agora (Ctrl+W) — sem efeito na aba
// fixa (Painel).
func (b *tabBar) closeActive() { b.fechar(b.idx) }

func (b *tabBar) fechar(i int) {
	if i < 0 || i >= len(b.tabs) || b.tabs[i].Pinned() {
		return
	}
	b.tabs[i].Close()
	delete(b.chaves, b.tabs[i])
	b.tabs = append(b.tabs[:i], b.tabs[i+1:]...)
	b.selectBtn = append(b.selectBtn[:i], b.selectBtn[i+1:]...)
	b.closeBtn = append(b.closeBtn[:i], b.closeBtn[i+1:]...)
	if b.idx >= len(b.tabs) {
		b.idx = len(b.tabs) - 1
	}
}

// retirar tira a aba da tira SEM fechá-la, devolvendo-a com a chave de
// identidade. É o que separa "destacar" de "fechar": fechar chama
// t.Close(), que derruba a sessão e mata o processo-filho; destacar só
// muda quem desenha a aba, e a sessão nem percebe.
//
// A aba fixa (Painel) não sai — ela não tem sessão para destacar, e tirá-la
// deixaria a tira no estado "zero abas" que ela existe para impedir.
func (b *tabBar) retirar(i int) (Tab, string, bool) {
	if i < 0 || i >= len(b.tabs) || b.tabs[i].Pinned() {
		return nil, "", false
	}
	t := b.tabs[i]
	chave := b.chave(t)
	delete(b.chaves, t)
	b.tabs = append(b.tabs[:i], b.tabs[i+1:]...)
	b.selectBtn = append(b.selectBtn[:i], b.selectBtn[i+1:]...)
	b.closeBtn = append(b.closeBtn[:i], b.closeBtn[i+1:]...)
	if b.idx >= len(b.tabs) {
		b.idx = len(b.tabs) - 1
	}
	return t, chave, true
}

// indiceDe acha a aba na tira. -1 quando ela não está lá (destacada, por
// exemplo).
func (b *tabBar) indiceDe(t Tab) int {
	for i := range b.tabs {
		if b.tabs[i] == t {
			return i
		}
	}
	return -1
}

func (b *tabBar) update(gtx layout.Context) {
	// Aba arrastada: o soltar chega aos Clickables como clique. O da aba
	// (escolher) e, pior, o do X (fechar) não podem valer — o X fecharia a
	// aba que se acabou de pôr no lugar.
	arrastou := b.reordenando || time.Since(b.fimReordenar) < folgaCliqueArrasto
	for i := range b.tabs {
		if b.selectBtn[i].Clicked(gtx) && !arrastou {
			b.idx = i
		}
	}
	for i := range b.tabs {
		if !b.tabs[i].Pinned() && b.closeBtn[i].Clicked(gtx) && !arrastou {
			b.fechar(i)
			break // as fatias mudaram de tamanho; o resto espera o próximo frame
		}
	}
}

// arrastar leva a aba segura até (x, y) da tira: liga o modo de reordenar
// depois do limiar e troca a aba de lugar com a vizinha a cada meio de aba
// que o cursor cruza. A aba fixa (Painel) não sai do começo e ninguém
// passa à frente dela. Longe da tira (limiarFora), marca fora: soltar ali
// destaca a aba.
func (b *tabBar) arrastar(x, y, limiar, foraLimiar float32) {
	if !b.segurando || b.arrasto <= 0 || b.arrasto >= len(b.tabs) || len(b.largurasAba) != len(b.tabs) {
		return
	}
	if !b.reordenando {
		dx, dy := x-b.pressX, y-b.pressY
		if dx > -limiar && dx < limiar && dy > -limiar && dy < limiar {
			return
		}
		b.reordenando = true
		b.idx = b.arrasto // como no navegador: a aba levada é a que fica à vista
	}
	// Entra em "fora" longe da tira e só sai bem perto dela de novo: na
	// borda, um tremor da mão não fica acendendo e apagando o fantasma.
	// Voltar para a tira sem soltar desiste do destacar — a aba volta ao
	// lugar dela e o arrasto segue reordenando.
	if b.aoSoltarFora != nil {
		alt := float32(b.alturaTira)
		switch {
		case !b.fora && (y > alt+foraLimiar || y < -foraLimiar):
			b.fora = true
		case b.fora && y < alt+foraLimiar/2 && y > -foraLimiar/2:
			b.fora = false
		}
	}
	if b.fora {
		return
	}
	for {
		i := b.arrasto
		ini := 0
		for _, w := range b.largurasAba[:i] {
			ini += w
		}
		if i+1 < len(b.tabs) {
			meio := ini + b.largurasAba[i] + b.largurasAba[i+1]/2
			if x > float32(meio) {
				b.trocar(i, i+1)
				continue
			}
		}
		if i-1 >= 0 && !b.tabs[i-1].Pinned() {
			meio := ini - b.largurasAba[i-1] + b.largurasAba[i-1]/2
			if x < float32(meio) {
				b.trocar(i, i-1)
				continue
			}
		}
		return
	}
}

// trocar põe a aba levada (i) no lugar de j. Só as abas e as larguras
// trocam; os Clickables ficam com a posição (ver o campo segurando).
func (b *tabBar) trocar(i, j int) {
	b.tabs[i], b.tabs[j] = b.tabs[j], b.tabs[i]
	b.largurasAba[i], b.largurasAba[j] = b.largurasAba[j], b.largurasAba[i]
	switch b.idx {
	case i:
		b.idx = j
	case j:
		b.idx = i
	}
	b.arrasto = j
}

// soltar encerra o arrasto. Solto longe da tira (fora), a aba é destacada;
// cancelado (o sistema tirou o ponteiro), nunca.
func (b *tabBar) soltar(cancelado bool) {
	if b.reordenando {
		b.fimReordenar = time.Now()
	}
	destacar := b.fora && b.reordenando && !cancelado
	i := b.arrasto
	b.segurando, b.reordenando, b.fora = false, false, false
	if destacar && i > 0 && i < len(b.tabs) && b.aoSoltarFora != nil {
		b.aoSoltarFora(b.tabs[i])
	}
}

// layout desenha a tira de abas na altura toda do topo, com as abas
// encostadas embaixo: a ativa, pintada com a folha, cobre o fio da base do
// topo e desce até a folha (formaAbaAtiva). largurasAba guarda a largura
// de cada uma, com o espaço depois dela, para o clique do meio achar a aba.
// colada: a lateral está aberta e a primeira aba é a ativa — ela começa
// exatamente na borda da folha e desce reta (ver formaAbaAtiva).
func (b *tabBar) layout(gtx layout.Context, th *material.Theme, colada bool) layout.Dimensions {
	b.update(gtx)
	b.rolagem(gtx)

	h := gtx.Constraints.Max.Y
	gtx.Constraints.Min.Y = h
	b.alturaTira = h

	if len(b.largurasAba) != len(b.tabs) {
		b.largurasAba = make([]int, len(b.tabs))
	}
	// Largura de cada aba de sessão: TODAS iguais, 200dp, e menos quando
	// não cabem (mínimo 110dp) — o título encolhe com reticências em vez
	// de as últimas abas sumirem cortadas, inalcançáveis, e a tira não
	// fica serrilhada com um nome curto ao lado de um comprido. O Painel
	// fica do tamanho do conteúdo dele.
	maxAba := gtx.Dp(200)
	if n := len(b.tabs); n > 0 {
		cabe := (gtx.Constraints.Max.X - n*gtx.Dp(abaEspaco)) / n
		maxAba = min(maxAba, max(cabe, gtx.Dp(110)))
	}
	children := make([]layout.FlexChild, 0, len(b.tabs)+1)
	for i := range b.tabs {
		i := i
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			var fechar *widget.Clickable
			largura := 0
			if !b.tabs[i].Pinned() {
				fechar = &b.closeBtn[i]
				largura = maxAba
			}
			// o X só na aba ativa e na que está sob o mouse: nas outras é
			// ruído repetido; o espaço dele fica reservado, para a aba não
			// mudar de largura nem o título pular ao passar o mouse
			xVisivel := i == b.idx || b.selectBtn[i].Hovered() || b.closeBtn[i].Hovered()
			if b.fora && i == b.arrasto {
				defer paint.PushOpacity(gtx.Ops, 0.3).Pop()
			}
			d := layoutAba(gtx, th, b.tabs[i], i == b.idx, colada && i == 0, &b.selectBtn[i], fechar, largura, xVisivel)
			d.Size.X += gtx.Dp(abaEspaco)
			b.largurasAba[i] = d.Size.X
			return d
		}))
	}
	dims := layout.Flex{Axis: layout.Horizontal, Alignment: layout.End}.Layout(gtx, children...)
	b.divisores(gtx, h)

	// Rolagem do mouse, clique do meio e arrastar para reordenar: o alvo
	// cobre a tira toda, mas deixa o evento passar (PassOp) para as abas e
	// para o arrastar da janela por baixo.
	pass := pointer.PassOp{}.Push(gtx.Ops)
	area := clip.Rect{Max: image.Pt(gtx.Constraints.Max.X, h)}.Push(gtx.Ops)
	if b.reordenando {
		pointer.CursorGrabbing.Add(gtx.Ops)
	}
	event.Op(gtx.Ops, b.tagRolagem)
	area.Pop()
	pass.Pop()
	return dims
}

// divisores: um fio vertical entre duas abas em repouso, para as
// inativas não flutuarem soltas na moldura. Some ao lado da ativa (que já
// tem contorno) e da que está sob o mouse (que já tem véu).
func (b *tabBar) divisores(gtx layout.Context, h int) {
	if len(b.largurasAba) != len(b.tabs) {
		return
	}
	alt := gtx.Dp(abaAltura) + 1
	fio := gtx.Dp(14)
	y0 := h - alt + (alt-fio)/2
	meioEspaco := gtx.Dp(abaEspaco) / 2
	quieta := func(i int) bool {
		return i != b.idx && !b.selectBtn[i].Hovered() && !(b.fora && i == b.arrasto)
	}
	x := 0
	for i := 0; i+1 < len(b.tabs); i++ {
		x += b.largurasAba[i]
		if !quieta(i) || !quieta(i+1) {
			continue
		}
		xx := x - meioEspaco
		paint.FillShape(gtx.Ops, comAlfa(tema.TopoSec, 0.35),
			clip.Rect{Min: image.Pt(xx, y0), Max: image.Pt(xx+max(1, gtx.Dp(1)), y0+fio)}.Op())
	}
}

// corEstadoAba: o ponto de estado no selo das abas de sessão — verde
// ativa, âmbar esperando (conectando, reconectando), vermelho caiu. Dá
// para ver qual sessão caiu sem abrir uma por uma.
func corEstadoAba(t Tab) (color.NRGBA, bool) {
	a, ok := t.(abaSessao)
	if !ok {
		return color.NRGBA{}, false
	}
	switch a.EstadoSessao().Tipo {
	case "ok":
		return tema.Verde, true
	case "atencao":
		if !tema.Escuro {
			// o AtencaoFg do claro é o âmbar escuro de TEXTO (contraste
			// sobre fundo claro); num ponto de 6dp ele lia como marrom
			return hex(0xf0a020), true
		}
		return tema.AtencaoFg, true
	case "erro":
		return tema.ErroFg, true
	}
	return color.NRGBA{}, false
}

// layoutAba desenha uma aba: o selo do tipo (ícone na cor do protocolo,
// com o ponto de estado da sessão), o título e o X. A ativa é pintada com
// a folha, ganha as curvas da base e um fio de acento no alto; a que está
// sob o mouse, um véu discreto com os cantos de cima redondos. O fundo
// fica FORA do Clickable: ele recorta a pintura no tamanho da aba, e as
// curvas moram justamente fora dela.
//
// largura > 0: a aba tem exatamente essa largura, com o título ocupando o
// que sobra e o X encostado no fim; 0: do tamanho do conteúdo (o Painel).
// xVisivel: o X aparece; senão o espaço dele fica reservado, vazio.
func layoutAba(gtx layout.Context, th *material.Theme, t Tab, ativa, colada bool,
	sel *widget.Clickable, fechar *widget.Clickable, largura int, xVisivel bool) layout.Dimensions {

	alt := gtx.Dp(abaAltura) + 1 // +1: cobre o fio da base do topo
	gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = alt, alt
	gtx.Constraints.Min.X = 0
	if largura > 0 {
		largura = min(largura, gtx.Constraints.Max.X)
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = largura, largura
	}
	fundoSelo := tema.Moldura
	if ativa {
		fundoSelo = tema.Pagina
	}

	conteudo := op.Record(gtx.Ops)
	d := sel.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		pointer.CursorPointer.Add(gtx.Ops)
		cor := tema.TopoSec
		f := fonteSansMedia
		if ativa {
			cor = tema.Texto
			f = fonteSans
			f.Weight = font.SemiBold
		} else if sel.Hovered() {
			cor = tema.TopoTxt
		}
		dir := unit.Dp(12)
		if fechar != nil {
			dir = 5
		}
		// W: alinha à esquerda e CENTRALIZA na altura da aba. O Flex passa
		// o mínimo de altura adiante, e o rótulo, recebendo a altura toda,
		// desenhava o texto colado no alto.
		return centroV(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 11, Right: dir}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				titulo := func(gtx layout.Context) layout.Dimensions {
					return txt(th, f, unit.Sp(12), t.Title(), cor).Layout(gtx)
				}
				filhoTitulo := layout.Rigid(titulo)
				if largura > 0 {
					filhoTitulo = layout.Flexed(1, titulo)
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						ic, corIc, _ := t.Selo()
						if ic == nil {
							return layout.Dimensions{}
						}
						lado := gtx.Dp(16)
						icone(gtx, ic, corIc, 16)
						if c, ok := corEstadoAba(t); ok {
							// o ponto no canto de baixo do selo, com um anel na
							// cor do que está atrás, para soltar do ícone
							r, anel := gtx.Dp(3), gtx.Dp(1.5)
							ct := image.Pt(lado-r+gtx.Dp(1), lado-r+gtx.Dp(1))
							paint.FillShape(gtx.Ops, fundoSelo, clip.Ellipse{Min: ct.Sub(image.Pt(r+anel, r+anel)), Max: ct.Add(image.Pt(r+anel, r+anel))}.Op(gtx.Ops))
							paint.FillShape(gtx.Ops, c, clip.Ellipse{Min: ct.Sub(image.Pt(r, r)), Max: ct.Add(image.Pt(r, r))}.Op(gtx.Ops))
						}
						return layout.Dimensions{Size: image.Pt(lado, lado)}
					}),
					layout.Rigid(layout.Spacer{Width: 8}.Layout),
					filhoTitulo,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if fechar == nil {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							lado := gtx.Dp(20)
							if !xVisivel {
								return layout.Dimensions{Size: image.Pt(lado, lado)}
							}
							return fechar.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								gtx.Constraints.Min = image.Pt(lado, lado)
								gtx.Constraints.Max = gtx.Constraints.Min
								pointer.CursorPointer.Add(gtx.Ops)
								c := tema.TopoSec // na moldura; o Fraco ali fica abaixo de 3:1
								if ativa {
									c = tema.Fraco // na folha
								}
								if fechar.Hovered() {
									// fechar ganha vermelho SÓ no hover (ver
									// ui-pesos-botoes): aviso leve de "isto vai sumir".
									c = tema.ErroFg
									superficie(gtx, gtx.Constraints.Min, comAlfa(tema.ErroFg, 0.12), transparente, 6)
								}
								return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									return icone(gtx, iconeFechar, c, 14)
								})
							})
						})
					}),
				)
			})
		})
	})
	desenho := conteudo.Stop()

	switch {
	case ativa:
		forma := clip.Outline{Path: formaAbaAtiva(gtx, d.Size, colada)}.Op().Push(gtx.Ops)
		pintarFolha(gtx)
		forma.Pop()
		paint.FillShape(gtx.Ops, tema.Contorno,
			clip.Stroke{Path: contornoAbaAtiva(gtx, d.Size, colada), Width: 1}.Op())
		// fio de acento no alto da ativa, entre as curvas dos cantos: é o
		// que diz "esta" de longe, sem pesar como uma aba pintada inteira
		r := gtx.Dp(abaRaio) + gtx.Dp(10)
		fio := image.Rect(r, 0, d.Size.X-r, gtx.Dp(2))
		if colada {
			fio.Min.X = gtx.Dp(14)
		}
		paint.FillShape(gtx.Ops, tema.AzulCheio, clip.UniformRRect(fio, gtx.Dp(1)).Op(gtx.Ops))
	case sel.Hovered():
		r := gtx.Dp(abaRaio)
		rr := clip.RRect{Rect: image.Rectangle{Max: image.Pt(d.Size.X, d.Size.Y-1)}, NW: r, NE: r}
		paint.FillShape(gtx.Ops, tinta(tema.TopoTxt, 0.06), rr.Op(gtx.Ops))
	}
	desenho.Add(gtx.Ops)
	return d
}

// rolagem troca de aba com a rodinha do mouse sobre a tira.
//
// O cuidado aqui é com mouse de alta resolução: ele não manda "um dente",
// manda uma chuva de deltas fracionários. Somando tudo e só trocando de
// aba a cada passoRolagem pixels, uma volta da rodinha anda algumas abas,
// e não a tira inteira.
func (b *tabBar) rolagem(gtx layout.Context) {
	for {
		ev, ok := gtx.Source.Event(pointer.Filter{
			Target:  b.tagRolagem,
			Kinds:   pointer.Scroll | pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel,
			ScrollY: pointer.ScrollRange{Min: -1000, Max: 1000},
		})
		if !ok {
			break
		}
		pe, isP := ev.(pointer.Event)
		if !isP {
			continue
		}
		// clique do MEIO na tira fecha a aba sob o cursor — mesmo gesto do
		// navegador, e o que o app original faz.
		if pe.Kind == pointer.Press && pe.Buttons.Contain(pointer.ButtonTertiary) {
			if i := b.abaEm(pe.Position.X); i >= 0 && !b.segurando {
				b.fechar(i)
			}
			continue
		}
		switch pe.Kind {
		case pointer.Press:
			if b.abaEm(pe.Position.X) < 0 && pe.Buttons.Contain(pointer.ButtonPrimary) && b.aoClicarVazio != nil {
				b.aoClicarVazio()
			}
			if i := b.abaEm(pe.Position.X); i >= 0 && pe.Buttons.Contain(pointer.ButtonPrimary) && !b.tabs[i].Pinned() {
				b.segurando, b.reordenando, b.fora = true, false, false
				b.arrasto, b.pressX, b.pressY = i, pe.Position.X, pe.Position.Y
			}
			continue
		case pointer.Drag:
			b.arrastar(pe.Position.X, pe.Position.Y,
				float32(gtx.Dp(limiarArrasto)), float32(gtx.Dp(limiarFora)))
			continue
		case pointer.Release:
			b.soltar(false)
			continue
		case pointer.Cancel:
			b.soltar(true)
			continue
		}
		b.acumulado += pe.Scroll.Y
		if b.acumulado > -passoRolagem && b.acumulado < passoRolagem {
			continue
		}
		// dentro do intervalo, a enxurrada é o MESMO gesto: só descarta
		// o acumulado e espera o próximo.
		if time.Since(b.ultimaRolagem) < intervaloRolagem {
			b.acumulado = 0
			continue
		}
		passo := 1
		if b.acumulado < 0 {
			passo = -1
		}
		b.acumulado = 0
		b.ultimaRolagem = time.Now()
		b.selectIndex(b.idx + passo)
	}
}

// abaEm diz qual aba está sob a coordenada X da tira. As larguras são
// guardadas durante o desenho: a tira é um Flex, e sem isso não há como
// saber onde cada aba começa.
func (b *tabBar) abaEm(x float32) int {
	acc := 0
	for i, w := range b.largurasAba {
		if int(x) >= acc && int(x) < acc+w {
			return i
		}
		acc += w
	}
	return -1
}

// layoutFantasma é o aviso de que soltar a aba ali a destaca: uma janela
// fantasma que segue o ponteiro enquanto ele está longe da tira (fora),
// com o selo e o nome da aba e o que vai acontecer. Some ao voltar para a
// tira, e o arrasto volta a ser reordenar — é o que separa os dois gestos
// à vista, antes de soltar. Desenhada por cima de tudo, no fim do quadro
// da janela principal; pos é o ponteiro na janela (rastrearPonteiroGlobal).
func (b *tabBar) layoutFantasma(gtx layout.Context, th *material.Theme, pos image.Point) {
	if !b.fora || !b.reordenando || b.arrasto <= 0 || b.arrasto >= len(b.tabs) {
		return
	}
	t := b.tabs[b.arrasto]
	tela := gtx.Constraints.Max
	// a mão segurando, na janela inteira, enquanto o fantasma está à vista
	area := clip.Rect{Max: tela}.Push(gtx.Ops)
	pointer.CursorGrabbing.Add(gtx.Ops)
	area.Pop()

	w, h := gtx.Dp(280), gtx.Dp(156)
	x, y := pos.X+gtx.Dp(18), pos.Y+gtx.Dp(18)
	if x+w > tela.X {
		x = pos.X - w - gtx.Dp(18)
	}
	if y+h > tela.Y {
		y = pos.Y - h - gtx.Dp(18)
	}
	x, y = max(x, 0), max(y, 0)
	defer op.Offset(image.Pt(x, y)).Push(gtx.Ops).Pop()
	tam := image.Pt(w, h)
	const raio = 12
	sombra(gtx, tam, raio)
	superficie(gtx, tam, tema.Cartao, comAlfa(tema.AzulCheio, 0.7), raio)

	gtx.Constraints = layout.Exact(tam)
	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		// a "barra de título" da janela que vai nascer
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			alt := gtx.Dp(34)
			gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = alt, alt
			r := gtx.Dp(raio)
			barra := clip.RRect{Rect: image.Rectangle{Max: image.Pt(w, alt)}, NW: r, NE: r}
			paint.FillShape(gtx.Ops, tinta(tema.AzulCheio, 0.10), barra.Op(gtx.Ops))
			return layout.Inset{Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return centroV(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							ic, cor, _ := t.Selo()
							if ic == nil {
								return layout.Dimensions{}
							}
							return icone(gtx, ic, cor, 16)
						}),
						layout.Rigid(layout.Spacer{Width: 8}.Layout),
						layout.Flexed(1, rotuloLinha(th, fonteSansMedia, unit.Sp(13), t.Title(), tema.Texto)),
					)
				})
			})
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return icone(gtx, icons.ActionOpenInNew, tema.Azul, 26)
					}),
					layout.Rigid(layout.Spacer{Height: 8}.Layout),
					layout.Rigid(rotulo(th, fonteSansMedia, unit.Sp(13), "Solte para abrir em janela", tema.Texto)),
					layout.Rigid(layout.Spacer{Height: 2}.Layout),
					layout.Rigid(rotulo(th, fonteSans, unit.Sp(11.5), "volte à barra de abas para desistir", tema.Sec)),
				)
			})
		}),
	)
}
