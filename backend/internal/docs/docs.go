package docs

import _ "embed"

//go:embed openapi.json
var OpenAPI []byte

const SwaggerHTML = `<!doctype html>
<html lang="ru"><head><meta charset="utf-8"><title>Календарь мероприятий — Swagger</title>
<link rel="stylesheet" href="https://cdn.jsdelivr.net/npm/swagger-ui-dist@5/swagger-ui.css">
</head><body><div id="swagger-ui"></div>
<script src="https://cdn.jsdelivr.net/npm/swagger-ui-dist@5/swagger-ui-bundle.js"></script>
<script>window.ui = SwaggerUIBundle({url: "/openapi.json", dom_id: "#swagger-ui", persistAuthorization: true});</script>
</body></html>`

const RedocHTML = `<!doctype html>
<html lang="ru"><head><meta charset="utf-8"><title>Календарь мероприятий — ReDoc</title>
<meta name="viewport" content="width=device-width, initial-scale=1"></head><body>
<redoc spec-url="/openapi.json"></redoc>
<script src="https://cdn.jsdelivr.net/npm/redoc@2/bundles/redoc.standalone.js"></script>
</body></html>`
