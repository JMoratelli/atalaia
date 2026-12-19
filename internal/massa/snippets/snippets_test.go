package snippets

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"acessos-go/internal/massa/model"
)

// Snippet cifrado e um comando "enc:v1:..." como outro qualquer: tem de
// voltar igual da gravacao, e o arquivo fica 0600 (antes era 0644).
func TestSalvarGuardaCifradoE0600(t *testing.T) {
	p := filepath.Join(t.TempDir(), "snippets.ini")
	selado := "enc:v1:QUJDREVGR0hJSktMTU5PUFFSU1RVVldYWVo="
	err := SalvarSnippets(p, []model.Snippet{
		{ID: "sudo", Descricao: "Senha sudo", Comando: selado, Plataforma: model.Linux},
		{ID: "data", Descricao: "Data", Comando: "date\nuptime", Plataforma: model.Linux},
	})
	if err != nil {
		t.Fatal(err)
	}
	lidos, err := CarregarSnippets(p)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, s := range lidos {
		got[s.ID] = s.Comando
	}
	if got["sudo"] != selado || got["data"] != "date\nuptime" {
		t.Fatalf("ida e volta: %q", got)
	}
	if runtime.GOOS != "windows" {
		fi, _ := os.Stat(p)
		if fi.Mode().Perm() != 0o600 {
			t.Errorf("permissão %v, esperava 0600", fi.Mode().Perm())
		}
	}
	if _, err := os.Stat(p + ".tmp"); err == nil {
		t.Error("sobrou o temporário")
	}
}
