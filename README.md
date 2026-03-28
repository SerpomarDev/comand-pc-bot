# Comand PC Bot

Agente estilo CodeAct escrito en Go. El LLM (Google Gemini) razona sobre una tarea y expresa sus acciones como bloques de código ejecutable (Go o bash). El agente ejecuta ese código, devuelve la salida al modelo y repite el ciclo hasta completar la tarea.

---

## Qué hace el agente

En lugar de invocar esquemas JSON predefinidos, el LLM escribe **código real** — fragmentos de Go o comandos de shell — como mecanismo de acción. El ejecutor corre el código en un subproceso aislado, captura stdout/stderr/exit-code y devuelve el resultado como observación. El ciclo continúa (hasta 10 iteraciones) hasta que el LLM produce una respuesta en texto plano sin bloque de código, lo que señala la finalización.

Casos de uso incluidos de serie:
- Renombrar o mover archivos en lote
- Buscar patrones en archivos
- Transformar contenido JSON / YAML
- Ejecutar pipelines de shell arbitrarios
- Obtener datos de endpoints HTTP y procesarlos

---

## Cómo compilar

```bash
go build -o agent.exe ./...
```

Requiere Go 1.22+.

---

## Cómo ejecutar

Crea un archivo `.env` en la raíz del proyecto con tu clave de API:

```
GEMINI_API_KEY=AIza...
```

O expórtala como variable de entorno. En PowerShell:

```powershell
$env:GEMINI_API_KEY = "AIza..."
.\agent.exe
```

Luego abre **http://localhost:8080** en el navegador.

El puerto se puede cambiar con la variable de entorno `PORT`.

---

## Ejemplo de sesión

Escribe una tarea en la interfaz web (o usa Ctrl+Enter para enviar):

```
renombra todos los archivos .txt en ./data a .md
```

La UI muestra cada paso en tiempo real:

1. **Iteración** — iteración actual / máximo con barra de progreso
2. **Código generado** — el fragmento Go o bash que escribió el LLM
3. **Observación** — stdout/stderr/exit-code de la ejecución
4. **Respuesta final** — conclusión en texto plano al terminar el ciclo

---

## Decisiones de diseño

El proyecto evita deliberadamente dependencias externas (sin LangChain, sin frameworks) para mantener la mecánica transparente. La API de Gemini (`gemini-2.5-flash-lite`) se llama a través del paquete estándar `net/http` con un payload JSON construido a mano. Los fragmentos Go se ejecutan inyectando una plantilla que predefine todas las funciones de herramienta, escribiendo el fuente combinado en un directorio `os.MkdirTemp` y ejecutando `go run` — un enfoque simple pero efectivo que permite al LLM usar la librería estándar de Go completa. Los bloques bash se escriben a un archivo `.bat` temporal y se ejecutan con `cmd.exe /C` en Windows, evitando problemas de escapado de rutas. El historial completo de la conversación se mantiene en memoria y se envía en cada llamada a la API, dando al LLM contexto total sin necesidad de un vector store. La salida de error siempre se reenvía al LLM para que pueda autocorregirse en lugar de fallar silenciosamente.
