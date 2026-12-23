package integration

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/legacy"
)

type contract struct {
	doc    *openapi3.T
	router routers.Router
}

var loadContract = sync.OnceValues(func() (c contract, err error) {
	if c.doc, err = openapi3.NewLoader().LoadFromFile("../../api/openapi.yaml"); err != nil {
		return c, err
	}
	c.router, err = legacy.NewRouter(c.doc) // also validates the document
	return c, err
})

func init() {
	openapi3filter.RegisterBodyDecoder("application/x-ofx", openapi3filter.PlainBodyDecoder)
	openapi3filter.RegisterBodyDecoder("text/csv", openapi3filter.PlainBodyDecoder)
}

// followsContract compares what the service did with api/openapi.yaml. The app trusts the types
// generated from that file, so a difference is a bug even when the test expected the answer.
func followsContract(t *testing.T, r *http.Request, sent []byte, res *http.Response) {
	t.Helper()
	c, err := loadContract()
	must(t, err)
	plain := httptest.NewRequest(r.Method, r.URL.RequestURI(), bytes.NewReader(sent))
	plain.Header = r.Header
	route, params, err := c.router.FindRoute(plain)
	if err != nil {
		if res.StatusCode != http.StatusNotFound {
			t.Errorf("%s %s answers %d but is not in the contract", r.Method, r.URL.Path, res.StatusCode)
		}
		return
	}
	in := &openapi3filter.RequestValidationInput{
		Request: plain, Route: route, PathParams: params,
		Options: &openapi3filter.Options{
			AuthenticationFunc: openapi3filter.NoopAuthenticationFunc, IncludeResponseStatus: true,
		},
	}
	if res.StatusCode < 300 {
		if err := openapi3filter.ValidateRequest(t.Context(), in); err != nil {
			t.Errorf("%s %s accepted a request that the contract forbids: %v", r.Method, r.URL.Path, err)
		}
	}
	body, err := io.ReadAll(res.Body)
	must(t, err)
	res.Body = io.NopCloser(bytes.NewReader(body))
	if err := openapi3filter.ValidateResponse(t.Context(), &openapi3filter.ResponseValidationInput{
		RequestValidationInput: in, Status: res.StatusCode, Header: res.Header,
		Body: io.NopCloser(bytes.NewReader(body)), Options: in.Options,
	}); err != nil {
		t.Errorf("%s %s answered %d outside the contract: %v\n%s", r.Method, r.URL.Path, res.StatusCode, err, body)
	}
}

func TestEveryOperationNeedsASession(t *testing.T) {
	t.Parallel()
	c, _, _ := newClient(t)
	spec, err := loadContract()
	must(t, err)
	operations := 0
	for path, item := range spec.doc.Paths.Map() {
		for method, operation := range item.Operations() {
			if operation.Security != nil && len(*operation.Security) == 0 { // says it is public
				continue
			}
			operations++
			c.want(http.StatusUnauthorized, method, strings.ReplaceAll(path, "{id}", "00000000-0000-7000-8000-000000000000"))
		}
	}
	if operations == 0 {
		t.Error("no operation was checked")
	}
}
