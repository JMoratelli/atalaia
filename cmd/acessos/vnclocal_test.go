//go:build (linux || windows) && !race

package main

// O caminho VNC inteiro (processo da sessão + libvncclient) contra um
// servidor RFB mínimo escrito aqui mesmo: versão 3.8, sem senha, quadros
// crus (encoding 0) no formato de pixel que o cliente pedir, com um
// quadrado que anda a cada pedido incremental. Não depende de nada
// instalado, então roda sempre, no go test e no CI. Não exercita os
// decodificadores comprimidos (Tight, ZRLE, UltraZip), que são onde moram
// as correções de segurança do libvncclient — esses só um servidor de
// verdade manda —, mas confere que a biblioteca, com os patches, conecta,
// negocia o formato e entrega a tela certa.

import (
	"bufio"
	"encoding/binary"
	"io"
	"net"
	"os"
	"sync"
	"testing"
	"time"

	"acessos-go/internal/telaproc"
)

const (
	vncW, vncH = 320, 200
	vncLado    = 20
)

// cor de fundo e do quadrado (R, G, B)
var vncFundo, vncQuadrado = [3]byte{0x10, 0x20, 0x40}, [3]byte{0xe0, 0x30, 0x20}

type formatoRFB struct {
	bpp                    uint8
	bigEndian              bool
	rShift, gShift, bShift uint8
}

func (f formatoRFB) pixel(c [3]byte) []byte {
	v := uint32(c[0])<<f.rShift | uint32(c[1])<<f.gShift | uint32(c[2])<<f.bShift
	b := make([]byte, 4)
	if f.bigEndian {
		binary.BigEndian.PutUint32(b, v)
	} else {
		binary.LittleEndian.PutUint32(b, v)
	}
	return b
}

// sessaoExterna: com ACESSOS_TESTE_SESSAO apontando um roteiro
// (scripts/sessao-flatpak.sh, scripts/sessao-wine.sh), os testes locais de
// RDP e VNC rodam o processo da sessão de um pacote já montado em vez do
// próprio binário de teste — é como se confere o FreeRDP e o libvncclient
// que vão DENTRO do Flatpak e do instalador do Windows.
func sessaoExterna(t *testing.T) bool {
	p := os.Getenv("ACESSOS_TESTE_SESSAO")
	if p == "" {
		return false
	}
	t.Cleanup(telaproc.TrocarExecutavelParaTeste(p))
	t.Logf("processo da sessão por %s", p)
	return true
}

func servidorVNCLocal(t *testing.T) telaproc.Ligacao {
	t.Helper()
	sessaoExterna(t)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	t.Cleanup(func() {
		l.Close()
		wg.Wait()
	})
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer c.Close()
				if err := atenderRFB(c); err != nil && err != io.EOF {
					t.Logf("servidor VNC de teste: %v", err)
				}
			}()
		}
	}()
	return telaproc.Ligacao{Host: "127.0.0.1", Porta: l.Addr().(*net.TCPAddr).Port}
}

func atenderRFB(c net.Conn) error {
	r := bufio.NewReader(c)
	be := binary.BigEndian
	ler := func(n int) ([]byte, error) {
		b := make([]byte, n)
		_, err := io.ReadFull(r, b)
		return b, err
	}
	if _, err := c.Write([]byte("RFB 003.008\n")); err != nil {
		return err
	}
	if _, err := ler(12); err != nil { // versão do cliente
		return err
	}
	c.Write([]byte{1, 1}) // um tipo de segurança: None
	if _, err := ler(1); err != nil {
		return err
	}
	c.Write([]byte{0, 0, 0, 0}) // SecurityResult OK
	// ClientInit
	if _, err := ler(1); err != nil {
		return err
	}
	f := formatoRFB{bpp: 32, rShift: 16, gShift: 8, bShift: 0}
	init := make([]byte, 24)
	be.PutUint16(init[0:], vncW)
	be.PutUint16(init[2:], vncH)
	copy(init[4:], []byte{32, 24, 0, 1, 0, 255, 0, 255, 0, 255, 16, 8, 0})
	nome := "teste"
	be.PutUint32(init[20:], uint32(len(nome)))
	c.Write(append(init, nome...))

	quadro := 0
	for {
		tipo, err := r.ReadByte()
		if err != nil {
			return err
		}
		switch tipo {
		case 0: // SetPixelFormat
			b, err := ler(19)
			if err != nil {
				return err
			}
			pf := b[3:]
			f = formatoRFB{bpp: pf[0], bigEndian: pf[2] != 0, rShift: pf[10], gShift: pf[11], bShift: pf[12]}
		case 2: // SetEncodings
			b, err := ler(3)
			if err != nil {
				return err
			}
			if _, err := ler(4 * int(be.Uint16(b[1:]))); err != nil {
				return err
			}
		case 3: // FramebufferUpdateRequest
			b, err := ler(9)
			if err != nil {
				return err
			}
			incremental := b[0] != 0
			x, y, w, h := 0, 0, vncW, vncH
			if incremental {
				// o quadrado anda; manda só a faixa onde ele esteve e está
				time.Sleep(20 * time.Millisecond)
				quadro++
				x, y, w, h = 0, 0, vncW, vncLado+2*quadro%40+vncLado
				if h > vncH {
					h = vncH
				}
			}
			if err := mandarRetangulo(c, f, quadro, x, y, w, h); err != nil {
				return err
			}
		case 4: // KeyEvent
			if _, err := ler(7); err != nil {
				return err
			}
		case 5: // PointerEvent
			if _, err := ler(5); err != nil {
				return err
			}
		case 6: // ClientCutText
			b, err := ler(7)
			if err != nil {
				return err
			}
			if _, err := ler(int(be.Uint32(b[3:]))); err != nil {
				return err
			}
		default:
			return io.EOF // mensagem que este servidor não conhece: encerra
		}
	}
}

// mandarRetangulo manda um FramebufferUpdate cru com o pedaço (x,y,w,h) da
// tela: fundo e o quadrado na posição do quadro n.
func mandarRetangulo(c net.Conn, f formatoRFB, n, x, y, w, h int) error {
	be := binary.BigEndian
	cab := make([]byte, 16)
	cab[0] = 0 // FramebufferUpdate
	be.PutUint16(cab[2:], 1)
	be.PutUint16(cab[4:], uint16(x))
	be.PutUint16(cab[6:], uint16(y))
	be.PutUint16(cab[8:], uint16(w))
	be.PutUint16(cab[10:], uint16(h))
	// encoding 0 (raw) nos 4 últimos bytes, já zerados
	fundo, quad := f.pixel(vncFundo), f.pixel(vncQuadrado)
	qx, qy := (n*7)%(vncW-vncLado), (n*2)%40
	px := make([]byte, 0, w*h*4)
	for j := y; j < y+h; j++ {
		for i := x; i < x+w; i++ {
			if i >= qx && i < qx+vncLado && j >= qy && j < qy+vncLado {
				px = append(px, quad...)
			} else {
				px = append(px, fundo...)
			}
		}
	}
	_, err := c.Write(append(cab, px...))
	return err
}

func TestVNCLocalTelaEQuadros(t *testing.T) {
	lig := servidorVNCLocal(t)
	proc, msgs, primeiro := conectarVNCCom(t, lig)
	defer proc.Encerrar()
	if primeiro.TotalW != vncW || primeiro.TotalH != vncH {
		t.Fatalf("tela %dx%d, esperada %dx%d", primeiro.TotalW, primeiro.TotalH, vncW, vncH)
	}

	recebidos := 0
	prazo := time.After(30 * time.Second)
	for recebidos < 3 {
		_ = proc.Credito()
		select {
		case <-prazo:
			t.Fatalf("só chegaram %d de 3 quadros", recebidos)
		case m, aberto := <-msgs:
			if !aberto || m.err != nil {
				t.Fatalf("canal caiu no quadro %d: %v", recebidos, m.err)
			}
			if m.tipo != telaproc.EvtQuadro {
				continue
			}
			q, px, err := telaproc.DecodificarQuadro(m.corpo)
			if err != nil {
				t.Fatalf("quadro inválido: %v", err)
			}
			// canto de baixo à direita do retângulo: sempre fundo. O quadro
			// chega ao app em R, G, B, A — a troca de canais (a biblioteca
			// guarda B, G, R, X, ver vncshim.c) já foi feita no processo da
			// sessão, e vermelho trocado com azul aparece aqui.
			i := (int(q.H-1)*int(q.W) + int(q.W-1)) * 4
			if i+3 > len(px) {
				t.Fatalf("quadro curto: %d bytes para %dx%d", len(px), q.W, q.H)
			}
			if px[i] != vncFundo[0] || px[i+1] != vncFundo[1] || px[i+2] != vncFundo[2] {
				t.Fatalf("cor do fundo trocada: % x (esperado R,G,B = % x)", px[i:i+4], vncFundo[:])
			}
			recebidos++
		}
	}
}
