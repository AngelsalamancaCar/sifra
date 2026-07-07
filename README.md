# Sifra

Planificador de presupuesto mensual local, en el navegador, respaldado por SQLite. El nombre viene de *ṣifr* —el cero árabe, raíz de «cifra»—: tus cifras, en orden y en privado. Sin llamadas a APIs de IA: la app genera paquetes de prompt en Markdown que puedes copiar y pegar a un agente de tu elección.

## Compilar

```
go build -o cartera.exe ./cmd/cartera
```

Requiere Go 1.22+. No hay dependencias de CGO ni de un toolchain de C — el driver de SQLite (`modernc.org/sqlite`) es Go puro.

## Ejecutar

```
./cartera.exe
```

Por defecto escucha en `http://localhost:8383` y abre el navegador automáticamente. Flags disponibles:

- `-port` — puerto del servidor (por defecto `8383`).
- `-db` — ruta al archivo de base de datos (por defecto `cartera.db`, junto al ejecutable).

```
./cartera.exe -port 9000 -db "C:\datos\mi-presupuesto.db"
```

## Dónde vive la base de datos

Toda la información (ingresos, deudas, gastos, presupuestos, categorías, idioma) se guarda en un único archivo SQLite: `cartera.db`, creado junto al ejecutable la primera vez que se ejecuta (o en la ruta indicada con `-db`). No hay ninguna otra base de datos ni servicio externo.

## Respaldo

Con la aplicación cerrada, copia el archivo `cartera.db` a donde quieras conservarlo:

```
copy cartera.db cartera.backup.db
```

Para restaurar, cierra la app, sustituye `cartera.db` por tu copia de respaldo y vuelve a abrir.

## Pruebas

```
go test ./...
```

## Estructura

- `cmd/cartera` — punto de entrada (flags, arranque del servidor, apertura del navegador).
- `internal/db` — esquema, migraciones, semillas y consultas.
- `internal/model` — structs de dominio y formato de moneda (MXN).
- `internal/budget` — cálculo puro del resumen mensual (comprometido, libre, carga de deuda).
- `internal/debt` — simulación de pago de deudas (bola de nieve / avalancha).
- `internal/advice` — motor de reglas de estabilidad financiera.
- `internal/prompts` — generador de paquetes de prompt en Markdown.
- `internal/i18n` — catálogos es/en.
- `internal/server` — rutas HTTP y handlers.
- `web` — plantillas HTML y estáticos (CSS/JS), embebidos en el binario.
