#!/bin/sh
# Processo da sessão (RDP/VNC) rodando de DENTRO do Flatpak montado pelo
# ./build.sh (build/dir), para os testes locais conferirem o FreeRDP e o
# libvncclient que vão no pacote:
#
#   ACESSOS_TESTE_SESSAO=$PWD/scripts/sessao-flatpak.sh \
#       go test -count=1 -run 'RDPLocal|VNCLocal' -v ./cmd/acessos/
#
# O canal com o teste é TCP em 127.0.0.1, que o Flatpak alcança porque o
# app tem --share=network.
raiz=$(cd "$(dirname "$0")/.." && pwd)
exec flatpak-builder --run "$raiz/build/dir" "$raiz/flatpak/org.jj.Acessos.yml" /app/bin/acessos "$@"
