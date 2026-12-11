---
name: gode-contratos-releases
description: "Review cross-repository compatibility, coordinate public contract changes and prepare a Gode release without publishing."
---
# Contratos entre repos y releases de Gode

1. Empezá por el mapa de Knowledge. Confirmá productores y consumidores con manifiestos, usos y tests; no infieras dependencias por el nombre del repositorio.
2. Describí el contrato anterior/nuevo: tipos, API, formato, errores, flags, versión y compatibilidad. Si cambia salida o comportamiento observable, probá un consumidor real con un fixture pequeño, incluyendo el caso incompatible.
3. Coordiná quién cambia cada repo, en qué rama o worktree y cuál SHA o versión necesita el consumidor. Evitá paquetes de cambios no relacionados. Registrá orden de integración y qué pasa si solo se actualiza un lado.
4. Prepará notas de cambio, ejemplos, criterio de versionado según el repo y rollback. Si hay ruptura, incluí instrucciones de migración verificadas. No inventes números de versión ni tags.
5. Diferenciá build, artefacto, integración, despliegue y publicación. No crees tags, publiques paquetes, merges ni despliegues salvo autorización específica. Si algo quedó bloqueado, indicá condición habilitante y prueba pendiente.
