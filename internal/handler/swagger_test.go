package handler_test

import (
	"encoding/json"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	_ "github.com/niteshs1/streakit-api/docs/swagger"
	"github.com/niteshs1/streakit-api/internal/domain"
	"github.com/swaggo/swag"
)

// TestSwaggerTagsMatchRoleGates calls every route as every role and checks
// that the Swagger role groups say exactly who is let through.
func TestSwaggerTagsMatchRoleGates(t *testing.T) {
	raw, err := swag.ReadDoc()
	if err != nil {
		t.Fatal(err)
	}
	type docTag struct {
		Name string `json:"name"`
	}
	var doc struct {
		Tags  []docTag `json:"tags"`
		Paths map[string]map[string]struct {
			Tags     []string         `json:"tags"`
			Security []map[string]any `json:"security"`
		} `json:"paths"`
	}
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		t.Fatal(err)
	}

	a := newApp(t)
	cookies := map[string]*http.Cookie{
		"Super Admin":       a.accessCookie(a.user("o@x.io", domain.RoleSuperAdmin)),
		"Admin (Sub-admin)": a.accessCookie(a.user("a@x.io", domain.RoleAdmin)),
		"Partner":           a.accessCookie(a.user("p@x.io", domain.RolePartner)),
		"Attendee":          a.accessCookie(a.user("f@x.io", domain.RoleAttendee)),
	}
	ginParam := regexp.MustCompile(`:(\w+)`)
	for _, r := range a.router.(*gin.Engine).Routes() {
		if !strings.HasPrefix(r.Path, api+"/") {
			continue
		}
		path := ginParam.ReplaceAllString(strings.TrimPrefix(r.Path, api), "{$1}")
		op, ok := doc.Paths[path][strings.ToLower(r.Method)]
		if !ok {
			t.Errorf("%s %s is missing from Swagger: run make swagger", r.Method, path)
			continue
		}
		// Tags are "Role - Resource"; only the role part is about access.
		var groups []string
		for _, tag := range op.Tags {
			if !slices.ContainsFunc(doc.Tags, func(d docTag) bool { return d.Name == tag }) {
				t.Errorf("%s %s: tag %q has no @tag.name in cmd/api/main.go", r.Method, path, tag)
			}
			group, _, nested := strings.Cut(tag, " - ")
			if !nested {
				t.Errorf("%s %s: tag %q is not \"Role - Resource\"", r.Method, path, tag)
			}
			groups = append(groups, group)
		}
		if slices.Equal(groups, []string{"Public"}) {
			if len(op.Security) != 0 {
				t.Errorf("%s %s is tagged Public but requires a cookie", r.Method, path)
			}
			continue
		}
		url := ginParam.ReplaceAllString(r.Path, "0b9c2f3e-8a1d-4c55-9f2e-3d1b7a6c9e10")
		if w := a.do(r.Method, url, "{}"); w.Code != http.StatusUnauthorized {
			t.Errorf("%s %s without login: status %d, tags %v", r.Method, path, w.Code, op.Tags)
		}
		anyRole := slices.Equal(groups, []string{"Any logged-in user"})
		for role, cookie := range cookies {
			documented := anyRole || slices.Contains(groups, role)
			w := a.do(r.Method, url, "{}", cookie)
			if allowed := w.Code != http.StatusForbidden; allowed != documented {
				t.Errorf("%s %s as %s: status %d, tags %v", r.Method, path, role, w.Code, op.Tags)
			}
		}
	}
}
