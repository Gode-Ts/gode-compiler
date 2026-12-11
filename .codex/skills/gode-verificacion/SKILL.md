---
name: gode-verificacion
description: "Reproduce failures, add regression coverage, and verify behavior in the Gode compiler, runtime, server, framework, sites or documentation."
---
# Verificación y depuración de Gode

1. Confirmá repositorio, rama y SHA. Leé AGENTS.md y buscá los comandos reales en README, manifiestos y CI. No adivines gestor, versión o script.
2. Para un fallo, registrá entrada, esperado, observado, versión y punto de falla. Reducí a un fixture determinista sin secretos ni datos productivos. Separá un fallo preexistente de una regresión de tu cambio.
3. Probá por frontera: compilador (salida/diagnóstico con fixture); runtime (comportamiento y error); servidor/GoPress (contrato de API o comportamiento del handler); landing/docs (build, enlaces y ejemplos en la versión que realmente documentan).
4. Usá el menor test que pruebe la hipótesis y agregá regresión en el consumidor solo si la frontera cambió. Ejecutá la prueba enfocada y luego los checks afectados del repo, sin disparar pipelines pagos o externos sin autorización.
5. Entregá SHA, comandos y resultados exactos. Marcá separado lo que no corriste y por qué. No presentes mocks o logs aislados como validación end-to-end.
