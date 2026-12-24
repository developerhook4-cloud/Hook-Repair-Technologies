# Controles de seguridad

Cómo se protege Hook Repair y qué reglas sigue el equipo. La referencia es OWASP ASVS 5.0,
niveles 1 y 2. Si cambias un control, cambia también este documento.

## Acceso

- Solo hay una forma de entrar: correo y contraseña y, si la cuenta la tiene, el código de
  la verificación en dos pasos (TOTP o código de respaldo).
- La verificación en dos pasos es obligatoria para los administradores y para la organización
  de plataforma; para los demás es opcional.
- Contraseñas nuevas: de 12 caracteres a 72 bytes, sin reglas de composición ni caducidad. Se
  rechazan las de `models/common_passwords.txt`, que incluye las derivadas del nombre de la
  aplicación. Agrega ahí cualquier palabra propia de la empresa que convenga prohibir.
- Se guardan con bcrypt, costo 12.
- No hay recuperación por correo. Quien olvida su contraseña la pide a un administrador, que
  debe confirmar en persona o por llamada a un número conocido quién la pide. Lo mismo vale
  para restablecer la verificación en dos pasos. Cambiar la contraseña no quita los dos pasos.

### Límite de intentos

Fallos permitidos cada 15 minutos; al llegar al tope se responde 429 y nadie queda bloqueado
de forma permanente.

| Paso | Por cuenta e IP | Por cuenta | Por IP |
|---|---|---|---|
| Contraseña | 5 | 50 | 20 |
| Código de dos pasos | 5 | 10 | 20 |

El tope por cuenta de la contraseña es alto a propósito, para que nadie pueda dejar fuera a
otra persona fallando con su correo. Los contadores viven en memoria: se reinician con cada
despliegue y suponen una sola réplica.

## Sesiones

- Cookie firmada (HMAC), `HttpOnly`, `SameSite=Lax` y, en producción, `Secure` con prefijo
  `__Host-`.
- Se cierra tras 8 horas sin actividad, que cubren un turno del taller, y a los 7 días como máximo.
- Se permiten varias sesiones a la vez, sin tope. Salir las cierra todas. También las cierran
  cambiar la contraseña o los dos pasos (salvo la actual), desactivar la cuenta o darla de baja.
- Un administrador cierra las sesiones de alguien cambiándole la contraseña, restableciendo sus
  dos pasos o desactivándolo.

## Permisos

- Cada ruta exige un permiso (`Área.Acción`) en el servidor; el menú solo oculta lo que no se
  puede usar. La lista está en `models/permissions.go` y la asignación por ruta, en `main.go`.
- Cada registro pertenece a una organización. Toda consulta filtra por la organización de la
  ruta, que debe ser la del usuario. Solo la plataforma administra otras organizaciones.
- Nadie puede dar un permiso que no tiene, y siempre queda un administrador activo.
- Los campos que no se aceptan (organización, versión de sesiones, plataforma) no existen en las
  estructuras que leen el cuerpo de la petición.

## Validación y límites

- El servidor valida todo; el navegador solo ayuda. Las reglas están en el `README.md` y en las
  funciones `validate` de `models/`.
- Cuerpo de hasta 1 MiB, páginas de hasta 200 registros y tiempos máximos en el servidor HTTP.
- Las operaciones más costosas son bcrypt (la frena el límite de intentos) y las búsquedas
  (paginadas). La API no recibe archivos ni llama a servicios externos.
- Los cambios de inventario, órdenes, usuarios y roles van en transacciones con bloqueo.

## Datos

| Nivel | Datos | Protección |
|---|---|---|
| Secreto | Contraseñas, secretos TOTP, códigos de respaldo, claves del servidor | Hash o cifrado; nunca en respuestas, registros ni bitácora |
| Personal | Nombres, teléfonos, correos, direcciones y RFC de clientes y empleados | Permiso por área, aislamiento por organización, `Cache-Control: no-store` |
| Interno | Inventario, costos, proveedores, órdenes, bitácora | Permiso por área y aislamiento por organización |
| Público | Archivos de `/static` | Ninguna |

El navegador solo guarda si el menú está plegado (`localStorage`).

## Claves y criptografía

| Uso | Algoritmo | Clave | Si se filtra o se pierde |
|---|---|---|---|
| Firma de sesiones y del reto de dos pasos | HMAC-SHA-256 | `SESSION_SECRET`, 32 caracteres o más | Cambiarla cierra todas las sesiones |
| Cifrado de secretos TOTP | AES-256-GCM, ligado a la cuenta | `TOTP_ENC_KEY`, 32 bytes | Cambiarla obliga a todos a darse de alta otra vez |
| Códigos de un solo uso | HMAC-SHA-1 (RFC 6238) | Secreto de 160 bits por cuenta | Restablecer los dos pasos de la cuenta |
| Contraseñas | bcrypt, costo 12 | No aplica | Restablecerlas |
| Códigos de respaldo | SHA-256 de 120 bits aleatorios | No aplica | Generar otros |

Las claves viven en las variables de Railway; solo las ve quien administra el proyecto. Se
cambian cuando alguien con acceso deja el equipo o ante cualquier sospecha. Guarda una copia de
`TOTP_ENC_KEY` en un gestor de contraseñas.

## Comunicaciones

- Navegador con Railway: HTTPS, con HSTS de un año. Railway termina TLS.
- Aplicación con MySQL: red privada de Railway. No uses `MYSQL_PUBLIC_URL` en producción: esa
  conexión sale a internet sin TLS.
- La aplicación no hace otras conexiones salientes.

## Registros

| Registro | Contenido | Dónde | Quién lo lee |
|---|---|---|---|
| Bitácora | Accesos, fallos de acceso y cambios: quién, qué, cuándo (UTC) y desde qué IP | Tabla `audit_log` | Permiso `Audit.View` |
| Aplicación | Peticiones, errores inesperados y accesos denegados con el id del usuario | Salida estándar, en Railway | Equipo de desarrollo |

Ninguno guarda contraseñas, códigos ni cookies.

## Dependencias

Go está en `go.mod` y `go.sum`; Font Awesome es la única librería del navegador y se sirve desde
`static/vendor`. El CI bloquea vulnerabilidades conocidas que el código alcance.

| Severidad | Plazo para corregir |
|---|---|
| Crítica o alta | 7 días |
| Media | 30 días |
| Baja, o que el código no alcanza | 90 días |
| Actualizaciones normales | Cada mes, con los PR de Dependabot |
