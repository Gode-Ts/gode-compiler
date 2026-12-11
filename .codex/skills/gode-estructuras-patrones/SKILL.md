---
name: gode-estructuras-patrones
description: "Choose and measure data structures, algorithms and design patterns for Gode compiler, runtime and GoPress hot paths and stable boundaries."
---
# Estructuras, patrones y rendimiento en Gode

1. Medí primero el costo: tamaño/distribución de entradas, frecuencia de operaciones, tiempo y asignaciones. Reportá fixture realista, versiones y métricas antes/después; una mejora de microbenchmark no prueba una mejora end-to-end.
2. Elegí estructuras por el acceso real: maps para búsquedas, slices para recorridos densos, conjuntos/bitsets para universo acotado, colas de prioridad para orden dinámico. Para dependencias dirigidas, verificá ciclos y si hace falta determinismo; no dependas del orden de iteración de un map.
3. Reservá interning, arenas o cachés para hotspots medidos. Definí identidad, vida útil, invalidación, consumo máximo y concurrencia antes de agregarlos. Probá entradas vacías, repetidas y grandes; para concurrencia agregá pruebas de carrera según las herramientas del repo.
4. Elegí patrones por la frontera: adapter para integrar contratos distintos, strategy para variación real, visitor para recorridos de nodos, pipeline para etapas con invariantes claras. Preferí funciones o tipos concretos hasta tener más de una necesidad. No agregues abstracciones por anticipado.
5. Mantené el contrato público estable: orden determinista, errores consistentes y semántica observable. Reportá complejidad temporal y espacial del camino modificado, límites y criterio para revertir.

## Principios de diseño: SOLID, KISS, POO, DRY y YAGNI
- Usá SOLID para evaluar cambios reales: un motivo de cambio claro (SRP); extensiones en fronteras estables (OCP); implementaciones sustituibles por contrato (LSP); interfaces pequeñas para consumidores concretos (ISP); composición con dependencias inyectadas solo donde haga falta (DIP). No metas clases ni contenedores de inyección de dependencias por cumplir una lista.
- Aplicá KISS y YAGNI primero: elegí la solución más simple que pase los casos reales. Con DRY, extraé conocimiento o una regla de dominio repetida; no unifiques coincidencias accidentales. Aceptá duplicación temporal cuando la abstracción mezcle responsabilidades.
- En TypeScript/JavaScript encapsulá invariantes y preferí composición a herencia profunda; usá clases solo si aclaran identidad, estado o contrato. En Go, estructuras y funciones concretas primero; interfaces pequeñas del lado consumidor en fronteras efectivas. Evitá trasladar jerarquías de POO a Go por costumbre.
- En la revisión compará una implementación directa con la abstracción propuesta. Documentá costo, variaciones reales, dependencias y la prueba que protege la decisión.
