# Plan de diseño — Analítica con IA (DeepSeek) + ArangoDB para el Dashboard Admin

> **Estado:** propuesta para revisión. No se ha escrito código de producción.
> **Autor:** preparado con Claude Code · **Fecha:** 2026-08-07
> **Objetivo:** enriquecer el dashboard admin con analítica de grafo (ArangoDB) y
> analítica narrativa/conversacional (DeepSeek), **sin reescribir** el dashboard SQL actual.

---

## 1. Principio rector

Cada motor para lo que es bueno. No migrar nada que ya funcione bien.

| Tipo de pregunta | Motor correcto | Estado actual |
|---|---|---|
| Agregados numéricos (contar, sumar, promediar) | **PostgreSQL** | Ya implementado en `dashboard_srv.go`. **Se mantiene.** |
| Relaciones encadenadas (redes, caminos) | **ArangoDB** | Infra lista (`patients` + `referred`), infrautilizada |
| Interpretación en lenguaje natural | **DeepSeek** | Cliente listo (`deepseek.Client`), solo usado en el chatbot |

**Regla:** el dashboard SQL de `GetStats()` queda intacto. Todo lo nuevo se construye **alrededor**, en endpoints separados. Cada fase aporta valor por sí sola y es reversible.

---

## 2. Estado actual (línea base)

### Dashboard hoy
`dashboardService.GetStats()` — [internal/core/services/dashboard_srv.go](../internal/core/services/dashboard_srv.go) — agrega 6 bloques vía SQL/GORM:

1. `appointRepo.GetSummary()` — resumen de citas
2. `appointRepo.GetToday()` — citas de hoy
3. `appointRepo.GetMonthlyCancellations()` — cancelaciones del mes
4. `appointRepo.GetTopPatients(5)` — top 5 pacientes
5. `payRepo.GetMonthlyIncome()` — ingresos mensuales
6. `payRepo.GetRecent(5)` — últimos 5 pagos

Se expone en `GET /api/v1/admin/dashboard/...` vía [dashboard_hdl.go](../internal/adapters/handler/dashboard_hdl.go).

### Grafo hoy
- Base `dental_graph`, colecciones `patients` (vértices) y `referred` (aristas). Ver [client.go](../internal/adapters/arangodb/client.go).
- Repo con 4 operaciones — [referral_repo.go](../internal/adapters/arangodb/referral_repo.go):
  - `SyncPatient`, `LinkReferral` (escritura, disparadas al agendar en [appointment_srv.go:295-308](../internal/core/services/appointment_srv.go#L295-L308))
  - `GetPatientReferralStatus` (usada por el chatbot, [chat_srv.go:436](../internal/core/services/chat_srv.go#L436))
  - `TopReferrers` (ranking de **referidos directos**, 1 nivel)
- **Limitación clave:** hoy solo se cuenta el **primer nivel** de referidos. El poder del grafo (traversal multinivel) no se explota.

### DeepSeek hoy
- Cliente en [deepseek/client.go](../internal/adapters/deepseek/client.go) con:
  - `Chat(systemPrompt string, messages []Message) (string, error)`
  - `ChatWithTools(...)` — tool-calling ya funcionando en el chatbot
- Modo simulación si falta `DEEPSEEK_API_KEY` (degrada con gracia).

---

## 3. Arquitectura propuesta (3 capas)

```
                    ┌─────────────────────────────────────────┐
                    │        Dashboard Admin (Next.js)         │
                    └─────────────────────────────────────────┘
                          │            │              │
         ┌────────────────┘            │              └────────────────┐
         ▼                             ▼                               ▼
 GET /dashboard/stats        GET /admin/referrals/network     POST /admin/insights
 (SQL — SIN CAMBIOS)         (Arango — traversal grafo)       (DeepSeek — narrativa)
         │                             │                               │
         ▼                             ▼                               ▼
   PostgreSQL                     ArangoDB                        DeepSeek API
 (agregados duros)          (redes de referidos)            (interpreta stats ya
                                                              calculadas por SQL+Arango)
```

Punto crítico de seguridad: **DeepSeek NUNCA consulta la BD directamente.** Recibe datos ya calculados y agregados por Postgres/Arango. Nunca genera SQL/AQL libre que se ejecute. Esto elimina inyección y consultas destructivas.

---

## 4. Features propuestos (detalle)

### FASE 1 — Red de referidos multinivel (ArangoDB)

**Qué resuelve:** hoy `TopReferrers` cuenta solo referidos directos. Un paciente que trajo 2 personas, y cada una trajo 5, hoy figura con "2". En realidad generó una red de 12.

**Endpoint nuevo:** `GET /api/v1/admin/referrals/network?depth=5&limit=10`

**AQL propuesta (embajadores por red completa):**
```aql
FOR referrer IN patients
  LET network_size = LENGTH(
    FOR v IN 1..@depth OUTBOUND referrer._id referred
      RETURN DISTINCT v._key
  )
  FILTER network_size > 0
  SORT network_size DESC
  LIMIT @limit
  RETURN {
    document_number: referrer.document_number,
    name:            referrer.name,
    direct:          LENGTH(FOR e IN referred FILTER e._from == referrer._id RETURN 1),
    network_total:   network_size
  }
```

**Contrato de respuesta:**
```json
{
  "ambassadors": [
    { "document_number": "1032...", "name": "María", "direct": 3, "network_total": 11 }
  ],
  "generated_at": "2026-08-07T10:00:00Z"
}
```

**Cambios de código:**
- `ports.ReferralGraphRepository`: nuevo método `ReferralNetwork(depth, limit int) ([]domain.Ambassador, error)`
- `arangoReferralRepo`: implementar la AQL de arriba
- Nuevo dominio `domain.Ambassador`
- `referral_srv.go` + `referral_hdl.go`: exponer el endpoint

**Riesgos / mitigaciones:**
- Traversal costoso con muchos datos → limitar `depth` (máx 6), añadir índice persistente sobre `referred._from` y `referred._to`.
- Ciclos en el grafo → `DISTINCT` + `OUTBOUND` de Arango los maneja; validar con datos de prueba.

**Widget frontend:** tarjeta "Embajadores de la clínica" con `network_total` vs `direct`.

---

### FASE 2 — Valor económico del referidor (Arango + SQL, cruce)

**Qué resuelve:** el KPI que de verdad importa al dueño: *"¿cuánto dinero ha generado la red de cada referidor?"*

**Estrategia (híbrida, respetando el principio rector):**
1. Arango devuelve las cédulas de la red de cada embajador (traversal).
2. Postgres suma los pagos de esas cédulas (`SELECT SUM(amount) ... WHERE document_number IN (...)`).
3. El servicio Go combina ambos.

**Endpoint:** `GET /api/v1/admin/referrals/value?limit=10`
```json
{ "ambassadors": [
  { "name": "María", "network_total": 11, "revenue_generated": 2300000 }
] }
```

**Nota:** NO se hace el cruce dentro de Arango (no tiene los pagos) ni dentro de Postgres (no tiene la red). El servicio Go orquesta. Esto es exactamente "cada motor para lo suyo".

---

### FASE 3 — Resumen ejecutivo con IA (DeepSeek) ⭐ mayor ROI, menor riesgo

**Qué resuelve:** el dueño no lee tablas. La IA convierte las métricas en un párrafo accionable.

**Endpoint:** `POST /api/v1/admin/insights/summary` (sin body, o con `{ "period": "month" }`)

**Flujo:**
1. Llamar internamente a `GetStats()` (ya existe) + red de referidos (Fase 1).
2. Serializar esos números a un bloque de texto compacto.
3. `deepseekClient.Chat(systemPrompt, [userMsg])` con un system prompt tipo:
   > *"Eres analista de una clínica dental. Recibes métricas en JSON. Devuelve máx. 4 frases: 1 de estado general, 1 de lo positivo, 1 de alerta, 1 de acción recomendada. Español, tono profesional, sin inventar datos que no estén en el JSON."*
4. Devolver el texto + las métricas crudas (para que el front muestre ambos).

**Contrato:**
```json
{
  "narrative": "Los ingresos subieron 12% ($4.2M) frente al mes pasado...",
  "raw": { "...": "las stats que ya calculas" },
  "model": "deepseek-chat",
  "generated_at": "2026-08-07T10:00:00Z"
}
```

**Riesgos / mitigaciones:**
- **Alucinación:** system prompt estricto ("no inventes datos fuera del JSON") + mostrar siempre las cifras crudas al lado.
- **Costo de tokens:** cachear el resumen (regenerar máx. 1 vez/hora o bajo demanda con botón "Actualizar"). Ver §6.
- **Latencia:** DeepSeek tarda ~0.3–1.5s (visto en tus logs). Generar async o con spinner; no bloquear la carga del dashboard.
- **Fallo de API:** si DeepSeek falla, el dashboard muestra las métricas sin narrativa (degradación con gracia, igual que el modo simulación actual).

---

### FASE 4 — Chat analítico "pregúntale a tus datos" (DeepSeek tool-calling)

**Qué resuelve:** el admin escribe *"¿cuántos pacientes nuevos trajo el top referidor este mes?"* y obtiene la respuesta.

**Diseño SEGURO (no genera SQL libre):**
- Se define un catálogo cerrado de "herramientas" (funciones Go pre-escritas y parametrizadas), reusando el patrón de `ChatWithTools` que ya funciona en [chat_srv.go](../internal/core/services/chat_srv.go).
- Ejemplos de tools: `get_income(month)`, `get_top_ambassadors(limit)`, `get_cancellations(month)`, `count_new_patients(period)`.
- DeepSeek **solo elige cuál** llamar y con qué parámetros. La ejecución es 100% código nuestro sobre queries pre-aprobadas.

**Endpoint:** `POST /api/v1/admin/insights/ask` con `{ "question": "..." }`

**Por qué NO "texto → SQL libre":** riesgo de inyección, consultas que tumban la BD, y respuestas inventadas. El catálogo cerrado da el 90% del valor con 10% del riesgo.

**Complejidad:** la más alta de las 4. Recomendado **solo** después de validar Fases 1 y 3.

---

## 5. Roadmap incremental

| Fase | Esfuerzo | Riesgo | Valor | Orden sugerido |
|---|---|---|---|---|
| 3 — Resumen ejecutivo IA | Bajo | Bajo | Alto | **1º** (mejor ROI) |
| 1 — Red multinivel | Medio | Bajo | Alto | **2º** |
| 2 — Valor económico | Medio | Medio | Muy alto | **3º** |
| 4 — Chat analítico | Alto | Medio | Alto | **4º** (opcional) |

Cada fase es un PR independiente, desplegable solo, sin tocar `GetStats()`.

> Nota: se puede arrancar por Fase 3 (IA sobre las stats que YA existen) sin depender de Fase 1.

---

## 6. Consideraciones transversales

### Rendimiento
- Índices Arango sobre `referred._from` y `referred._to` antes de Fase 1.
- Cachear resultados de grafo y de IA (TTL 15–60 min) — evita recomputar en cada carga del dashboard.

### Costo DeepSeek
- Solo las Fases 3 y 4 consumen tokens.
- Cache + botón "Regenerar" en vez de auto-llamar en cada visita.
- El resumen ejecutivo son ~500 tokens de entrada / ~150 de salida → costo marginal.

### Seguridad
- Todos los endpoints nuevos van bajo el middleware admin existente (JWT `type: access`).
- DeepSeek nunca ve datos personales sensibles innecesarios: enviar métricas agregadas, no listas de pacientes con datos de contacto.
- Cumplir el principio: la IA no ejecuta consultas, solo interpreta resultados.

### Degradación con gracia
- Si Arango está caído → el dashboard SQL sigue funcionando (ya es así, es opcional).
- Si DeepSeek falla → se muestran las métricas sin narrativa.

### Observabilidad
- Loguear latencia y fallos de cada llamada a DeepSeek (ya hay patrón de log en el cliente).

---

## 7. Decisiones abiertas (para tu revisión)

1. **¿Empezamos por Fase 3 (IA) o Fase 1 (grafo)?** Recomiendo Fase 3 por ROI, pero Fase 1 desbloquea datos más ricos para la IA después.
2. **¿Profundidad máxima del traversal?** Propongo `depth=5` con tope duro de 6.
3. **¿Cache: en memoria (simple) o tabla en Postgres (persistente)?** Para empezar, en memoria basta.
4. **¿El resumen ejecutivo se genera on-demand (botón) o al cargar el dashboard?** Recomiendo on-demand para controlar costos.
5. **Datos de prueba:** ¿cargamos un grafo de referidos de ejemplo para validar las AQL sin usar datos reales?

---

## 8. Qué NO haremos (anti-objetivos)

- ❌ Reescribir el dashboard SQL en AQL. Postgres es correcto para agregados.
- ❌ Dejar que la IA genere y ejecute SQL/AQL arbitrario.
- ❌ Duplicar en Arango datos que ya viven bien en Postgres (citas, pagos).
- ❌ Bloquear la carga del dashboard esperando a la IA.

---

_Fin del plan. Pendiente tu selección de fase inicial y respuestas a §7 para comenzar la implementación._
