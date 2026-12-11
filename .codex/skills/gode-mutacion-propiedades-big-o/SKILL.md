---
name: gode-mutacion-propiedades-big-o
description: "Improve Gode test strength with scoped mutation testing, property tests and explicit time/space complexity checks for algorithms."
---
# Mutación, propiedades y Big O

## Mutación dirigida
- Usá la herramienta del repositorio si existe; para TS/JS evaluá Stryker solo si está aprobado, y para Go seguí la herramienta documentada. No instales herramientas ni dispares CI pago sin autorización. Si no hay runner aprobado, podés evaluar mutaciones inocuas manuales en un worktree temporal; revertí cada mutación.
- Corré primero el baseline reproducible. Limitá a funciones críticas y un conjunto pequeño de mutantes: invertir comparador, cambiar un límite, retirar un caso normal o alterar un retorno inocuo. No reproduzcas vulnerabilidades ni conectes pruebas a producción.
- Registrá mutante eliminado, sobreviviente, equivalente, timeout o error. Un mutante sobreviviente puede revelar falta de una aserción, no necesariamente un bug. Si parece equivalente, justificá; no infles el score excluyendo sobrevivientes sin evidencia.
- Preferí el test de regresión que valida el contrato público; no escribas tests que solo fijan detalles internos para matar mutantes. No conviertas un primer score en un gate global.

## Propiedades y Big O
- Para parser, transformaciones o runtime: identificá una propiedad observable, generá entradas válidas y casos límite con seed, y reducí el fallo a un fixture pequeño. No presupongas que round-trip, orden o idempotencia aplican si el contrato no lo exige.
- Nombrá las variables del costo (n tokens, v nodos, e aristas, d profundidad). Reportá peor caso y costo de memoria por separado; diferenciá promedio, amortizado y peor caso de operaciones sobre mapas o cachés. Ejemplo orientativo: recorrer un grafo con listas de adyacencia cuesta O(v + e); ordenar n elementos suele costar O(n log n).
- Contrastá complejidad teórica con mediciones a varios tamaños, asignaciones y entradas adversas inocuas. No uses un tiempo puntual como prueba de complejidad asintótica ni ejecuciones largas sin límite.
