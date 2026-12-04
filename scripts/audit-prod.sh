#!/bin/bash
# Auditoria de segurança da configuração de produção.
# Não imprime valores de segredos — apenas OK/WARN/FAIL e o tamanho.
#
# Uso (no servidor, na raiz do projeto):
#   ./scripts/audit-prod.sh

set -uo pipefail

ENV_FILE=".env.production"
COMPOSE_FILE="docker-compose.prod.yml"
DOMAIN="${CERT_DOMAIN:-pracas.intelligate.com.br}"

FAILS=0
WARNS=0

ok()   { echo "OK   $*"; }
warn() { echo "WARN $*"; WARNS=$((WARNS + 1)); }
fail() { echo "FAIL $*"; FAILS=$((FAILS + 1)); }

get_var() {
    grep -E "^$1=" "$ENV_FILE" 2>/dev/null | tail -1 | cut -d= -f2-
}

check_secret() {
    local name=$1 min=$2
    local val
    val=$(get_var "$name")
    if [[ -z "$val" ]]; then
        fail "$name: ausente"
        return
    fi
    if [[ "$val" == CHANGE_ME* || "$val" == *change-me* || "$val" == *COLE_AQUI* ]]; then
        fail "$name: placeholder não definido"
        return
    fi
    case "${val,,}" in
        postgres|password|senha|123456|admin|chamada|pracas|dev|test|root)
            fail "$name: valor fraco conhecido"
            return
            ;;
    esac
    local len=${#val}
    if (( len < min )); then
        fail "$name: $len caracteres (mínimo $min)"
    else
        ok "$name: $len caracteres"
    fi
}

echo "== Arquivo =="
if [[ ! -f "$ENV_FILE" ]]; then
    fail "$ENV_FILE não encontrado"
    echo
    echo "Resumo: $FAILS falha(s), $WARNS aviso(s)"
    exit 1
fi
ok "$ENV_FILE encontrado"

perms=$(stat -c '%a' "$ENV_FILE" 2>/dev/null || echo "?")
if [[ "$perms" == "600" || "$perms" == "640" ]]; then
    ok "permissões do $ENV_FILE: $perms"
else
    warn "permissões do $ENV_FILE: $perms (recomendado 600)"
fi

echo
echo "== Segredos =="
check_secret POSTGRES_PASSWORD 24
check_secret JWT_SECRET 32
check_secret METRICS_TOKEN 24
check_secret ALERTMANAGER_SMTP_PASSWORD 8

echo
echo "== Configuração =="
env_val=$(get_var ENV)
if [[ "$env_val" == "production" ]]; then ok "ENV=production"; else fail "ENV=$env_val (esperado production)"; fi

rate_disabled=$(get_var LOGIN_RATE_LIMIT_DISABLED)
if [[ "$rate_disabled" == "true" ]]; then fail "LOGIN_RATE_LIMIT_DISABLED=true (rate limit desligado)"; else ok "rate limit de login ativo"; fi

cors=$(get_var CORS_ALLOWED_ORIGINS)
if [[ -z "$cors" ]]; then
    fail "CORS_ALLOWED_ORIGINS ausente"
elif [[ "$cors" == *"*"* ]]; then
    fail "CORS_ALLOWED_ORIGINS contém curinga (*)"
elif [[ "$cors" == *localhost* ]]; then
    warn "CORS_ALLOWED_ORIGINS contém localhost"
else
    ok "CORS_ALLOWED_ORIGINS configurado"
fi

cert_domain=$(get_var CERT_DOMAIN)
if [[ -n "$cert_domain" ]]; then ok "CERT_DOMAIN=$cert_domain"; else warn "CERT_DOMAIN ausente"; fi

echo
echo "== Containers =="
if command -v docker >/dev/null 2>&1; then
    ps_out=$(docker compose -f "$COMPOSE_FILE" --env-file "$ENV_FILE" ps 2>/dev/null || true)
    if [[ -z "$ps_out" ]]; then
        warn "não foi possível listar os containers"
    else
        if echo "$ps_out" | grep -qiE 'Restarting|unhealthy|Exit'; then
            fail "há container em Restarting/unhealthy/Exit"
            echo "$ps_out" | grep -iE 'Restarting|unhealthy|Exit' | sed 's/^/     /'
        else
            ok "containers sem Restarting/unhealthy"
        fi
    fi
else
    warn "docker não encontrado"
fi

echo
echo "== Certificado =="
if command -v openssl >/dev/null 2>&1; then
    issuer=$(echo | openssl s_client -servername "$DOMAIN" -connect "$DOMAIN:443" 2>/dev/null \
        | openssl x509 -noout -issuer 2>/dev/null || true)
    if [[ "$issuer" == *"Let's Encrypt"* ]]; then
        ok "certificado Let's Encrypt"
    elif [[ -n "$issuer" ]]; then
        fail "certificado não é Let's Encrypt: $issuer"
    else
        fail "não foi possível ler o certificado"
    fi
else
    warn "openssl não encontrado"
fi

echo
echo "== Endpoints =="
health=$(curl -fsk -o /dev/null -w '%{http_code}' "https://$DOMAIN/health" 2>/dev/null || echo "000")
ready=$(curl -fsk -o /dev/null -w '%{http_code}' "https://$DOMAIN/ready" 2>/dev/null || echo "000")
metrics=$(curl -sk -o /dev/null -w '%{http_code}' "https://$DOMAIN/metrics" 2>/dev/null || echo "000")

[[ "$health" == "200" ]] && ok "/health 200" || fail "/health $health"
[[ "$ready" == "200" ]] && ok "/ready 200" || fail "/ready $ready"
if [[ "$metrics" == "401" ]]; then
    ok "/metrics protegido (401 sem token)"
elif [[ "$metrics" == "200" ]]; then
    warn "/metrics acessível sem token (defina METRICS_TOKEN)"
else
    warn "/metrics respondeu $metrics"
fi

echo
echo "Resumo: $FAILS falha(s), $WARNS aviso(s)"
[[ $FAILS -eq 0 ]]
