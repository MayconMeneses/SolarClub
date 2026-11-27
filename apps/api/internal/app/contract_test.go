package app_test

import (
	"context"
	"net/http"
	"sort"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/go-chi/chi/v5"

	"integradoras/api/internal/app"
	"integradoras/api/internal/platform/config"
)

// O contrato é válido segundo OpenAPI 3.1.
func TestContractIsValidOpenAPI(t *testing.T) {
	doc, err := openapi3.NewLoader().LoadFromFile(specPath)
	if err != nil {
		t.Fatal(err)
	}
	if doc.OpenAPI != "3.1.1" {
		t.Fatalf("versão do contrato: %s", doc.OpenAPI)
	}
	if err := doc.Validate(context.Background()); err != nil {
		t.Fatalf("contrato inválido: %v", err)
	}
}

// Paridade nos dois sentidos: toda rota do servidor está no contrato e toda operação do contrato está no servidor.
func TestRoutesMatchContract(t *testing.T) {
	doc, err := openapi3.NewLoader().LoadFromFile(specPath)
	if err != nil {
		t.Fatal(err)
	}
	inSpec := map[string]bool{}
	for path, item := range doc.Paths.Map() {
		for method := range item.Operations() {
			inSpec[strings.ToUpper(method)+" "+path] = true
		}
	}
	// Router sem banco: as rotas são registradas sem tocar no pool.
	h := app.NewRouter(app.Deps{Config: config.Config{CSRFSecret: make([]byte, 32), PublicOrigin: "https://x"}, Limits: app.DefaultLimits()})
	inServer := map[string]bool{}
	err = chi.Walk(h.(chi.Routes), func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		inServer[method+" "+strings.TrimSuffix(route, "/")] = true
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var onlyServer, onlySpec []string
	for k := range inServer {
		if !inSpec[k] {
			onlyServer = append(onlyServer, k)
		}
	}
	for k := range inSpec {
		if !inServer[k] {
			onlySpec = append(onlySpec, k)
		}
	}
	sort.Strings(onlyServer)
	sort.Strings(onlySpec)
	if len(onlyServer) > 0 || len(onlySpec) > 0 {
		t.Fatalf("divergência rota × contrato\nsó no servidor: %v\nsó no contrato: %v", onlyServer, onlySpec)
	}
}
