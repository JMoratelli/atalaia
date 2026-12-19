package main

import (
	"image"
	"image/color"
	"math"

	"gioui.org/layout"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

// VIDRO FOSCO
//
// O Gio não tem blur. Translucidez sem blur deixa o fundo ATRAVESSAR o
// cartão com forma e tudo — a faixa diagonal cortando o card, a palavra
// "REMOTO" do canto aparecendo atrás do nome da máquina —, e por isso o
// card tinha de ser quase opaco (Vidro2 0,78) para continuar legível.
//
// O fundo da folha, porém, não depende do conteúdo: é função só do
// tamanho da janela, do tema e da escala (a Pagina com a luz no canto, ver
// renderFosco). Então dá para refazê-lo na CPU, uma vez, em baixa
// resolução, desfocar, e pintar essa imagem atrás de cada cartão. O que o
// patch do fork (paint.ImageOp.Tela) acrescenta é a âncora: a imagem fica
// presa à JANELA e não ao cartão, então cada cartão mostra exatamente o
// pedaço do fundo que está atrás dele — com rolagem, com hover, sem o
// cartão saber onde está na tela. Desde a 2.9 a mesma imagem é o fundo da
// própria folha (fundoFolha) e da aba ativa, que se funde a ela.
//
// Vale só para superfícies que ficam DIRETO sobre o fundo da janela
// (cards do Painel). Diálogo e menu ficam por cima de outros cartões,
// que esta imagem não tem — neles o vidro mostraria o fundo "por trás"
// dos cards, como raio X.

const (
	// foscoEscala: cada texel cobre foscoEscala×foscoEscala pixels da
	// janela. Era 1/8 (33 mil texels numa janela 1920×1080), e o degradê
	// do brilho saía em DEGRAUS: numa linha de 1600 pixels só ~14 tons, faixas
	// de mais de 100 pixels — as "quebras" do fundo (2026-12-19). Em 1/3,
	// com o pontilhado ordenado na conversão para 8 bits (pontilhar), o
	// degradê fica liso, e a imagem ainda sai em poucos milissegundos.
	foscoEscala = 3
	// foscoSigma é o raio do desfoque, em pixels da janela.
	foscoSigma = 22
)

var fosco struct {
	tam    image.Point
	escuro bool
	pxDp   float32
	topo   int
	img    paint.ImageOp
	ok     bool
}

// atualizarFosco refaz a imagem desfocada quando o fundo muda. Chamada
// por fundoJanela, então só a janela principal tem fosco — e é só nela
// que há cards sobre o fundo.
func atualizarFosco(gtx layout.Context, size image.Point) {
	if size.X <= 0 || size.Y <= 0 {
		return
	}
	px := gtx.Metric.PxPerDp
	topo := gtx.Dp(topBarAltura)
	if fosco.ok && fosco.tam == size && fosco.escuro == tema.Escuro && fosco.pxDp == px && fosco.topo == topo {
		return
	}
	img := renderFosco(size, px, topo)
	fosco.img = paint.NewImageOp(img)
	fosco.img.Filter = paint.FilterLinear
	fosco.img.Tela = foscoEscala
	fosco.tam, fosco.escuro, fosco.pxDp, fosco.topo, fosco.ok = size, tema.Escuro, px, topo, true
}

// superficieVidro: o fundo dos cartões que ficam direto na folha (os da
// grade do Painel, o de boas-vindas, os painéis do SFTP e da execução em
// massa). Até 2026-12-19 era vidro fosco — o fundo da janela desfocado por
// baixo, a tinta por cima, um brilho descendo do topo e uma borda de luz
// clara em cima e apagada embaixo —, e lia como efeito artificial (pedido
// dele: "mais parecido com o ChamadoJá e a HexagonCall"). Hoje é SÓLIDO:
// a cor da tinta sem transparência e uma borda de 1px — a da tinta pedida
// ou, transparente, a CardBorda. O peso vem da sombra (sombra.go), que
// cada cartão desenha por fora.
//
// A imagem fosca da folha (fosco, renderFosco) continua: é o fundo da
// janela, não do cartão.
func superficieVidro(gtx layout.Context, size image.Point, tinta, borda color.NRGBA, raioDp unit.Dp) {
	if size.X <= 0 || size.Y <= 0 {
		return
	}
	tinta.A = 255
	if borda.A == 0 {
		borda = tema.CardBorda
	}
	superficie(gtx, size, tinta, borda, raioDp)
}

// superficieCartao: superfície do que flutua por cima da janela (diálogo,
// menu, dica, splash): sólida, Flutuante, com a borda de 1px — o peso vem
// da sombra de quem a chama (sombraElev).
func superficieCartao(gtx layout.Context, size image.Point, raioDp unit.Dp) {
	superficie(gtx, size, tema.Flutuante, tema.FlutuanteBorda, raioDp)
}

// ------------------------------------------------------------ CPU

// corLin é cor PRÉ-MULTIPLICADA em espaço linear — o mesmo espaço em que
// o Gio compõe. Refazer o fundo em sRGB daria um tom diferente do da
// janela, e o cartão viraria uma mancha de outra cor.
type corLin struct{ r, g, b, a float32 }

func paraLin(c color.NRGBA) corLin {
	a := float32(c.A) / 255
	return corLin{srgbLin(c.R) * a, srgbLin(c.G) * a, srgbLin(c.B) * a, a}
}

var tabSrgbLin = func() (t [256]float32) {
	for i := range t {
		c := float64(i) / 255
		if c <= 0.04045 {
			t[i] = float32(c / 12.92)
		} else {
			t[i] = float32(math.Pow((c+0.055)/1.055, 2.4))
		}
	}
	return
}()

func srgbLin(v uint8) float32 { return tabSrgbLin[v] }

// tabLinSrgb: a volta, por tabela — math.Pow por canal era metade do
// tempo de renderFosco. 16 mil degraus bastam: perto do preto, onde a
// curva do sRGB é mais íngreme, um degrau vale menos de um nível de 8 bits.
const degrausLin = 1 << 14

var tabLinSrgb, tabLinSrgbF = func() (t [degrausLin + 1]uint8, tf [degrausLin + 1]float32) {
	for i := range t {
		c := float64(i) / degrausLin
		if c < 0.0031308 {
			c *= 12.92
		} else {
			c = 1.055*math.Pow(c, 1/2.4) - 0.055
		}
		t[i] = uint8(math.Round(c * 255))
		tf[i] = float32(c * 255)
	}
	return
}()

// bayer4 é a matriz do pontilhado ordenado, já centrada em zero (de -0,47
// a +0,47 de um nível de 8 bits).
var bayer4 = func() (m [4][4]float32) {
	b := [4][4]float32{{0, 8, 2, 10}, {12, 4, 14, 6}, {3, 11, 1, 9}, {15, 7, 13, 5}}
	for y := range b {
		for x := range b[y] {
			m[y][x] = (b[y][x]+0.5)/16 - 0.5
		}
	}
	return
}()

// pontilhar converte um canal linear para 8 bits sRGB somando o limiar
// do pontilhado ordenado do texel (i, j): um degradê suave não vira
// faixas de um tom só, e o ruído é fino demais para se ver.
func pontilhar(c float32, i, j int) uint8 {
	if c <= 0 {
		return 0
	} else if c >= 1 {
		return 255
	}
	v := tabLinSrgbF[int(c*degrausLin+0.5)] + bayer4[j&3][i&3]
	if v <= 0 {
		return 0
	} else if v >= 255 {
		return 255
	}
	return uint8(v + 0.5)
}

func linSrgb(c float32) uint8 {
	if c <= 0 {
		return 0
	} else if c >= 1 {
		return 255
	}
	return tabLinSrgb[int(c*degrausLin+0.5)]
}

// sobre compõe s por cima de d (Porter-Duff "over", pré-multiplicado).
func sobre(d, s corLin) corLin {
	k := 1 - s.a
	return corLin{s.r + d.r*k, s.g + d.g*k, s.b + d.b*k, s.a + d.a*k}
}

func (c corLin) mul(k float32) corLin { return corLin{c.r * k, c.g * k, c.b * k, c.a * k} }

func misturar(a, b corLin, t float32) corLin {
	return corLin{a.r + (b.r-a.r)*t, a.g + (b.g-a.g)*t, a.b + (b.b-a.b)*t, a.a + (b.a-a.a)*t}
}

// renderFosco desenha, em 1/foscoEscala da resolução, a folha como ela
// fica na janela: a Pagina, a luz no canto superior direito (o
// .gt-page-glow da central do ChamadoJá: elipse de 900×520 presa ao canto
// de cima da folha, transparente a 72% do raio) e, no tema claro, o véu
// claro no meio (700×420, transparente a 75%). Tudo em pixels da janela,
// com a folha começando abaixo do topo (topo, em px). A luz é suave de
// propósito, então o desfoque quase não muda nada nela — ele fica porque a
// mesma imagem é o fundo dos cards de vidro.
func renderFosco(size image.Point, pxDp float32, topo int) *image.RGBA {
	const e = foscoEscala
	w, h := float32(size.X), float32(size.Y)
	lw, lh := size.X/e+2, size.Y/e+2

	base := paraLin(tema.Pagina)
	brilho := paraLin(tema.Brilho)
	veu := paraLin(tema.BrilhoVeu)
	t0 := float32(topo)
	type elipse struct {
		cx, cy, rx, ry, fim float32
		cor                 corLin
	}
	luzes := []elipse{
		{cx: w, cy: t0, rx: 900 * pxDp, ry: 520 * pxDp, fim: 0.72, cor: brilho},
	}
	if veu.a > 0 {
		luzes = append(luzes, elipse{cx: w * 0.45, cy: t0 + (h-t0)*0.45, rx: 700 * pxDp, ry: 420 * pxDp, fim: 0.75, cor: veu})
	}

	buf := make([]corLin, lw*lh)
	for j := range lh {
		for i := range lw {
			cx, cy := (float32(i)+0.5)*e, (float32(j)+0.5)*e
			c := base
			for _, l := range luzes {
				dx, dy := (cx-l.cx)/l.rx, (cy-l.cy)/l.ry
				d := float32(math.Sqrt(float64(dx*dx+dy*dy))) / l.fim
				if d < 1 {
					c = sobre(c, l.cor.mul(1-d))
				}
			}
			buf[j*lw+i] = c
		}
	}

	desfocar(buf, lw, lh, foscoSigma/float64(e))

	img := image.NewRGBA(image.Rect(0, 0, lw, lh))
	for j := range lh {
		for i := range lw {
			c := buf[j*lw+i]
			o := img.PixOffset(i, j)
			img.Pix[o+0] = pontilhar(c.r, i, j)
			img.Pix[o+1] = pontilhar(c.g, i, j)
			img.Pix[o+2] = pontilhar(c.b, i, j)
			img.Pix[o+3] = 255
		}
	}
	return img
}

// desfocar aplica um desfoque gaussiano aproximado por três passadas de
// média móvel em cada eixo (a soma de três caixas já é indistinguível de
// uma gaussiana a olho), com a borda replicada.
func desfocar(buf []corLin, w, h int, sigma float64) {
	if sigma <= 0 {
		return
	}
	tmp := make([]corLin, len(buf))
	for _, r := range raiosCaixa(sigma, 3) {
		caixa(buf, tmp, w, r, 1, w) // horizontal: linhas de w, vizinho ao lado
		caixa(tmp, buf, h, r, w, 1) // vertical: colunas de h, vizinho embaixo
	}
}

// caixa: média móvel de raio r ao longo de cada linha de comprimento m;
// passo é a distância entre vizinhos na linha, salto entre linhas.
func caixa(src, dst []corLin, m, r, passo, salto int) {
	linhas := len(src) / m
	inv := 1 / float32(2*r+1)
	for l := range linhas {
		ini := l * salto
		at := func(i int) corLin {
			if i < 0 {
				i = 0
			} else if i >= m {
				i = m - 1
			}
			return src[ini+i*passo]
		}
		var s corLin
		for i := -r; i <= r; i++ {
			c := at(i)
			s = corLin{s.r + c.r, s.g + c.g, s.b + c.b, s.a + c.a}
		}
		for i := range m {
			dst[ini+i*passo] = s.mul(inv)
			a, b := at(i+r+1), at(i-r)
			s = corLin{s.r + a.r - b.r, s.g + a.g - b.g, s.b + a.b - b.b, s.a + a.a - b.a}
		}
	}
}

// raiosCaixa: raios de n caixas cuja soma aproxima uma gaussiana de
// desvio sigma (receita de Kovesi).
func raiosCaixa(sigma float64, n int) []int {
	wIdeal := math.Sqrt(12*sigma*sigma/float64(n) + 1)
	wl := int(math.Floor(wIdeal))
	if wl%2 == 0 {
		wl--
	}
	wu := wl + 2
	mIdeal := (12*sigma*sigma - float64(n*wl*wl) - 4*float64(n*wl) - 3*float64(n)) / (-4*float64(wl) - 4)
	m := int(math.Round(mIdeal))
	r := make([]int, n)
	for i := range r {
		if i < m {
			r[i] = (wl - 1) / 2
		} else {
			r[i] = (wu - 1) / 2
		}
	}
	return r
}
