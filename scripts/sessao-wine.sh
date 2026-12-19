#!/bin/sh
# Processo da sessão (RDP/VNC) pelo acessos.exe do scripts/build-windows.sh
# (build/win/dist), no Wine, para os testes locais conferirem o FreeRDP, o
# OpenSSL e o libvncclient que vão no instalador:
#
#   ACESSOS_TESTE_SESSAO=$PWD/scripts/sessao-wine.sh \
#       go test -count=1 -run 'RDPLocal|VNCLocal' -v ./cmd/acessos/ 2>&1 \
#       | grep -E -- '^(---|ok)|LEGACY provider'
#
# "LEGACY provider failed to load" no log é o OpenSSL sem MD4/RC4, ou seja,
# sem NTLM (ver cmd/acessos/ossl_windows.go): tem de não aparecer.
#
# Prefixo próprio (não o ~/.wine nem o build/win/wine do Inno Setup) e sem
# tela: o processo da sessão não abre janela. Na primeira vez, prepare o
# prefixo antes (WINEPREFIX=... wineboot -u), senão a partida do Wine
# passa do prazo do aperto de mão.
raiz=$(cd "$(dirname "$0")/.." && pwd)
export WINEPREFIX="${WINEPREFIX:-$HOME/.cache/acessos-wine-teste}" WINEDEBUG=-all
unset DISPLAY WAYLAND_DISPLAY
exec wine "$raiz/build/win/dist/acessos.exe" "$@"
