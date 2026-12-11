---
name: gode-ingenieria-compiladores
description: "Design or review parser, AST, semantic analysis, IR, code generation and diagnostics changes in Gode, including compiler-runtime boundaries."
---
# Ingeniería de compiladores en Gode

- Identificá la fase real que controla el comportamiento: tokenización, parsing, análisis, lowering, optimización, emisión o enlace con el runtime. No presupongas que el repositorio tiene todas esas fases. Seguí el fixture de entrada hasta la salida ejecutada.
- Al modificar gramática, revisá precedencia/asociatividad, recuperación ante errores, fuentes y spans. Usá fixtures mínimos y una prueba negativa que confirme ubicación y mensaje útiles. No actualices snapshots masivamente para ocultar regresiones.
- Al transformar una representación, explicitá invariantes antes y después: bindings, tipos, orden de efectos y evaluación, control de flujo y semántica de errores. Usá visitor o transformación pura solo si aclara el recorrido y preserva datos de origen.
- Para cambios en salida o runtime, documentá el contrato: tipos/valores, convención de llamadas si aplica, representación de errores y compatibilidad entre versiones. Validá compilador y consumidor juntos con un ejemplo que ejecute el artefacto generado.
- Compará resultados con una referencia estable o con un fixture explícito, según la semántica real. Usá generación acotada de entradas inocuas cuando aporte cobertura de invariantes; reproducí con seed/versiones. No afirmes equivalencia por comparar texto si importa la ejecución.
