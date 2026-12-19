package vt10x

import (
	"bytes"
	"strings"
	"testing"
)

// Testes do patch acessos (ver PATCH.md): cada caso aqui é uma sequência
// que um programa de tela cheia manda de verdade e que, sem o patch,
// deixava a tela fora do lugar.

func novoTeste(cols, rows int) (*State, *bytes.Buffer) {
	var resp bytes.Buffer
	term := newTerminal(TerminalInfo{w: &resp, cols: cols, rows: rows})
	return term.State, &resp
}

func escrever(t *State, s string) {
	for _, c := range s {
		t.put(c)
	}
}

func linha(t *State, y int) string {
	var sb strings.Builder
	for x := 0; x < t.cols; x++ {
		sb.WriteRune(t.lines[y][x].Char)
	}
	return strings.TrimRight(sb.String(), " ")
}

func TestREPRepeteUltimoCaractere(t *testing.T) {
	st, _ := novoTeste(20, 3)
	escrever(st, "a\x1b[4bX")
	if got := linha(st, 0); got != "aaaaaX" {
		t.Fatalf("REP: %q", got)
	}
	// com desenho de linha ativo, repete o caractere já traduzido
	escrever(st, "\r\x1b[K\x1b(0q\x1b[2b\x1b(B|")
	if got := linha(st, 0); got != "───|" {
		t.Fatalf("REP com gfx: %q", got)
	}
}

func TestModoInsercaoEmpurraLinha(t *testing.T) {
	st, _ := novoTeste(10, 2)
	escrever(st, "abcd\x1b[1;2H\x1b[4hXY\x1b[4l")
	if got := linha(st, 0); got != "aXYbcd" {
		t.Fatalf("IRM: %q", got)
	}
}

func TestSOSIEscolhemG1(t *testing.T) {
	st, _ := novoTeste(10, 2)
	escrever(st, "\x1b)0q\x0eq\x0fq")
	if got := linha(st, 0); got != "q─q" {
		t.Fatalf("SO/SI: %q", got)
	}
	// DECSC/DECRC devolvem o conjunto junto com o cursor
	escrever(st, "\x1b7\x0e\x1b8q")
	if got := linha(st, 0); got != "q─qq" {
		t.Fatalf("DECRC não restaurou G0: %q", got)
	}
}

func TestPrefixoMaiorNaoViraSGR(t *testing.T) {
	st, _ := novoTeste(10, 2)
	escrever(st, "\x1b[31m\x1b[>4;2ma")
	if st.lines[0][0].FG != Color(1) {
		t.Fatalf("CSI >4;2m zerou a cor: FG=%v", st.lines[0][0].FG)
	}
}

func TestDARespondido(t *testing.T) {
	st, resp := novoTeste(10, 2)
	escrever(st, "\x1b[c\x1b[>c")
	if got := resp.String(); got != "\x1b[?62;22c\x1b[>0;0;0c" {
		t.Fatalf("DA: %q", got)
	}
}

func TestRISLimpaTelaInteira(t *testing.T) {
	st, _ := novoTeste(40, 4)
	escrever(st, strings.Repeat("x", 40)+"\x1bc")
	if got := linha(st, 0); got != "" {
		t.Fatalf("RIS deixou sobra: %q", got)
	}
}

func TestTabulacaoDepoisDeAlargar(t *testing.T) {
	st, _ := novoTeste(20, 2)
	st.resize(40, 2)
	escrever(st, "\x1b[1;30H\tx")
	if st.lines[0][32].Char != 'x' {
		t.Fatalf("tab depois de alargar não parou na coluna 32: %q", linha(st, 0))
	}
}

func TestED1LimpaLinhaZero(t *testing.T) {
	st, _ := novoTeste(10, 3)
	escrever(st, "aaaa\r\nbbbb\x1b[1J")
	if got := linha(st, 0); got != "" {
		t.Fatalf("ED 1 deixou a linha 0: %q", got)
	}
}

func TestLargoOcupaDuasColunas(t *testing.T) {
	st, _ := novoTeste(6, 2)
	escrever(st, "a日b")
	if st.lines[0][1].Char != '日' || st.lines[0][1].Mode&attrWide == 0 ||
		st.lines[0][2].Mode&attrWideDummy == 0 || st.lines[0][3].Char != 'b' {
		t.Fatalf("largo: %q", linha(st, 0))
	}
	// não cabe na última coluna: quebra antes
	escrever(st, "\x1b[1;6H日")
	if st.lines[1][0].Char != '日' {
		t.Fatalf("largo na borda não quebrou: %q / %q", linha(st, 0), linha(st, 1))
	}
}

func TestReversoEmAreaLimpa(t *testing.T) {
	st, _ := novoTeste(6, 1)
	escrever(st, "\x1b[7m\x1b[K")
	g := st.lines[0][0]
	if g.FG != DefaultBG || g.BG != DefaultFG {
		t.Fatalf("clear em reverso não trocou as cores: FG=%v BG=%v", g.FG, g.BG)
	}
}

func TestDECSCUSR(t *testing.T) {
	st, _ := novoTeste(6, 1)
	escrever(st, "\x1b[5 q")
	if st.CursorStyle() != CursorBar {
		t.Fatalf("estilo: %d", st.CursorStyle())
	}
	escrever(st, "\x1b[2 q")
	if st.CursorStyle() != CursorBlock {
		t.Fatalf("bloco: %d", st.CursorStyle())
	}
	escrever(st, "\x1b[0 q")
	if st.CursorStyle() != CursorDefault {
		t.Fatalf("estilo padrão: %d", st.CursorStyle())
	}
}

// O nano (ncurses) salva o cursor DENTRO da tela alternativa a cada
// rolagem: DECSC, troca a região de rolagem, DECRC. A sequência abaixo é
// a de uma captura real do nano 9 em 100x30. Com uma posição salva só,
// sair do editor levava o cursor para a linha 26 e o prompt reaparecia
// depois de 23 linhas vazias.
func TestSairDoEditorVoltaOndeEstava(t *testing.T) {
	st, _ := novoTeste(100, 30)
	escrever(st, "linha antiga\r\n$ nano texto.txt\r\n")
	antes := st.cur
	escrever(st, "\x1b[?1049h\x1b[1;30r\x1b[2J\x1b[1;1Htopo do nano")
	escrever(st, "\x1b[27;1H\x1b7\x1b[2;28r\x1b8\x1b[28d\n\x1b[1;30r")
	escrever(st, "\x1b[30;1H\x1b[?1049l\r")
	if st.mode&ModeAltScreen != 0 {
		t.Fatal("ficou na tela alternativa")
	}
	if st.cur.Y != antes.Y || st.cur.X != 0 {
		t.Fatalf("cursor em (%d,%d), esperado (0,%d)", st.cur.X, st.cur.Y, antes.Y)
	}
	if got := linha(st, 1); got != "$ nano texto.txt" {
		t.Fatalf("tela principal perdida: %q", got)
	}
	// DECSC/DECRC na própria tela principal continuam valendo
	escrever(st, "\x1b[5;7H\x1b7\x1b[1;1H\x1b8")
	if st.cur.Y != 4 || st.cur.X != 6 {
		t.Fatalf("DECRC na principal: (%d,%d)", st.cur.X, st.cur.Y)
	}
}

// Um ?1049l recebido na tela principal (programa que manda o rmcup duas
// vezes, ou sem ter mandado o smcup) não pode levar PARA a alternativa —
// a tela sumia e o que viesse depois ia para um buffer escondido.
func TestRmcupNaTelaPrincipalNaoTroca(t *testing.T) {
	st, _ := novoTeste(20, 4)
	escrever(st, "abc\r\n")
	escrever(st, "\x1b[?1049l")
	if st.mode&ModeAltScreen != 0 {
		t.Fatal("?1049l na principal trocou de tela")
	}
	if got := linha(st, 0); got != "abc" {
		t.Fatalf("conteúdo: %q", got)
	}
	// e o par de 47 (sem cursor) também só troca quando muda de estado
	escrever(st, "\x1b[?47h\x1b[?47h")
	if st.mode&ModeAltScreen == 0 {
		t.Fatal("?47h não foi para a alternativa")
	}
	escrever(st, "\x1b[?47l\x1b[?47l")
	if st.mode&ModeAltScreen != 0 || linha(st, 0) != "abc" {
		t.Fatalf("?47l duas vezes: alt=%v %q", st.mode&ModeAltScreen != 0, linha(st, 0))
	}
}
