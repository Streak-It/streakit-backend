package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/swaggo/swag"
)

// swaggerHTML loads Swagger UI from a CDN. The request interceptor adds
// Content-Type: application/json to bodiless POSTs (block, publish, …) so
// they pass the RequireJSON middleware, and sends cookies.
//
// Tags are named "Role - Resource". Swagger UI cannot nest tags, so the
// NestedTags plugin draws one collapsible section per role and lets Swagger
// UI render that role's resources inside it.
const swaggerHTML = `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>StreakIt API</title>
  <link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5.17.14/swagger-ui.css">
  <style>
    .role { margin: 0 0 16px; border: 1px solid #c5cad3; border-radius: 6px; background: #fff; }
    .role > summary { padding: 14px 18px; cursor: pointer; color: #3b4151; font-family: sans-serif; }
    .role > summary strong { font-size: 22px; margin: 0 10px 0 6px; }
    .role > summary span { font-size: 14px; }
    .role[open] > summary { border-bottom: 1px solid #c5cad3; background: #f0f3f8; }
    .role-body { padding: 4px 18px 12px 36px; }
    .role-body .opblock-tag { font-size: 18px; }
  </style>
</head>
<body>
<div id="swagger-ui"></div>
<script src="https://unpkg.com/swagger-ui-dist@5.17.14/swagger-ui-bundle.js" crossorigin></script>
<script>
var SEP = " - ";
function NestedTags(system) {
  var h = system.React.createElement;
  return {
    wrapComponents: {
      // Draw the stock operations list once per role, with only its tags.
      operations: function (Original) {
        return function (props) {
          var all = props.specSelectors.taggedOperations();
          var about = {};
          (props.specSelectors.specJson().toJS().tags || []).forEach(function (t) {
            about[t.name] = t.description;
          });
          var roles = [];
          all.keySeq().forEach(function (tag) {
            var role = tag.split(SEP)[0];
            if (roles.indexOf(role) < 0) roles.push(role);
          });
          return h("div", null, roles.map(function (role) {
            var own = all.filter(function (_, tag) { return tag.indexOf(role + SEP) === 0; });
            var selectors = Object.assign({}, props.specSelectors, {
              taggedOperations: function () { return own; }
            });
            return h("details", { key: role, className: "role" },
              h("summary", null, h("strong", null, role), h("span", null, about[role])),
              h("div", { className: "role-body" },
                h(Original, Object.assign({}, props, { specSelectors: selectors }))));
          }));
        };
      },
      // Inside a role, show "Events" instead of "Super Admin - Events".
      DeepLink: function (Original) {
        return function (props) {
          var text = typeof props.text === "string" ? props.text.split(SEP).pop() : props.text;
          return h(Original, Object.assign({}, props, { text: text }));
        };
      }
    }
  };
}
window.ui = SwaggerUIBundle({
  plugins: [NestedTags],
  url: "doc.json",
  dom_id: "#swagger-ui",
  docExpansion: "none", // start collapsed
  withCredentials: true,
  persistAuthorization: true,
  requestInterceptor: function (req) {
    var m = (req.method || "GET").toUpperCase();
    if (m !== "GET" && m !== "HEAD" && !req.headers["Content-Type"]) {
      req.headers["Content-Type"] = "application/json";
    }
    return req;
  }
});
</script>
</body>
</html>`

// SwaggerUI serves the UI page. Mounted when SWAGGER_ENABLED (default true).
func SwaggerUI(c *gin.Context) {
	c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(swaggerHTML))
}

// SwaggerDoc serves the generated OpenAPI document.
func SwaggerDoc(c *gin.Context) {
	doc, err := swag.ReadDoc()
	if err != nil {
		c.String(http.StatusInternalServerError, "swagger doc not generated: run make swagger")
		return
	}
	c.Data(http.StatusOK, "application/json; charset=utf-8", []byte(doc))
}
