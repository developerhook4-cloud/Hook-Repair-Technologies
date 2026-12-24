# Política de seguridad

## Versiones con soporte

Solo se corrige la versión desplegada, que es la de la rama `main`.

## Cómo reportar una vulnerabilidad

No abras un issue ni un pull request: el repositorio es público.

Usa el reporte privado de GitHub: pestaña **Security** y luego **Report a
vulnerability**. Incluye los pasos para reproducirla, el impacto y la versión o el
commit. No pruebes contra producción ni con datos de otras personas; levanta la
aplicación en local con las instrucciones del `README.md`.

## Qué revisa el CI

Cada pull request y cada push a `main` corren `gitleaks`, `govulncheck`, `gosec` y
CodeQL. Un hallazgo de los tres primeros impide el despliegue. Los controles y los plazos de
corrección están en `docs/SEGURIDAD.md`.
