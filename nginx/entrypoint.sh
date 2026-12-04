#!/bin/sh
# Gera um certificado self-signed automaticamente se não existir nenhum.
# Assim o nginx sobe mesmo sem domínio/Let's Encrypt configurado (útil em
# homologação). Em produção com domínio real, o certbot gera o certificado
# válido e este script não interfere.
set -e

# O nginx:alpine não traz openssl; instala na hora (imagem efêmera).
if ! command -v openssl >/dev/null 2>&1; then
  apk add --no-cache openssl >/dev/null 2>&1
fi

CERT_DOMAIN="${CERT_DOMAIN:-pracas.intelligate.com.br}"
CERT_DIR="/etc/letsencrypt/live/$CERT_DOMAIN"
CERT="$CERT_DIR/fullchain.pem"
KEY="$CERT_DIR/privkey.pem"

if [ ! -f "$CERT" ] || [ ! -f "$KEY" ]; then
  echo "[entrypoint] certificado não encontrado, gerando self-signed para $CERT_DOMAIN"
  mkdir -p "$CERT_DIR"
  openssl req -x509 -nodes -days 365 -newkey rsa:2048 \
    -keyout "$KEY" -out "$CERT" \
    -subj "/C=BR/ST=SaoPaulo/L=SaoPaulo/O=ChamadaPracas/CN=$CERT_DOMAIN" \
    -addext "subjectAltName=DNS:$CERT_DOMAIN" >/dev/null 2>&1
  chmod 644 "$CERT" "$KEY"
fi

exec nginx -g "daemon off;"