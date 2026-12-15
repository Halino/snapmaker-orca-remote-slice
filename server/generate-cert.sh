#!/bin/sh
set -eu
umask 077
case "${1:-}" in
    server)
        case "${2:-}" in
            ''|*[!0-9.]*) echo "Usage: sh generate-cert.sh server <IPv4>" >&2; exit 2 ;;
        esac
        usage=serverAuth; name="IP:$2" ;;
    client) usage=clientAuth; name='DNS:orca-u1-client' ;;
    *) echo "Usage: sh generate-cert.sh server <IPv4> | client" >&2; exit 2 ;;
esac
test ! -e "$1.key" && test ! -e "$1.crt" || { echo "Refusing to overwrite $1 credentials" >&2; exit 1; }
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -days 730 \
    -subj "/CN=orca-u1-$1" -addext "subjectAltName=$name" \
    -addext "basicConstraints=critical,CA:FALSE" -addext "extendedKeyUsage=$usage" \
    -addext "keyUsage=critical,digitalSignature" -keyout "$1.key" -out "$1.crt"
