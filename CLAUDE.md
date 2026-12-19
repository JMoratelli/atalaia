# Diretrizes para trabalhar neste repositório

- Não mencionar Claude, Anthropic ou IA/assistente em nenhum lugar do código,
  comentários, mensagens de commit ou descrições de PR deste projeto.
- Não adicionar linhas de `Co-Authored-By: Claude ...` (ou equivalentes) nos
  commits.
- `vendor/` é local e não entra no git (está no `.gitignore`). Sempre que
  `third_party/gio` (ou qualquer outro `replace` local do `go.mod`) for
  editado, rodar `go mod vendor` antes de compilar — senão o build local
  usa a cópia velha em `vendor/gioui.org` e falha com erro de método
  inexistente (ex.: `PedirTokenAtivacao undefined`), tanto no Linux quanto
  no Windows. Já aconteceu mais de uma vez por esquecimento deste passo
  depois de um `git pull` que trouxe patches novos no fork do Gio.
- **Arquitetura: processo principal + processos auxiliares** (diretriz
  de 2026-12-19, pedido dele: "ficamos modulares"). O PRINCIPAL desenha,
  guarda o estado da interface e fala com o sistema (janelas, teclado,
  clipboard, cofre, inventário). As SESSÕES rodam em processos
  AUXILIARES (`internal/telaproc`: o próprio executável com
  `-tela-worker`, canal TCP em 127.0.0.1 com token), de modo que uma
  sessão que quebra, trava ou vaza memória leva só o processo dela — o
  app e as outras sessões continuam.

  - **Obrigatório** para tudo que roda biblioteca em C ou que interpreta
    dado de servidor por código que não é Go: RDP (FreeRDP) e VNC
    (libvncclient) já são assim, UM PROCESSO POR SESSÃO, porque é escrita
    fora dos limites que vira travamento ou execução de código. Protocolo
    novo desse tipo nasce assim, sem discussão.
  - **SSH e SFTP ficam no principal** (decisão dele em 2026-12-19: "nunca
    tivemos problema de ssh travando"). São Go puro (`x/crypto/ssh`,
    `pkg/sftp`): o que falha ali é pânico de Go, contido por goroutine, e
    não corrupção de memória; um processo por sessão custaria ~15-20 MiB
    cada. Se um dia voltar à mesa, a opção barata é UM auxiliar
    compartilhado por todas as sessões SSH/SFTP (~20 MiB no total).
  - Destacar uma aba em janela própria NÃO depende disso: a janela é só
    quem desenha (ver `janelasessao.go`); a sessão, em processo próprio
    ou não, nem fica sabendo.
  - Conferir o custo de memória de um protocolo novo e registrá-lo em
    `custoMiB` (`internal/telaproc/processo.go`): é por ele que a reserva
    recusa abrir sessão numa máquina sem memória, em vez de derrubá-la.
- **Arquivos irmãos (mesma lógica em plataformas/protocolos diferentes)
  saem de sincronia com facilidade — checar o irmão sempre que um deles
  for corrigido.** Já encontrado em auditoria (2026-09-19):
  `WindowsExec.bombear` (executor/windows.go) não sinalizava sessão
  encerrada como `LinuxSSH.bombear` (executor/ssh_pdv.go) já fazia,
  deixando o worker preso até o timeout de 30 min em vez de falhar na
  hora; `invalidar()` foi corrigido em sshtab.go contra uma guarda real
  do Gio mas o fix não foi propagado para sftptab.go, que tem o mesmo
  padrão de goroutine de fundo chamando `Invalidate()`. Lição: ao mexer
  em `_linux.go`/`_windows.go`, `ssh_pdv.go`/`windows.go`,
  `rdptab.go`/`vnctab.go` etc., procurar o equivalente antes de dar a
  tarefa por concluída — e preferir extrair a lógica comum para um lugar
  só quando ela for realmente idêntica, em vez de deixar duas cópias.
- **Pegadinhas do Windows (achadas na rodada de 2026-09-19).** As quatro
  têm a mesma forma: o Linux perdoa e o Windows não, então passam batido
  em quem só testa num dos dois.

  - **Glifo que falta na fonte embutida vira quadradinho vazio.** No
    Linux o shaper cai numa fonte do sistema; no Windows não há em quem
    cair. Símbolo em texto (`▸`, `⟳`, `⌁`) só entra se a IBM Plex tiver —
    senão, ícone vetorial do `gio.tools/icons` ou um caractere
    equivalente que exista. `cmd/acessos/glifos_test.go` quebra o build
    quando entra um novo.
  - **Pixel não pintado numa janela sem decoração mostra a MOLDURA do
    Windows**, botões de fechar/maximizar inclusive: o Gio pede
    `DwmExtendFrameIntoClientArea(-1,-1,-1,-1)` para ter a sombra do
    sistema, e isso põe o frame do DWM atrás do conteúdo. Resolvido para
    quem pede `app.Translucent` (décimo terceiro patch do fork: blur
    behind com região vazia, que liga o alfa por pixel), mas quem
    desenhar com alfa numa janela SEM essa opção continua vendo a
    moldura. Ver o cabeçalho de `cmd/acessos/buscapop.go`.
  - **DLL carregada em tempo de execução não é achada pelo coletor do
    instalador.** O `scripts/dlls-windows.py` percorre a tabela de
    importação do PE; o que o programa carrega pelo nome depois de subir
    (provider do OpenSSL, plugin, addin) não está lá e fica de fora sem
    ninguém perceber — o app abre e só falha na hora de usar. Foi assim
    que o `ossl-modules/legacy.dll` faltou e o FreeRDP ficou sem NTLM.
  - **Janela minimizada não tem quadro.** Qualquer fila drenada de dentro
    do `FrameEvent` fica parada enquanto ela estiver minimizada — foi o
    que fazia escolher máquina no atalho global não abrir nada. Drenar no
    topo do laço, que o `Invalidate` acorda mesmo sem quadro (ver
    `cmd/acessos/filajanela.go`).
  - **Tela cheia do Gio no Windows parava na ÁREA ÚTIL** (achado em
    2026-09-20, na v2.7.0, com a sessão em janela própria). Ela é
    "maximizada SEM `WS_OVERLAPPEDWINDOW`", e a janela até nasce do
    tamanho do monitor inteiro — quem encolhia era o `WM_NCCALCSIZE` do
    próprio Gio, que grampeia o CLIENTE na `mi.WorkArea` quando a janela
    é sem decoração e está maximizada. Certo para a janela maximizada de
    verdade (senão comeria a barra de tarefas), errado para a tela
    cheia: medido em 1920x1036, o app pintava 1920x996 e sobrava a faixa
    da barra. Corrigido no fork (ver `third_party/gio/PATCH.md`), e
    `cmd/telacheia` mede as quatro transições numa janela de verdade —
    sai 1 se alguma regredir. Nada disso aparece em `go test`: não há
    HWND, nem monitor, nem barra de tarefas.
  - **O `key.Name` do Windows é a TECLA, não o caractere** (achado em
    2026-11-06, com reclamação de "Shift não funciona"). O Gio manda o
    mesmo `"1"` com e sem Shift, e o app montava o caractere do SSH/VNC
    por uma tabela de teclado US: Shift+1 saía `1`, `:` saía `;`, `|`
    saía `\`, e no ABNT2 o `ç` e os acentos não saíam. Hoje SSH e VNC
    pegam o caractere do `WM_CHAR` (`key.EditEvent`, já com layout,
    Shift, AltGr e tecla morta) e o RDP manda a POSIÇÃO pelo scancode
    (`key.Event.Scancode`, patch no fork) — ver o cabeçalho de
    `cmd/acessos/teclado_outros.go`. Cuidado ao mexer: no Gio, Enter,
    Esc, setas e Backspace também têm nome de UMA rune (`"⏎"`, `"←"`),
    então "nome de um caractere" não quer dizer "tecla de texto".
    `cmd/tecladotest` digita por `SendInput` numa janela de verdade e
    confere o que chega (só digita com a janela dela em primeiro plano);
    rodar com `C:\msys64\ucrt64\bin` no PATH não é preciso para ele, mas
    é para o `acessos.exe` nativo — sem as DLLs o Windows abre uma caixa
    de "DLL não encontrada" POR DLL e segura o processo sem janela.
  - **Num Lock/Caps Lock da sessão RDP seguem o teclado local** pelo
    Synchronize Event (`rs_travas`, em `internal/rdp/rdpshim.c`; quando
    mandar, em `cmd/acessos/travas.go`). Duas armadilhas achadas
    fazendo isso: o `GetKeyState` é POR THREAD, então no Windows a
    leitura vai para a thread da janela por `w.Run` (lida da goroutine
    do quadro, sairia velha); e o Num Lock tem o mesmo scancode 0x45 do
    Pause — o teclado físico o marca como estendido e o `SendInput`
    não, por isso o fork decide os dois pela tecla virtual. O
    `cmd/tecladotest` cobre os dois casos e devolve o Num Lock como
    estava.
  - **`gofmt -l` aqui acusa o repositório inteiro** porque o working tree
    é CRLF (`core.autocrlf=true`) e o gofmt normaliza para LF. NÃO rodar
    `gofmt -w` no repositório: reescreve todos os arquivos. Para conferir
    um arquivo, comparar ignorando o `\r`
    (`diff <(cat f) <(gofmt f)` com `tr -d '\r'` nos dois lados).

    Consequência que já mordeu: como o sinal vem sujo, **desalinhamento de
    verdade passa batido no Windows**. `dashtab.go` e `topbar.go` ficaram
    com campos de struct fora de alinhamento e só apareceram na conferência
    do lado Linux, onde o working tree é LF e o `gofmt -l` é limpo. A
    formatação é, portanto, tarefa do lado LINUX: rodar `gofmt -l cmd/
    internal/` lá antes de fechar a release (o `third_party/vt10x`
    aparece e fica como está — é código de terceiro).

- **O asset da release v2.7.1 é um binário de TESTE, não o build da
  2.7.1.** Trocado em 2026-09-21 para destravar o teste da atualização
  (que passou em 2026-09-23) e nunca desfeito: o `.exe` original não
  existe mais, e refazê-lo a partir da tag produziria outro binário. Hoje
  é inofensivo — o atualizador serve sempre a release MAIS NOVA a quem
  estiver abaixo dela, nunca aquele —, mas é uma mentira guardada.
  Decidir: republicar um build da tag, ou dizer no corpo da release o que
  aquele arquivo é.

- **Compilar no Windows não é o build oficial** (conferido em
  2026-09-20, nesta máquina). O `.exe` entregue sai de
  `scripts/build-windows.sh`, no Linux, e o script monta o sysroot MSYS2
  UMA VEZ e reaproveita (`if [ ! -d "$SYSROOT/lib/pkgconfig" ]`). Quatro
  diferenças, todas medidas:

  - **O sysroot congela a versão das bibliotecas.** A v2.7.0 instalada
    traz FreeRDP/WinPR **3.30.0**; o MSYS2 desta máquina está em
    **3.31.1**. Das 101 DLLs instaladas só essas três diferem — todo o
    resto, `libcrypto-3-x64.dll` inclusive, é byte a byte igual. Um
    `.exe` compilado aqui liga contra a 3.31.1; os 43 símbolos que ele
    importa existem na 3.30.0 (conferido com `objdump -p`), então
    carregaria — mas é variável solta num "só troca o exe". **Para
    substituir só o binário, gerar pelo script, no Linux.**

    E apagar `build/win/sysroot` NÃO bastava para subir de versão: o
    banco de pacotes do MSYS2 (`build/win/.cache/ucrt64.db.tar.zst`)
    também era reaproveitado, e um sysroot refeito em 2026-10-17 saiu de
    novo com FreeRDP 3.30.0. Desde então `scripts/sysroot-msys2.py` baixa
    o banco a cada montagem; para trocar de versão basta apagar o
    sysroot. Conferir com `grep Version build/win/sysroot/*/lib/pkgconfig/freerdp3.pc`.
  - **O `PATH` daqui acha o `gcc` e o `pkg-config` do Strawberry Perl
    antes do MSYS2** — o `pkg-config` é um stub que nem existe
    (`Can't find C:\Strawberry\perl\bin\pkg-config.bat`) e o `gcc` é
    outra ABI. Build nativo só com
    `PATH=/c/msys64/ucrt64/bin:$PATH` e
    `PKG_CONFIG=/c/msys64/ucrt64/bin/pkg-config`.
  - **Duas coisas do script não acontecem sozinhas:**
    `-ldflags "-H=windowsgui"` (sem ele abre um console preto atrás da
    janela) e o `cmd/acessos/recurso_windows.syso` (ícone e versão na
    aba Detalhes), gerado por `windres` e fora do git.
  - **`ossl-modules/legacy.dll` só existe na INSTALAÇÃO.** Um build
    nativo rodado de dentro de `build/` fica sem MD4/RC4 — NTLM e
    autoreconnect quebrados —, e isso é silêncio, não erro (ver
    `cmd/acessos/ossl_windows.go`).

- **Conferir o PACOTE montado, e não só o código** (2026-12-19). Os
  testes que sobem servidor local (`sshdlocal_test.go`, `rdplocal_test.go`
  com o `sfreerdp-server3`, `vnclocal_test.go` com um RFB mínimo) rodam
  sempre, mas ligam no FreeRDP/libvncclient DO SISTEMA. Para conferir as
  bibliotecas que vão no Flatpak e no instalador, rodar os de RDP e VNC com
  o processo da sessão vindo do pacote:
  `ACESSOS_TESTE_SESSAO=$PWD/scripts/sessao-flatpak.sh` (depois do
  `./build.sh`) ou `.../scripts/sessao-wine.sh` (depois do
  `scripts/build-windows.sh`; instruções no cabeçalho), com
  `go test -run 'RDPLocal|VNCLocal' -v ./cmd/acessos/`. No Wine, a linha
  "LEGACY provider failed to load" no log quer dizer Windows sem NTLM. Foi
  assim que apareceram as duas de baixo:

  - **Go 1.27.4 em diante recusa `.a` com LTO nas pastas `-L`** ("disallowed
    LTO section .llvmbc"): a correção das injeções de flag no cgo vasculha
    o diretório inteiro, e o MSYS2 traz uma `libdovi.a` assim pela cadeia
    do FreeRDP. O passo 1c do `build-windows.sh` apaga os `.a` soltos do
    sysroot (o app liga nas DLLs pelos `.dll.a`).
  - **`os.Setenv` no Windows não chega ao `getenv` da UCRT**, que é por onde
    a libcrypto lê o `OPENSSL_MODULES`: valia só para os processos filhos.
    `ajustarOpenSSL` grava também com `_wputenv_s` (ver `ossl_windows.go`).

- **Pegadinhas de MAIS DE UMA JANELA (achadas em 2026-09-20, ao pôr a
  sessão remota em janela própria).** Todas têm a mesma forma: com uma
  janela só elas não existem, e a segunda janela as acorda de uma vez.
  Quatro das seis derrubam o PROCESSO INTEIRO, não só a janela nova.

  - **Um `material.Theme` POR JANELA.** O `text.Shaper` dentro dele é
    cache sem trava, e dois laços de quadro no mesmo Theme dão
    `concurrent map read and map write` — que é erro FATAL do runtime,
    não pânico: `recover()` não pega e leva todas as sessões junto. Já
    estava escrito em `tema.go` (o `temaBusca` existe por isso) e mesmo
    assim aconteceu. A aba carrega o Theme da janela em que está (campo
    `tha`, em rdptab.go); quem for destacar VNC/SSH/SFTP precisa do
    mesmo.
  - **Ícone de `gio.tools/icons` é objeto de PACOTE**, um por ícone, com
    cache de rasterização sem trava (`op`, `imgSize`, `imgColor`). Duas
    janelas desenhando o mesmo ícone rasgam o `paint.ImageOp`. Por isso
    `icone()` (tema.go) tem mutex e é o ÚNICO `ic.Layout` do app —
    desenhar ícone por fora dele recria o problema.
  - **Cada janela do Gio abre a PRÓPRIA conexão Wayland**
    (`newWLWindow` → `newWLDisplay`), e o `close()` dela enfileira o
    `DestroyEvent` e EM SEGUIDA desconecta: quando o laço lê o evento, a
    conexão JÁ CAIU. Tocar em `wl_proxy` dali é use-after-free. É por
    isso que `internal/grab` tem `Stop` (solta tudo, só com o display
    vivo) e `Liberar` (só memória local, seguro depois do fechamento).
  - **`Window.Event()` recria a janela quando `driver == nil`**, e o
    `DestroyEvent` zera o driver. O cliente que consome o `ViewEvent`
    zerado do `close()` e volta ao laço ganhava uma JANELA NOVA em vez do
    `DestroyEvent` pendente — janela fantasma, abandonada, que derrubava
    o app ao ser fechada. Patch no fork; ver `third_party/gio/PATCH.md`.
  - **O KWin impõe `SERVER_SIDE` em tela cheia**, mesmo recebendo
    `set_mode(CLIENT_SIDE)`, e o Gio grava a RESPOSTA do compositor no
    mesmo campo em que guarda o PEDIDO do app (`Config.Decorated`). Sem
    reafirmar `app.Decorated(false)` a cada troca de modo, a janela volta
    de tela cheia com a moldura do sistema por cima da nossa — e fica
    assim. Ver `pedirModo`, em janelasessao.go.
  - **`wl_keyboard.release` só existe da versão 3** do protocolo. O seat
    é vinculado com versão 1, então abaixo disso é `wl_proxy_destroy`;
    chamar `release` dá erro de protocolo, que é FATAL para a conexão.

  As três ferramentas de campo que acharam isso ficaram no repositório e
  valem mais que teste unitário aqui, porque nada disso aparece num
  `go test` (não há `wl_display`, nem compositor): `cmd/grabtest`
  (capturas simultâneas e desmonte), `cmd/fantasma` (conta descritores do
  processo para achar janela que não morreu, e mede o que o compositor
  responde sobre decoração) e `cmd/cursorcap` (máscaras de cursor de
  sessão real). O cursorcap não clica, de propósito, então nunca vê o
  cursor que só aparece depois de um clique (seta + anel do "abrindo
  programa"); para esses, rodar o app com `ACESSOS_CURSOR_DUMP=<dir>` —
  o processo-filho grava cada forma distinta no mesmo PGM do cursorcap,
  com a classificação no nome e uma linha de medida no stderr (ver
  `despejoCursor`, em cmd/acessos/telaworker.go). E `cmd/colartest`
  (2026-10-17): lê o clipboard pelo caminho do `widget.Editor`
  (`clipboard.ReadCmd`) com o grab ligado na mesma janela e imprime o que
  chega — foi o que mostrou que colar em campo do Gio estava morto no
  Linux (ver o último patch em `third_party/gio/PATCH.md`). Para mudar o
  clipboard de fora durante o teste, no KDE: `qdbus6 org.kde.klipper
  /klipper setClipboardContents "texto"`.

- **Regras visuais** (revisão de 2026-10-18). Destrutivo é vermelho
  sólido sempre — inclusive desabilitado na contagem de 3s, em vermelho
  apagado (`botoes.go`); aviso que pede providência é âmbar
  (`tema.AtencaoFg`), nunca `ErroFg`. `Fraco` é só dica, placeholder e
  contador; parágrafo de explicação em diálogo é `Sec`. Os mínimos de
  contraste estão em `TestContrasteDosTokens` (`cmd/acessos/vidro_test.go`),
  com a composição em espaço LINEAR como o Gio faz — conta em sRGB
  promete contraste que a tela escura não entrega. **Superfícies são
  CHAPADAS** (desde 2026-12-19, pedido dele: o vidro e o brilho "pareciam
  muito artificiais"; a referência é a central do ChamadoJá e a
  HexagonCall): cor sólida, borda de 1px e o peso na sombra — nada de
  brilho descendo do topo, borda de luz em degradê nem véu com vinheta.
  `superficieVidro` (cartões na folha) e `superficieCartao` (o que flutua:
  diálogo, menu, dica, splash; tokens `Flutuante`/`FlutuanteBorda`, um
  degrau mais claro que a página no escuro) mantêm o nome, mas são
  sólidas; a única translucidez é a caixa do atalho global, onde quem
  desfoca é o compositor. Diálogo tem X no canto, cantos de 16 e título
  de 19sp, e entra com fade e zoom de 96% em 180 ms; o menu de contexto
  entra descendo 4dp com escala de 98% em 140 ms; trocar de aba é um fade
  de 150 ms — tudo só com movimento no sistema (`movimentoLigado`). Botão
  neutro: o hover escurece a BORDA, não o fundo; 36dp, cantos de 10.
  Segmentado (`segmentado`/`trilhoEstilo` invertido): a opção escolhida é
  a pílula na cor do texto, com o rótulo na cor da página — numa folha ou
  diálogo branco, escolhida e hover na mesma pílula clara eram iguais.
  O fundo da folha (`renderFosco`) sai em 1/3 da janela com pontilhado
  ordenado na conversão para 8 bits: em 1/8 o degradê do brilho virava
  faixas de ~100 pixels (as "quebras"). A malha de hexágonos some pela
  tinta, com o hexágono inteiro (o "dissolver" de lados foi embora), num
  degradê LINEAR de 100% a 0% (`malhaCheia`→`malhaSome`): sem patamar
  esmaecido no meio, e invisível antes de chegar à borda da área dela
  (pedido dele: "não estender, só aplicar o efeito"). Os NEUTROS dos
  dois temas são os quentes da central (oliva, `--paper` #f4f4ee no
  claro, #14170f no escuro), não cinza-azulados: cor neutra nova entra
  nesse matiz (OKLCH ~111° no claro a ~134° no escuro, croma até 0,02);
  azul é só acento (`Azul`, `AzulCheio`, `Brilho`). Campo de texto
  dentro de cartão ou diálogo é AFUNDADO (`tema.Campo`, um tom abaixo da
  superfície, como o `--sunk` da central); a busca do Painel, que mora na
  folha ao lado dos botões, usa a superfície do cartão. Busca com lupa é
  `campoFiltro`; linha de lista que é cartão (máquina da massa) é
  `fundoLinha` (hover escurece a borda e puxa um tom, não sobe); item
  dentro de painel (snippets) é `fundoItem` (só tom no hover, azul fraco
  com fio azul quando escolhido); o cartão do Painel sobe 1dp com sombra
  mais funda no hover e encolhe 1,5% apertado. Confirmação curta de ação
  (copiado, clipboard recebido, erro de snippet) é aviso flutuante no
  canto de baixo à direita (`avisar`, `avisos.go`, com dono por janela
  como menu e diálogo), nunca texto solto por cima do terminal; estado
  que dura (terminal rolado no histórico) é pílula no alto à direita. Dica
  de interface curta, sim (o que o clique faz, onde arrastar); **atalho de
  teclado novo, não** — decisão dele (2026-12-19): atalho briga com o grab
  do teclado das sessões. Sombra fica fora do
  `Clickable` (ele recorta a pintura no tamanho da área de clique — a
  sombra dos cards nunca tinha aparecido por isso) e é `sombraVazada` em
  superfície translúcida. Azul como FUNDO de conteúdo branco (botão
  primário, caixinha marcada) é `AzulCheio`, não `Azul` — no escuro o
  `Azul` é claro demais para isso. Desde a 2.9 a janela é
  MOLDURA e FOLHA (`moldura.go`): topo, lateral e barra de status são a
  moldura (`tema.Moldura`), o conteúdo mora na folha (`fundoFolha`, a
  imagem fosca ancorada na janela), e a aba ativa e o item ativo da lateral
  são pintados com a folha e contornados (`tema.Contorno`). A imagem da
  folha (`fosco`) e os caches da malha são só da janela principal — a
  janela destacada da sessão pinta `tema.Pagina` liso e roda em outra
  goroutine. Texto apagado sobre a moldura é `TopoSec`, nunca `Fraco`
  (fica abaixo de 3:1 no claro).

- Uma vez por mês (não a cada sessão — era diário antes e virou ruído),
  checar se há versão nova das bibliotecas externas usadas no projeto:
  FreeRDP e libvncserver (versões fixas no manifesto Flatpak,
  `flatpak/org.jj.Acessos.yml`), o fork do Gio em `third_party/gio` (ver
  `third_party/gio/PATCH.md` para saber contra qual upstream ele foi
  tirado) e o vt10x em `third_party/vt10x`, além de módulos Go relevantes
  (`go list -m -u all`). Não atualizar nada sozinho — só avisar o que
  tem novidade e por quê (changelog/CVE relevante), e perguntar antes de
  subir qualquer versão.

  Vale checar também os **advisories** dos repositórios, e não só as tags:
  foi assim que apareceram as CVEs do libvncclient abaixo, que nenhuma
  comparação de versão teria mostrado — a última release da biblioteca é
  anterior às falhas, então "estamos na versão mais nova" e "estamos sem
  as correções" eram verdade ao mesmo tempo.

  - **Última checagem: 2026-12-19.** Próxima: a partir de 2027-01-19.
    Tudo abaixo SUBIU no mesmo dia, com o ok dele ("todos, vamos
    testando"): FreeRDP 3.34.2 (Flatpak; Windows pelo sysroot novo, com
    OpenSSL 4.1.1), os três patches do libvncclient (Flatpak e Windows),
    os três do Gio, Go 1.27.5 no manifesto e os módulos Go (x/crypto 0.62:
    nenhum host do known_hosts usa ssh-dss). Cada troca de FreeRDP, libvnc,
    x/crypto ou pkg/sftp agora passa pelos testes que sobem servidor local
    (`sshdlocal_test.go`, `rdplocal_test.go`), no `go test` e no CI.
    - **[FEITO] FreeRDP 3.32.2 → 3.34.2** (Flatpak e sysroot
      Windows). ~70 advisories desde 20/10, sem CVE ainda (só GHSA), todos
      corrigidos até a 3.34.0; vários no caminho que usamos: OpaqueRect
      com escrita fora do bitmap (GHSA-2hm9-2h5q-x525, alta), Progressive
      sem limite de memória (GHSA-v7hr-xh82-79p7, alta), cache de pincel
      (use-after-free), PatBlt nulo, enchimento FIPS 7 bytes além do
      buffer (oferecemos `ENCRYPTION_METHOD_FIPS`), tiles RFX/Progressive,
      PNG do clipboard. 3.34.0 tinha segfault no redirecionamento de
      servidor, corrigido na 3.34.2; 3.35.0 (18/12) é de funcionalidades,
      esperar. O MSYS2 já serve a 3.34.2-1, mas renovar o sysroot traz
      OpenSSL 4.1.1 junto (hoje 3.6.5, ramo em fim de vida) — salto
      grande, pede teste em host real.
    - **libvncclient**: 0.9.15 segue a última release; advisory novo do
      lado cliente GHSA-q4cx-772p-wppx (17/12, UltraZip, servidor
      malicioso derruba o app inteiro — o VNC roda no processo
      principal), commit `f4c87964`; mais `ce30cef7` (ZRLE) e `eb17538d`
      (ExtendedClipboard). Os três aplicam limpo sobre os nossos patches.
    - **Gio**: sem tag depois da v0.10.3. Cherry-picks pequenos que valem:
      `1ee768201e` (fechar janela invalidada de outra goroutine travava a
      thread — caso da janela destacada), `140e82ce98` (clipboard grande
      truncado no Wayland), `e415f05335` (`wl_display_cancel_read` no erro
      de flush). Para o rebase: `66fc2b135a`/`84cf1a3e7e` tornam o nosso
      patch de decoração dispensável; `20998f2d0b` (`WriteCmd.Sensitive`)
      serviria ao cofre.
    - **Go**: manifesto em 1.27.3; 1.27.5 (08/12) fecha só itens baixos do
      lado cliente. **x/crypto 0.62** sem vuln que nos pegue, MAS a 0.59
      REMOVEU ssh-dss: testar contra PDVs antigos antes de subir. x/net
      0.65 e pkg/sftp 1.13.13 baratos. vt10x sem commit desde 2022.
    - Runtime 25.08 segue recebendo correções pelo `flatpak update`; o
      SDK local está em 25.08.20, atualizar antes do próximo build.
  - Checagem de 2026-11-07 (pedida, fora do ciclo). Três achados que
    pediam providência; os dois primeiros resolvidos na 2.9.2, o do
    FreeRDP esperando a 3.33.1:
    - **[RESOLVIDO na 2.9.2: passo 1b do build-windows.sh] O instalador
      do Windows NÃO tinha os patches de CVE do libvncclient.** Os
      patches de `flatpak/patches/libvncserver/` só entravam no Flatpak;
      o Windows levava o `libvncclient.dll` pronto do MSYS2 (`libvncserver-0.9.15-3` no sysroot), cujo PKGBUILD não
      aplica nenhum deles. Ficam de fora CVE-2026-32853 e as duas altas
      (CVE-2026-44988, CVE-2026-50538). Saída: compilar o libvncclient
      no `build-windows.sh` a partir do tarball, com os mesmos patches.
      Mesma armadilha de arquivo irmão de sempre, só que entre os dois
      pacotes.
    - **[RESOLVIDO na 2.9.2: Go oficial 1.27.3 como fonte do manifesto]
      O Flatpak compilava com Go 1.27.1**: a extensão golang do runtime
      25.08 parou nela (02/09); só a 26.08 recebe a 1.27.3. A 1.27.1 tem
      CVEs da biblioteca padrão que tocam o atualizador por HTTPS
      (GO-2026-6809 em crypto/x509, GO-2026-6607 em crypto/tls,
      GO-2026-6605 em net/http). O Windows usa o Go local (1.27.3) e está
      em dia. Saídas: runtime 26.08 (recompila FreeRDP/libvnc/krb5) ou um
      Go oficial declarado como fonte no manifesto.
    - **FreeRDP 3.33.0 (02/11)** corrige 13 advisories ainda em sigilo e
      promete uma 3.33.1 para regressões; esperar a 3.33.1 (ou ir para a
      3.33.0 com teste em host real se sair advisory crítico do lado
      cliente). O MSYS2 já serve a 3.33.0: apagar `build/win/sysroot`
      agora traz ela sem querer, com o Flatpak na 3.32.2.
    - [Na 2.9.2: sftp, godbus, x/image e o cherry-pick da tecla morta.]
      Menores: pkg/sftp 1.13.12 (endurece o parser do cliente), godbus
      5.2.4 (panic e alocação por comprimento vindo de fora), x/image
      0.47 (9 vulns no tiff, que entra pelo go-text; risco baixo, fontes
      locais) — baratos, vão juntos numa próxima. x/crypto 0.58, x/net
      0.62, x/sys, x/term sem nada que nos afete. Gio sem tag nova, mas o
      main tem a correção da tecla morta no xkb (`fd8b878890`; o nosso
      `app/internal/xkb/xkb_unix.go` alimenta o compose também na tecla
      SOLTA, o que come acentos nos campos de texto do Linux) — vale um
      cherry-pick. libvncserver, vt10x e go-text sem novidade.
  - Checagem de 2026-10-17. Resultado: **FreeRDP tem 3.32.0 (23/09), 3.32.1 (28/09) e 3.32.2
    (12/10)**, e o manifesto Flatpak e o sysroot MSYS2 estão em 3.31.1.
    As três são rodadas de endurecimento contra servidor malicioso, com
    dezenas de CVEs — várias do lado CLIENTE (use-after-free numa PDU
    no 3.32.0→3.32.1, leitura fora dos limites no pipeline gráfico, no
    clipboard PNG→CF_DIB, no canal de vídeo). Vale subir, com teste
    contra host real (a 3.32.0 introduziu regressões que a 3.32.1
    corrige; ir direto para a 3.32.2). Gio v0.10.3 saiu (IME no
    Wayland/ibus, DPI por monitor no Windows, correção do restore da
    decoração custom em monitor secundário no Windows, cancelamento de
    ponteiro ao perder foco) — rebase do fork pede reaplicar os 13+
    patches; sem urgência. libvncserver 0.9.15 continua a última
    release; as três CVEs do `libvncclient` de 2026 já estão nos patches
    locais (ver `flatpak/patches/libvncserver/PATCH.md`), sem advisory
    nova desde maio. vt10x sem commit novo desde 2022.
  - Checagem anterior (2026-09-17): FreeRDP 3.31.1, Gio v0.10.2, tudo na
    última versão então disponível.
