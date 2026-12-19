//go:build linux && !race

package main

// Testes da aba SSH contra um sshd DE VERDADE que o próprio teste sobe:
// sem root, só em 127.0.0.1, numa porta livre, com as chaves do servidor
// e do cliente geradas na hora dentro do t.TempDir(). Um sshd rodando como
// usuário comum só autentica o próprio usuário, que é tudo o que o teste
// precisa. Diferente dos AoVivo (host de verdade, ligados por variável de
// ambiente), estes rodam sempre — no go test de todo dia e no CI —, e são
// pulados só se a máquina não tiver sshd (ou nano, no teste do nano).
//
// O shell do outro lado é um bash limpo (sem rc, prompt "$ ", LANG=C.UTF-8),
// e não o de login de quem roda o teste: o fish com tema de prompt de uma
// máquina e o bash cru do CI precisam dar a mesma tela.

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"fmt"
	"net"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"acessos-go/internal/cofre"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// bashLimpo é o comando que a sessão roda no lugar do shell de login.
// Escrito para passar igual por bash, zsh e fish (o shell de login é
// quem interpreta a linha).
const bashLimpo = "env -i TERM=xterm-256color LANG=C.UTF-8 PATH=/usr/local/bin:/usr/bin:/bin PS1='$ ' bash --noprofile --norc -i"

func sshdLocal(t *testing.T) *ssh.Client {
	t.Helper()
	bin, err := exec.LookPath("sshd")
	if err != nil {
		for _, c := range []string{"/usr/sbin/sshd", "/usr/bin/sshd"} {
			if _, e := os.Stat(c); e == nil {
				bin, err = c, nil
				break
			}
		}
	}
	if err != nil {
		t.Skip("sem sshd nesta máquina")
	}
	bin, _ = filepath.Abs(bin) // o sshd exige ser chamado por caminho absoluto
	eu, err := user.Current()
	if err != nil {
		t.Skip("usuário atual desconhecido:", err)
	}

	dir := t.TempDir()
	_, hostPriv, _ := ed25519.GenerateKey(rand.Reader)
	blocoHost, err := ssh.MarshalPrivateKey(hostPriv, "")
	if err != nil {
		t.Fatal(err)
	}
	hostSigner, _ := ssh.NewSignerFromKey(hostPriv)
	_, cliPriv, _ := ed25519.GenerateKey(rand.Reader)
	cliSigner, _ := ssh.NewSignerFromKey(cliPriv)
	escrever := func(nome string, b []byte) string {
		p := filepath.Join(dir, nome)
		if err := os.WriteFile(p, b, 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	hostKey := escrever("host", pem.EncodeToMemory(blocoHost))
	autorizadas := escrever("autorizadas", ssh.MarshalAuthorizedKey(cliSigner.PublicKey()))

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	porta := l.Addr().(*net.TCPAddr).Port
	l.Close()
	conf := escrever("sshd_config", []byte(fmt.Sprintf(`Port %d
ListenAddress 127.0.0.1
HostKey %s
AuthorizedKeysFile %s
PidFile %s
UsePAM no
StrictModes no
PasswordAuthentication no
KbdInteractiveAuthentication no
PubkeyAuthentication yes
Subsystem sftp internal-sftp
`, porta, hostKey, autorizadas, filepath.Join(dir, "sshd.pid"))))

	var log bytes.Buffer
	cmd := exec.Command(bin, "-D", "-e", "-f", conf)
	cmd.Stderr = &log
	if err := cmd.Start(); err != nil {
		t.Skip("sshd não subiu:", err)
	}
	t.Cleanup(func() {
		cmd.Process.Kill()
		cmd.Wait()
	})

	cfg := &ssh.ClientConfig{
		User:            eu.Username,
		Auth:            []ssh.AuthMethod{ssh.PublicKeys(cliSigner)},
		HostKeyCallback: ssh.FixedHostKey(hostSigner.PublicKey()),
		Timeout:         5 * time.Second,
	}
	endereco := fmt.Sprintf("127.0.0.1:%d", porta)
	limite := time.Now().Add(10 * time.Second)
	for {
		cli, err := ssh.Dial("tcp", endereco, cfg)
		if err == nil {
			t.Cleanup(func() { cli.Close() })
			return cli
		}
		if time.Now().After(limite) {
			// sshd presente mas recusando (política da distro, conta sem
			// shell): não é defeito do app — pula, com o log para quem
			// quiser saber por quê.
			t.Skipf("sshd local não aceitou a conexão: %v\n%s", err, log.String())
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// terminalLocal: sshd local + bash limpo, já no prompt.
func terminalLocal(t *testing.T, cols, rows int) *sshTab {
	t.Helper()
	tab := terminalSobre(t, sshdLocal(t), bashLimpo, cols, rows)
	tela(t, tab, 10*time.Second, contendo("$ "))
	return tab
}

// O espaço em branco depois do nano (2026-12-19): o nano salva o cursor
// dentro da tela alternativa a cada rolagem e, com uma posição salva só,
// sair dele levava o prompt para o rodapé, dezenas de linhas abaixo do
// comando. Aqui o nano de verdade rola um arquivo de 300 linhas e sai; o
// prompt novo tem de vir na linha logo abaixo do comando.
func TestSSHLocalNanoVoltaOPromptNoLugar(t *testing.T) {
	if _, err := exec.LookPath("nano"); err != nil {
		t.Skip("sem nano nesta máquina")
	}
	tab := terminalLocal(t, 100, 30)

	dir := t.TempDir()
	var texto strings.Builder
	for i := 1; i <= 300; i++ {
		fmt.Fprintf(&texto, "linha %d do arquivo de teste\n", i)
	}
	if err := os.WriteFile(filepath.Join(dir, "t.txt"), []byte(texto.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	linha(t, tab, "cd "+dir+" && clear", "$ ")
	tela(t, tab, 5*time.Second, func(s string) bool { return !strings.Contains(s, "cd ") })

	tab.enviar([]byte("nano --ignorercfiles t.txt\r"))
	tela(t, tab, 10*time.Second, contendo("linha 2 do arquivo"))
	// Ctrl+V (página) e setas no rodapé: é a rolagem que faz o nano
	// salvar e devolver o cursor dentro da tela alternativa.
	for i := 0; i < 3; i++ {
		tab.enviar([]byte{0x16})
	}
	pagina := tela(t, tab, 5*time.Second, func(s string) bool { return !strings.Contains(s, "linha 2 do arquivo") })
	// Uma seta por vez, com pausa: com teclas na fila o ncurses redesenha
	// a tela inteira em vez de rolar linha a linha, e é a rolagem de uma
	// linha que faz o nano salvar o cursor (ESC 7) na tela alternativa.
	for i := 0; i < 30; i++ {
		tecla(tab, ksDown)
		time.Sleep(40 * time.Millisecond)
	}
	tela(t, tab, 5*time.Second, func(s string) bool { return s != pagina })
	time.Sleep(300 * time.Millisecond)
	tab.mods.ctrl = true
	tecla(tab, 'X')
	tab.mods.ctrl = false
	final := tela(t, tab, 5*time.Second, func(s string) bool {
		return !strings.Contains(s, "linha 2 do arquivo") && strings.Count(s, "$ ") >= 2
	})

	linhas := strings.Split(final, "\n")
	cmd := -1
	for i, l := range linhas {
		if strings.Contains(l, "nano --ignorercfiles") {
			cmd = i
		}
	}
	tab.term.Lock()
	cur := tab.term.Cursor()
	tab.term.Unlock()
	if cmd < 0 || cur.Y != cmd+1 {
		t.Fatalf("prompt na linha %d, comando na %d (esperado logo abaixo):\n%s", cur.Y, cmd, final)
	}
	if !strings.HasPrefix(strings.TrimSpace(linhas[cur.Y]), "$") {
		t.Fatalf("a linha do cursor não é o prompt: %q", linhas[cur.Y])
	}
}

// Snippet cifrado no prompt de senha de verdade: o "read -s" faz o papel do
// sudo (pede sem eco). O clique digita o texto aberto pelo cofre, o Enter
// é de quem olha, e o segredo não aparece na tela nem fica na linha do
// prompt.
func TestSSHLocalSnippetCifradoNoPromptDeSenha(t *testing.T) {
	const segredo = "s3nh@-do-sudo"
	c, _, err := cofre.Criar("mestra de teste")
	if err != nil {
		t.Fatal(err)
	}
	selado, err := c.Cifrar(segredo)
	if err != nil {
		t.Fatal(err)
	}
	antigo, antigoINI := cofreAberto, caminhoINI
	t.Cleanup(func() { cofreAberto, caminhoINI = antigo, antigoINI })
	caminhoINI = filepath.Join(t.TempDir(), "conexoes.ini")
	os.WriteFile(caminhoSnippets(caminhoINI), []byte(
		"[sudo_pdv]\ndescricao    = Senha sudo\nplataforma   = linux\ncomando      = "+selado+"\n"), 0o600)
	snips, err := carregarSnippets(caminhoSnippets(caminhoINI))
	if err != nil || len(snips) != 1 {
		t.Fatalf("snippets: %v %v", snips, err)
	}

	tab := terminalLocal(t, 100, 30)
	// O comando digitado também tem "senha: " no meio; o que vale é o
	// pedido do read, que começa a linha.
	tab.enviar([]byte(`read -s -p 'senha: ' x; echo; echo "[tamanho ${#x}] [$x]"` + "\r"))
	tela(t, tab, 5*time.Second, func(s string) bool {
		for _, l := range strings.Split(s, "\n") {
			if strings.HasPrefix(l, "senha:") {
				return true
			}
		}
		return false
	})

	// cofre trancado: nada é digitado
	cofreAberto = nil
	tab.inserirSnippet(snips[0])
	cofreAberto = c
	tab.inserirSnippet(snips[0])
	time.Sleep(300 * time.Millisecond) // dá tempo de um eco, se houvesse
	if strings.Contains(tab.term.String(), segredo) {
		t.Fatal("o segredo apareceu na tela antes do Enter (eco)")
	}
	tecla(tab, 0xff0d)
	// tamanho certo prova que o trancado não digitou nada antes
	esperado := fmt.Sprintf("[tamanho %d] [%s]", len(segredo), segredo)
	final := tela(t, tab, 5*time.Second, contendo(esperado))
	for _, l := range strings.Split(final, "\n") {
		if strings.HasPrefix(l, "senha: ") && strings.Contains(l, segredo) {
			t.Fatalf("segredo ecoado no prompt: %q", l)
		}
	}
}

// SFTP de ponta a ponta contra o sshd local: grava, lista, lê de volta e
// renomeia — o básico de que a aba SFTP depende, conferido a cada troca
// de versão do pkg/sftp ou do x/crypto.
func TestSSHLocalSFTPIdaEVolta(t *testing.T) {
	cli := sshdLocal(t)
	fs, err := sftp.NewClient(cli)
	if err != nil {
		t.Fatalf("subsistema sftp: %v", err)
	}
	defer fs.Close()

	dir := t.TempDir()
	conteudo := strings.Repeat("ação 0123456789\n", 4096) // > 64 KiB: vários pacotes
	f, err := fs.Create(filepath.Join(dir, "ida.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write([]byte(conteudo)); err != nil {
		t.Fatal(err)
	}
	f.Close()
	if err := fs.Rename(filepath.Join(dir, "ida.txt"), filepath.Join(dir, "volta.txt")); err != nil {
		t.Fatal(err)
	}
	ents, err := fs.ReadDir(dir)
	if err != nil || len(ents) != 1 || ents[0].Name() != "volta.txt" || ents[0].Size() != int64(len(conteudo)) {
		t.Fatalf("listagem: %v %v", ents, err)
	}
	g, err := fs.Open(filepath.Join(dir, "volta.txt"))
	if err != nil {
		t.Fatal(err)
	}
	var lido bytes.Buffer
	if _, err := g.WriteTo(&lido); err != nil {
		t.Fatal(err)
	}
	g.Close()
	if lido.String() != conteudo {
		t.Fatalf("voltou diferente: %d bytes de %d", lido.Len(), len(conteudo))
	}
}
