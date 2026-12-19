//go:build linux && !race

package main

// O caminho RDP inteiro contra um servidor de verdade que o próprio teste
// sobe: o servidor de exemplo do FreeRDP (sfreerdp-server3), que vem no
// pacote da biblioteca, não precisa de tela e desenha um quadro de teste
// com um cursor que anda. Certificado gerado na hora, porta livre. Roda
// sempre — no go test de todo dia e no CI —, e é pulado só se a máquina
// não tiver o servidor de exemplo. É o que confere, a cada troca de versão
// do FreeRDP, conexão com TLS, primeira tela, quadros com controle de
// fluxo e a morte do processo da sessão sem levar o app junto.
//
// O servidor de exemplo não tem opção de endereço: escuta em todas as
// interfaces enquanto o teste roda (alguns segundos) e mostra só a tela de
// teste dele.

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"acessos-go/internal/telaproc"
)

func rdpLocal(t *testing.T) telaproc.Ligacao {
	t.Helper()
	sessaoExterna(t)
	bin, err := exec.LookPath("sfreerdp-server3")
	if err != nil {
		t.Skip("sem o servidor de exemplo do FreeRDP (sfreerdp-server3)")
	}
	dir := t.TempDir()
	chave, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	modelo := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "localhost"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, modelo, modelo, &chave.PublicKey, chave)
	if err != nil {
		t.Fatal(err)
	}
	crt := filepath.Join(dir, "srv.crt")
	key := filepath.Join(dir, "srv.key")
	os.WriteFile(crt, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600)
	os.WriteFile(key, pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(chave)}), 0o600)

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	porta := l.Addr().(*net.TCPAddr).Port
	l.Close()

	var log bytes.Buffer
	cmd := exec.Command(bin, "--cert="+crt, "--key="+key, fmt.Sprintf("--port=%d", porta))
	cmd.Dir = dir
	cmd.Stdout, cmd.Stderr = &log, &log
	if err := cmd.Start(); err != nil {
		t.Skip("servidor de exemplo não subiu:", err)
	}
	t.Cleanup(func() {
		cmd.Process.Kill()
		cmd.Wait()
	})
	limite := time.Now().Add(10 * time.Second)
	for {
		c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", porta), time.Second)
		if err == nil {
			c.Close()
			break
		}
		if time.Now().After(limite) {
			t.Skipf("servidor de exemplo não abriu a porta: %v\n%s", err, log.String())
		}
		time.Sleep(100 * time.Millisecond)
	}
	return telaproc.Ligacao{Host: "127.0.0.1", Porta: porta, Usuario: "teste", Senha: "teste"}
}

func TestRDPLocalTelaQuadrosEQueda(t *testing.T) {
	lig := rdpLocal(t)
	proc, msgs, primeiro := conectarCom(t, lig)
	if primeiro.TotalW == 0 || primeiro.TotalH == 0 {
		t.Fatalf("primeira tela vazia: %+v", primeiro)
	}

	// quadros com crédito, empurrando o ponteiro: o cursor do servidor de
	// exemplo anda e redesenha um pedaço da tela
	recebidos := 0
	prazo := time.After(30 * time.Second)
	for recebidos < 3 {
		_ = proc.Credito()
		_ = proc.PonteiroMover(40+recebidos*37, 40+recebidos*29)
		select {
		case <-prazo:
			t.Fatalf("só chegaram %d de 3 quadros", recebidos)
		case m, aberto := <-msgs:
			if !aberto || m.err != nil {
				t.Fatalf("canal caiu no quadro %d: %v", recebidos, m.err)
			}
			if m.tipo == telaproc.EvtQuadro {
				if _, _, err := telaproc.DecodificarQuadro(m.corpo); err != nil {
					t.Fatalf("quadro %d inválido: %v", recebidos, err)
				}
				recebidos++
			}
		}
	}

	// o processo da sessão morre a ferro: o principal percebe e religa.
	// Com o processo da sessão por um roteiro, o PID é o do lançador (o
	// flatpak-builder não leva junto o app do sandbox): essa metade é do
	// app, não da biblioteca, e fica para o binário de teste.
	if os.Getenv("ACESSOS_TESTE_SESSAO") != "" {
		proc.Encerrar()
		return
	}
	if err := matarAFerro(proc.PID()); err != nil {
		t.Fatal(err)
	}
	percebeu := time.After(15 * time.Second)
espera:
	for {
		select {
		case m, aberto := <-msgs:
			if !aberto || m.err != nil {
				break espera
			}
		case <-percebeu:
			t.Fatal("o principal não percebeu a morte do processo da sessão")
		}
	}
	proc.Encerrar()
	proc2, _, q := conectarCom(t, lig)
	defer proc2.Encerrar()
	if q.TotalW != primeiro.TotalW || q.TotalH != primeiro.TotalH {
		t.Fatalf("religou com outra tela: %dx%d", q.TotalW, q.TotalH)
	}
}
