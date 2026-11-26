#!/usr/bin/env bash
#
# Ejecutor interno compartido de los datos de ejemplo. Use dev-seed-en.sh o dev-seed-es.sh.
#
# Uso interno. Los accesos públicos son dev-seed-en.sh y dev-seed-es.sh, o los servicios Compose equivalentes.
#
# El segundo **es el mismo guion, dentro de un contenedor**: `dev.yml` monta lo que necesita y corre
# este archivo, así que no hay dos formas de sembrar que puedan separarse (docs/ambientes.md, 3.3).
#
# Qué hace:
#
#   1. Exige que el ejecutor versionado haya completado el esquema.
#   2. Aplica `backend/migrations/v1.0.0_dev_${IDIOMA}.sql`: **once cuentas y 29 tickets** con su historia, incluidos los de Desarrollo,
#      sus escalados, sus comentarios, sus adjuntos y **sus resúmenes de demostración**.
#   3. Copia los archivos de los adjuntos (`config/seed/en/` o `config/seed/es/`) a `_files/`, en la carpeta de su ticket.
#
# **Es de desarrollo y borra**: los tickets que hubiera —también los que hayas creado probando—, **todas
# las cuentas** salvo las once de ejemplo y los adjuntos que no sean la marca. Deja el entorno exactamente
# como dice el seeder, que es lo que hace que se pueda volver a él después de trastear o de correr las
# pruebas; así no sobreviven cuentas `solicitante-…` o `ad-alta-…` de pasadas anteriores.
#
# **Las once cuentas entran con `123123123`** (decisión del responsable, 2026-09-25): en desarrollo se
# entra y se sale muchas veces al día, y una contraseña que se escribe con una mano es lo que hace que
# probar no dé pereza. **Cumple la política del producto** (ocho caracteres como mínimo), así que el
# seeder no se salta ninguna regla. Las pruebas de interfaz **no usan estas cuentas**: crean las suyas
# con la contraseña que fija `tests/e2e/ayudas.ts`.
#
set -euo pipefail

IDIOMA="${1:-}"
if [ "$IDIOMA" != "en" ] && [ "$IDIOMA" != "es" ]; then
    echo "Uso interno: $0 en|es" >&2
    exit 2
fi

PROYECTO="$(cd "$(dirname "$0")/.." && pwd)"
COMPOSE="$PROYECTO/dev.yml"
ENV="$PROYECTO/config/env/dev.env"

valor() {
    sed -n "s/^$1=//p" "$ENV" | head -1
}

USUARIO="$(valor POSTGRES_USER)"
BASE="$(valor POSTGRES_DB)"
PUERTO="$(valor PGPORT)"

if [ -z "$USUARIO" ] || [ -z "$BASE" ] || [ -z "$PUERTO" ]; then
    echo "Faltan POSTGRES_USER, POSTGRES_DB o PGPORT en $ENV." >&2
    exit 1
fi

# Cómo se habla con la base. **Es el único punto que cambia entre los dos caminos**, y la siembra es
# la misma en los dos: esquema, ejemplos y adjuntos.
#
#   - **Dentro del contenedor del seeder** (`docker compose -f dev.yml run --rm seed-en|seed-es`), que es la
#     forma que vale igual en Linux, macOS y Windows: el `psql` de la propia imagen habla con la base
#     por la red del entorno. No hay docker dentro y no hace falta; la espera a la base la hace el
#     `depends_on` con su comprobación de salud. El contenedor avisa de que es este camino con la
#     marca `SEED_EN_CONTENEDOR=1` (dev.yml).
#   - **Fuera de los contenedores** (Linux y macOS, `./scripts/dev-seed-en.sh` o
#     `./scripts/dev-seed-es.sh`): no se da por hecho que
#     la máquina tenga `psql` —el proyecto no lo pide, y la máquina de este proyecto lo tiene y no se
#     usa—, así que se entra al contenedor de la base con `docker compose exec`.
if [ "${SEED_EN_CONTENEDOR:-}" = "1" ]; then
    psql() {
        # `command` salta la función: sin él, esta llamada se llamaría a sí misma.
        PGPASSWORD="${POSTGRES_PASSWORD:-}" PGOPTIONS='-c client_min_messages=warning' \
            command psql -v ON_ERROR_STOP=1 -h "${POSTGRES_HOST:-database}" \
            -U "$USUARIO" -d "$BASE" -p "$PUERTO" "$@"
    }
else
    if ! docker compose -f "$COMPOSE" ps --status running --format '{{.Service}}' | grep -qx database; then
        echo "La base no está levantada: levántala con «docker compose -f dev.yml up -d»." >&2
        exit 1
    fi

    docker compose -f "$COMPOSE" run --rm migrate

    # Los avisos de «la tabla ya existe» son lo normal al volver a aplicar el esquema, así que se
    # callan; **los errores no**: `ON_ERROR_STOP` corta en el primero y el guion se para con él.
    psql() {
        docker compose -f "$COMPOSE" exec -T -e PGOPTIONS='-c client_min_messages=warning' database \
            psql -v ON_ERROR_STOP=1 -U "$USUARIO" -d "$BASE" -p "$PUERTO" "$@"
    }
fi

echo "AVISO: se recrean todos los tickets, categorías, todas las cuentas y adjuntos de desarrollo (salvo la marca)."
echo "La configuración se conserva si la instalación está sellada; si no, se completa y sella una demo local con IA local de ejemplo."
echo "1/3  Esquema versionado verificado."

echo "2/3  Aplicando los datos de ejemplo…"
psql -q -o /dev/null <"$PROYECTO/backend/migrations/v1.0.0_dev_${IDIOMA}.sql"

echo "3/3  Copiando los adjuntos…"

# Los adjuntos de desarrollo que quedaran de antes no sirven para nada: el seeder ha borrado sus
# tickets, así que sus archivos serían huérfanos. **La marca no se toca** (el logo de la instalación
# no es un adjunto) y `.gitkeep` tampoco.
find "$PROYECTO/_files" -mindepth 1 -maxdepth 1 ! -name '.gitkeep' ! -name 'brand' -exec rm -rf {} +

# Y se copian los del ejemplo. Se pregunta a la base **cuáles y dónde**, que es lo que garantiza que
# el archivo y su fila digan lo mismo: el nombre original es el del archivo del repositorio y la ruta
# es la que espera la fila.
copiados=0
while IFS='|' read -r original guardado; do
    origen="$PROYECTO/config/seed/$IDIOMA/$original"
    destino="$PROYECTO/_files/$guardado"
    if [ ! -f "$origen" ]; then
        echo "Falta $origen para el adjunto «$original» del seeder." >&2
        exit 1
    fi
    mkdir -p "$(dirname "$destino")"
    cp -f "$origen" "$destino"
    copiados=$((copiados + 1))
done < <(psql -At -F'|' -c "SELECT filename, stored_name FROM ticket_attachments ORDER BY id")

echo
# Se cuentan **las cuentas de ejemplo**, no todas: el entorno puede tener además las de las pruebas de
# interfaz (`e2e-…`), que no son parte del juego de datos.
echo "Listo: $(psql -At -c "SELECT count(*) FROM users WHERE lower(email) LIKE '%@demo.com' AND lower(email) NOT LIKE 'e2e-%'") cuentas, $(psql -At -c 'SELECT count(*) FROM tickets') tickets y $copiados adjuntos."

# **Las subcategorías son parte del juego**: seis, y ningún ticket de una categoría con subcategorías
# activas puede quedarse sin la suya. La base garantiza que la subcategoría es de la categoría; aquí se
# comprueba además que no falte ninguna, que es la regla que decide el servicio.
SUBCATEGORIAS_ESPERADAS=6
SUBCATEGORIAS="$(psql -At -c 'SELECT count(*) FROM ticket_subcategories')"
SIN_SUBCATEGORIA="$(psql -At -c "
    SELECT count(*) FROM tickets t
    JOIN ticket_categories c ON c.id = t.category_id
    WHERE t.subcategory_id IS NULL
      AND EXISTS (SELECT 1 FROM ticket_subcategories s WHERE s.category_id = c.id AND s.active)")"
if [ "$SUBCATEGORIAS" -ne "$SUBCATEGORIAS_ESPERADAS" ] || [ "$SIN_SUBCATEGORIA" -ne 0 ]; then
    echo "Subcategorías incoherentes: hay $SUBCATEGORIAS y $SIN_SUBCATEGORIA tickets sin la suya." >&2
    exit 1
fi
echo "Subcategorías: $SUBCATEGORIAS, y ningún ticket obligado se queda sin ella."

# **Los resúmenes de demostración son parte del juego**: sin ellos la bandeja nace con guiones y
# dependería de que alguien descargue un modelo y espere horas. El número es fijo porque el juego de
# datos también lo es: 29 principales (25 Incidente y 4 Desarrollo) y 7 internos, dos campos por cada
# uno y la variante interna de cada principal (docs/ambientes.md, sección 3.3).
RESUMENES_ESPERADOS=122
RESUMENES_LISTOS="$(psql -At -c "SELECT count(*) FROM ai_insights WHERE state = 'listo'")"
if [ "$RESUMENES_LISTOS" -ne "$RESUMENES_ESPERADOS" ]; then
    echo "Faltan resúmenes de demostración: hay $RESUMENES_LISTOS y se esperaban $RESUMENES_ESPERADOS." >&2
    exit 1
fi
echo "Resúmenes de demostración: $RESUMENES_LISTOS campos listos."
# **No se repiten las cuentas aquí**: la tabla con el nombre, el correo, el rol y la contraseña de las
# once está en el `README.md`, en «Probarlo en local (desarrollo)».
echo "Listo. Las once cuentas de ejemplo —con su rol y su contraseña— están en la tabla del README."
