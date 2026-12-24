# Hook Repair (Go + HTML/CSS/JS)



## Correr en local

```bash
cp .env.example .env      # llena MYSQL_URL y SEED_ADMIN_PASSWORD
go run .
# http://localhost:8080  →  admin@hookrepair.com / SEED_ADMIN_PASSWORD
```

Al arrancar, `db.EnsureSchema()` crea las tablas que falten y aplica las migraciones
pendientes. El esquema completo está en `db/schema.sql`.

## Pruebas

Requiere **Go 1.27.5** o más nuevo (es la versión de `go.mod`; con `GOTOOLCHAIN=auto`
Go la descarga solo).

Las pruebas unitarias corren sin nada extra. Las de integración usan MySQL y se
saltan si no está `HOOK_TEST_MYSQL`; crean y borran su propia base `hook_test_*`.

```bash
# MySQL de pruebas en Docker (puerto 33306 para no chocar con el de desarrollo)
docker run -d --name hr-mysql -e MYSQL_ROOT_PASSWORD=root -p 33306:3306 mysql:8.4

HOOK_TEST_MYSQL='root:root@tcp(127.0.0.1:33306)/' go test ./... -count=1
```

Las de integración tardan ~3-4 min. CI (GitHub Actions, `.github/workflows/ci.yml`)
corre lo mismo en cada pull request y en cada push a `main`: `gofmt`, `go vet`,
`go build` y `go test` contra un MySQL 8.4.

Las pruebas de JS del front (`tests/js/`, fuera de `static/` para que no se sirvan
al público) usan `node:test`, sin dependencias; requieren Node 20 o más nuevo.
CI también las corre.

```bash
node --test tests/js/*.test.js
```

### Cobertura

Las pruebas de integración viven en el paquete raíz y ejercitan `handlers`, `models`
y `db`, así que `go test -cover` por paquete engaña: hay que medir con `-coverpkg`.

```bash
HOOK_TEST_MYSQL='root:root@tcp(127.0.0.1:33306)/' go test ./... -count=1 -coverpkg=./... -coverprofile=cover.out
go tool cover -func=cover.out | tail -1      # total
go tool cover -html=cover.out                # detalle por línea
```

CI hace lo mismo, publica el total en el resumen del job y falla si baja de
`COVERAGE_MIN` (en `.github/workflows/ci.yml`). Cuando la cobertura suba, sube el
umbral. `cover.out` está en `.gitignore`.

### Seguridad en CI

El job `security` corre `gitleaks` (todo el historial), `govulncheck` y `gosec`, con versiones
fijas; si alguno falla, no se despliega. CodeQL va aparte, en `codeql.yml`. En local, con
`gosec` descargado de sus releases:

```bash
go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...
gosec -quiet -severity=medium -confidence=medium -exclude=G202 ./...
```

Un falso positivo de `gosec` se marca en la línea con `// #nosec <regla> -- <motivo>`. Las
actions van fijas por SHA; Dependabot propone las actualizaciones cada semana. Cómo reportar
una vulnerabilidad: `SECURITY.md`.

### Caché y límites HTTP

- La CSP no permite estilos ni scripts en línea: un `style=""` en el HTML no se aplica. Los
  valores calculados en JS se ponen con `element.style`.
- Páginas HTML y `/api` responden `Cache-Control: no-store`.
- Las plantillas piden los archivos de `/static` con `?v=<build>` (helper
  `{{asset "/static/..."}}`); el build es `RAILWAY_GIT_COMMIT_SHA` (8 primeros
  caracteres), `BUILD_ID` o la hora de arranque. Con `?v=` el archivo se sirve
  `public, max-age=31536000, immutable`; sin versión, `max-age=3600`.
- `/static` y `/api` se comprimen con gzip si el cliente lo acepta (fuentes e
  imágenes ya comprimidas se excluyen).
- El cuerpo de cualquier petición se limita a 1 MiB (413 si lo supera).
- El servidor usa timeouts (lectura de encabezados 5 s, lectura 15 s, escritura
  30 s, inactividad 120 s) y se apaga ordenadamente con SIGINT/SIGTERM.
- Un archivo de `/static` que no existe responde 404 (no redirige a `/`).

Para medir los listados por HTTP local con 20 000 productos y 100 000 movimientos,
ejecuta `TestPaginationScale` con la misma configuración de MySQL.

```bash
HOOK_TEST_MYSQL='root:root@tcp(127.0.0.1:33306)/' HOOK_TEST_PAGINATION_SCALE=1 go test . -run '^TestPaginationScale$' -count=1 -v
```

La prueba `TestPoolAfterIdle` comprueba que el pool retire una conexión ociosa
y abra otra tras 10 minutos sin tráfico. Define `HOOK_TEST_POOL_IDLE_DSN`
con el DSN de la instancia que quieras comprobar y ejecuta el comando siguiente.
La prueba solo consulta el identificador de la conexión. Con `-v` se pueden
revisar también los mensajes del driver.

```bash
go test ./db -run '^TestPoolAfterIdle$' -count=1 -v -timeout 12m
```

## Respuestas de la API

Los listados de inventario, configuración y organizaciones devuelven `{items, total}`.
`total` cuenta las filas que coinciden con los filtros antes de paginar. `page`
empieza en 1. `pageSize` vale 50 por defecto y se limita a 200. Usa `q` para
buscar, `sort=name` para ordenar en ascendente o `sort=-name` para descendente.
Los campos de orden dependen del listado. En los recursos con estado activo,
`active=true` y `active=false` filtran el listado en el servidor.

`/api/:orgId/products/options` admite la misma paginación y devuelve `id`, `name`
e `isSerialized` para los selectores. Los IMEI de un producto se consultan en
`/api/:orgId/products/:id`. `/api/:orgId/inventory/movements` acepta `productId`
y `/api/:orgId/goods-receipts` acepta `purchaseOrderId`.
`/api/:orgId/roles/permissions` devuelve los códigos de permiso en el mismo
formato paginado.

Las mutaciones de recursos devuelven `{id, message}` con 201 al crear o 200 al
actualizar, cambiar estado o eliminar. Usa GET para consultar el recurso completo.
La API de sesión devuelve `{user}` (o `{twoFactor}`, si falta el segundo paso) al iniciar o consultar la sesión y 204 al cerrarla.
Los errores de la API usan `application/problem+json` con `type`, `title`, `status` y
`detail`. El título y el detalle están en español.

## Railway

- Variables del servicio: `MYSQL_URL=${{MySQL.MYSQL_URL}}`, `SESSION_SECRET`,
  `TOTP_ENC_KEY` (ver *Verificación en dos pasos*),
  `COOKIE_SECURE=true` y, la primera vez, `SEED_ADMIN_PASSWORD`.
- `TRUSTED_PROXIES` (recomendada en Railway): lista separada por comas de
  CIDR o IP del proxy que se interpone (p. ej. `100.64.0.0/10,10.0.0.0/8`).
  De ahí se cree `X-Forwarded-For` (IP real del cliente, que usa el límite de
  login) y `X-Forwarded-Host`. Vacía = no se confía en nadie: se usa la IP de la
  conexión y nadie puede falsear la suya, pero tras Railway todos los clientes
  compartirían la IP del proxy; en producción se avisa en el log al arrancar.
- Railway detecta `go.mod` y compila solo. `PORT` lo pone Railway.
- Despliegue continuo: cada push a `main` se despliega solo, pero Railway
  espera a que el CI de GitHub (`test`) pase (*Wait for CI*). Si el CI falla,
  no se despliega.
- La configuración del servicio vive en `.railway/railway.py` (Infrastructure
  as Code): rama, Wait for CI, Railpack y healthcheck (`GET /health`; un deploy
  que no responde no reemplaza al que está en línea). Las variables no se
  manejan ahí. Para cambiarla: `pip install -r .railway/requirements.txt`, editar el archivo,
  `railway config plan` para ver el cambio y `railway config apply`.
- La base MySQL no tiene acceso público. Para consultarla o cargar el catálogo
  SEPOMEX se abre un túnel con `railway connect MySQL --tunnel-only` (requiere
  una llave SSH registrada con `railway ssh keys add`).

## Estructura

```
main.go                 rutas (páginas + API)
auth/                   sesión (gorilla/sessions)
cmd/                    herramientas de línea de comandos (catálogo SEPOMEX, restablecer 2FA)
db/                     conexión a MySQL y esquema (schema.sql)
models/                 consultas SQL por módulo (auth, catálogos, CRM, inventario)
handlers/               páginas, API y middlewares (permisos, organización)
templates/<sección>/    HTML (partials, auth, settings, inventory, organizations…)
static/js/<sección>/    JS de cada página; static/js/core/ = API, UI y layout
static/css/<sección>/    CSS de cada página (misma estructura que templates/)
```

## Base de datos

Tablas: `organizations`, `roles`, `users`, `categories`, `brands`,
`device_models`, `repair_services`, `customers`, `suppliers`, `products`,
`product_models`, `product_serials`, `inventory_movements`, `purchase_orders`,
`purchase_order_lines`, `goods_receipts`, `goods_receipt_lines`.

Los IDs son `BIGINT AUTO_INCREMENT`. El UPC de cada producto se arma al crearlo:
`4` + `1` si lleva IMEI / `0` si no + el id con 10 dígitos (ej. `400000000001`).

**Eliminar** no borra la fila: llena `deleted_at`, el registro deja de aparecer y
su nombre (o email) se puede volver a usar. Así las órdenes y movimientos viejos
conservan su historial. Si la base se creó con una versión anterior, al arrancar
la app agrega sola las columnas nuevas (`db/schema.go → migrate`).

## Reglas de validación

- Teléfonos: solo números (se aceptan `+`, espacios, guiones y paréntesis), máximo 15 dígitos.
- Contraseñas nuevas: mínimo 12 caracteres (máximo 72 bytes) y que no estén en `models/common_passwords.txt`. Las ya guardadas siguen sirviendo.
- El correo y la contraseña propios solo se cambian en Configuración → Perfil, con la contraseña actual.
- Clientes con "Requiere facturar": RFC (12 o 13 caracteres, formato SAT), régimen fiscal y uso de CFDI obligatorios.
- Roles: deben tener al menos un permiso; uno con usuarios asignados no se puede eliminar.
- Siempre queda al menos un administrador activo (rol con `Users.Update` y `Roles.Update`) por organización.
- Cada organización tiene los roles Administrador, Gerente, Técnico y Cajero (se crean solos al arrancar si faltan).

## Estilos

CSS escrito a mano, sin frameworks ni compilación (igual que Avante):

```
static/css/base.css              tipografías, colores (variables :root), reset y estilos de texto
static/css/partials/             navbar, menú lateral, estructura, encabezado de listas, campos
static/css/core/ui.css           componentes de static/js/core/ui.js (botones, modales, tablas…)
static/css/<sección>/<pág>.css   lo propio de cada template (auth/login.css, settings/roles.css…)
```

Cada página carga `base.css`, los `partials/`, `core/ui.css` y su propio archivo
(se asigna en `handlers/pages.go → pageStyles`). Los colores están en variables
(`--brand`, `--dark-1`, `--gray-200`…) en `base.css`.

## API

Todo bajo `/api`: `/api/auth/*`, `/api/organizations…` y, por organización,
`/api/{orgId}/roles|users|categories|brands|models|services|clients|suppliers|products|inventory/movements|purchase-orders|goods-receipts`.
Permisos con formato `Módulo.Acción` (`Inventory.View`, `Customers.Update`, …).
El login deja una cookie de sesión HttpOnly (`hook_session`; en HTTPS, `__Host-hook_session`).
La sesión se cierra tras 8 horas sin actividad y, en todo caso, a los 7 días.
Cerrar sesión, cambiar la contraseña o el email, desactivar o eliminar a un usuario invalida
todas sus cookies ya emitidas (`users.session_version`). Las peticiones POST/PUT/PATCH/DELETE
a `/api/*` y `POST /logout` deben traer `Origin` (o `Referer`) del mismo host; si no, 403.
`GET /logout` ya no cierra sesión: salir es `POST /logout` o `POST /api/auth/logout`.
En producción (Railway o `APP_ENV=production`) la cookie es siempre `Secure` y se envía HSTS.

### Verificación en dos pasos

Códigos TOTP (RFC 6238) de una app como Google Authenticator. Es obligatoria para los
administradores y para la organización de plataforma, que la configuran al entrar; para los
demás es opcional, en Configuración → Perfil.

- `TOTP_ENC_KEY` cifra los secretos. Son 32 bytes en base64 (`openssl rand -base64 32`). En
  producción es obligatoria: sin ella la app no arranca. Guárdala también fuera de Railway: si
  se pierde o cambia, hay que restablecer la verificación de todas las cuentas. En local, sin
  ella la verificación no se pide ni se puede activar.
- Con la contraseña correcta, `POST /api/auth/login` responde `{twoFactor: "code"}` o
  `{twoFactor: "setup"}` y no abre sesión. Siguen `POST /api/auth/2fa/verify` con `{code}`, o
  `/2fa/setup` y `/2fa/confirm` con `{code}`. El paso del código caduca a los 5 minutos y el
  alta a los 15.
- Cada código sirve una vez. Tras 5 códigos incorrectos desde la misma IP (10 en total) la
  cuenta espera hasta 15 minutos.
- Al activarla se entregan 10 códigos de respaldo de un solo uso; en la base solo queda su SHA-256.
- Si alguien pierde su teléfono y sus códigos, un administrador la restablece al editar al
  empleado, o la plataforma desde Organizaciones. Si nadie puede entrar:
  `go run ./cmd/reset-2fa correo@ejemplo.com`, con las mismas variables de MySQL que la app.

### Bitácora

`audit_log` guarda quién entró, qué cambió y cuándo; se consulta en
`GET /api/:orgId/audit` (`entity` filtra por tipo de registro) y en
Configuración → Organización → Bitácora, con el permiso `Audit.View`.

- Cada cambio y su registro van en la misma transacción: si la bitácora falla, el cambio se revierte.
  Para registrar una acción nueva usa `recordAudit` (`models/audit.go`) dentro de `withTx`.
- Nunca guarda contraseñas: solo anota que cambiaron. Un intento de entrar con un correo
  desconocido se registra sin el texto escrito y solo lo ve la plataforma.
- Un taller ve los cambios que hizo la plataforma en su organización, sin la IP de quien los hizo.
- No hay ruta para editarla ni borrarla, y no se depura sola.

### Bajas de marcas y registros duplicados

`GET /api/{orgId}/brands/{id}/delete-impact` devuelve `{modelCount}`. El conteo
incluye los modelos activos e inactivos que se eliminarían. Para comprobarlo al
confirmar, la interfaz envía `DELETE /api/{orgId}/brands/{id}?modelCount=N`.
Si la cantidad cambió, la API devuelve `409` y conserva la marca y sus modelos.

Al crear o cambiar la identidad de un contacto, la combinación de nombre y
correo electrónico del proveedor, o de nombre y teléfono principal normalizado
del cliente, debe ser única en la organización. Los registros inactivos cuentan
para esta validación y las bajas lógicas liberan la combinación. Una coincidencia
devuelve `409`.
### Recepción de órdenes de compra

En `POST /api/{orgId}/goods-receipts`, omitir `lines` o enviar `lines: null`
recibe todo lo pendiente si ya no quedan piezas serializadas por recibir.
Con un arreglo `lines`, los renglones omitidos reciben cero. Cada renglón
incluido lleva su `purchaseOrderLineId`. Omitir su `receivedQuantity` o enviar
`null` toma el pendiente de ese renglón. Las piezas serializadas requieren un
IMEI en `serials` por unidad recibida. Una recepción de cero unidades devuelve `400`.

Eliminar un producto o proveedor asociado a una orden abierta devuelve `409`.
Para esta regla, una orden se cierra al quedar Recibida o Cancelada. Recibir una
orden con un producto eliminado devuelve `409`. Una orden cancelada conserva
su estado de pago, incluso al solicitar la cancelación y un cambio de pago juntos.
