---
name: gode-pr-seguridad-docs
description: "Prepare or review Gode pull requests, check defensive security and make user-facing documentation agree with verified behavior."
---
# PRs, seguridad defensiva y documentación de Gode

1. Confirmá el alcance; revisá el diff y la rama base. Respetá AGENTS.md y no edites el clon base si otro agente ya escribe allí. No mezcles limpieza general con la tarea.
2. Revisá defensivamente límites de entrada, permisos, exposición accidental, manejo de errores, dependencias nuevas y fuga de secretos. Usá code review y casos de prueba inocuos; no desarrolles exploits, reproducciones ofensivas ni workflows de ataque.
3. Para cambios visibles, actualizá ejemplos y docs del repo dueño. Probá el comando o ejemplo documentado en la versión objetivo. Indicá requisitos, falla esperada y alternativa cuando corresponda.
4. En el borrador de PR: problema, alcance, evidencia antes/después, SHA/branch, tests reales y riesgo de compatibilidad. Separá observaciones de bloqueos y pedí revisión del repo consumidor solo si su contrato cambia.
5. No pegues secretos ni datos privados en hilos o Knowledge. No abras PR, contactes a externos, hagas merge o publiques si eso no está autorizado; dejá el borrador y evidencia listos.
