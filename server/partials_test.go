package server

import (
	"bytes"
	"html/template"
	"regexp"
	"testing"

	"github.com/APTrust/dart-runner/core"
	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/render"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// loadTemplates loads the view templates exactly as the app does,
// with the same helper functions, and returns the parsed root template.
func loadTemplates(t *testing.T) *template.Template {
	t.Helper()
	// In release mode, gin parses templates once and exposes them
	// through HTMLProduction. (Debug mode re-parses on each render.)
	prevMode := gin.Mode()
	gin.SetMode(gin.ReleaseMode)
	defer gin.SetMode(prevMode)

	router := gin.New()
	initTemplates(router)
	htmlRender, ok := router.HTMLRender.(render.HTMLProduction)
	require.True(t, ok, "expected gin to use HTMLProduction renderer")
	return htmlRender.Template
}

// renderPartial renders the named partial with the given field,
// the same way views do: {{ template "partials/x.html" dict "field" .field }}
func renderPartial(t *testing.T, tmpl *template.Template, name string, field *core.Field) string {
	t.Helper()
	var data interface{} = field
	if name == "partials/input_checkbox.html" {
		// This partial expects a Selected property, which core.Field
		// doesn't have. (No view currently uses this partial.)
		data = checkboxField{Field: field}
	}
	var buf bytes.Buffer
	err := tmpl.ExecuteTemplate(&buf, name, map[string]interface{}{"field": data})
	require.NoError(t, err, name)
	return buf.String()
}

// openingTag returns the opening tag of the first element of the given
// type whose id attribute matches id.
func openingTag(t *testing.T, html, element, id string) string {
	t.Helper()
	re := regexp.MustCompile(`<` + element + `\b[^>]*\bid="` + regexp.QuoteMeta(id) + `"[^>]*>`)
	tag := re.FindString(html)
	require.NotEmpty(t, tag, "no <%s id=%q> found in:\n%s", element, id, html)
	return tag
}

type checkboxField struct {
	*core.Field
	Selected bool
}

func newTestField(required bool) *core.Field {
	field := core.NewField("testField", "testField", "Test Field", "", required)
	field.AddChoice("Option One", "1")
	field.AddChoice("Option Two", "2")
	return field
}

func TestInputPartialsAriaRequired(t *testing.T) {
	tmpl := loadTemplates(t)

	testCases := []struct {
		partial string
		element string
	}{
		{"partials/input_checkbox.html", "input"},
		{"partials/input_file.html", "input"},
		{"partials/input_number.html", "input"},
		{"partials/input_password.html", "input"},
		{"partials/input_select.html", "select"},
		{"partials/input_text.html", "input"},
		{"partials/input_textarea.html", "textarea"},
	}

	for _, tc := range testCases {
		t.Run(tc.partial, func(t *testing.T) {
			// Required field: the control itself must carry aria-required.
			html := renderPartial(t, tmpl, tc.partial, newTestField(true))
			tag := openingTag(t, html, tc.element, "testField")
			assert.Contains(t, tag, `aria-required="true"`, tc.partial)
			// aria-required belongs on the control only, not on
			// decorative elements such as the asterisk icon.
			assert.Equal(t, 1, bytes.Count([]byte(html), []byte("aria-required")), tc.partial)

			// Optional field: no aria-required anywhere.
			html = renderPartial(t, tmpl, tc.partial, newTestField(false))
			assert.NotContains(t, html, "aria-required", tc.partial)
		})
	}

	// Legacy: these partials also treat Attrs["required"] as required.
	for _, partial := range []string{
		"partials/input_file.html",
		"partials/input_password.html",
		"partials/input_textarea.html",
	} {
		t.Run(partial+" with Attrs.required", func(t *testing.T) {
			field := newTestField(false)
			field.Attrs["required"] = "required"
			html := renderPartial(t, tmpl, partial, field)
			assert.Contains(t, html, `aria-required="true"`, partial)
		})
	}
}

func TestInputCheckboxGroupRequired(t *testing.T) {
	tmpl := loadTemplates(t)
	partial := "partials/input_checkbox_group.html"

	// ARIA does not allow aria-required on role="group", so the
	// group's accessible name must say that it's required.
	html := renderPartial(t, tmpl, partial, newTestField(true))
	group := openingTag(t, html, "div", "testFieldGroup")
	assert.Contains(t, group, `role="group"`)
	assert.Contains(t, group, `aria-label="Test Field (required)"`)
	assert.NotContains(t, html, "aria-required")

	// Every checkbox must be inside the group.
	re := regexp.MustCompile(`(?s)<div role="group"[^>]*>(.*)</div>\s*<small id="testFieldError"`)
	match := re.FindStringSubmatch(html)
	require.Len(t, match, 2, "group wrapper not found in:\n%s", html)
	assert.Equal(t, 2, bytes.Count([]byte(match[1]), []byte(`type="checkbox"`)))

	// Optional group is labeled but not marked required.
	html = renderPartial(t, tmpl, partial, newTestField(false))
	group = openingTag(t, html, "div", "testFieldGroup")
	assert.Contains(t, group, `role="group"`)
	assert.Contains(t, group, `aria-label="Test Field"`)
	assert.NotContains(t, html, "required")

	// Errors are associated with the group as well.
	field := newTestField(true)
	field.Error = "Choose at least one."
	html = renderPartial(t, tmpl, partial, field)
	group = openingTag(t, html, "div", "testFieldGroup")
	assert.Contains(t, group, `aria-describedby="testFieldError"`)
}
