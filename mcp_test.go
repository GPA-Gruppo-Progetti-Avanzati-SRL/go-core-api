package coreapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	core "github.com/GPA-Gruppo-Progetti-Avanzati-SRL/go-core-app"
	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mcpPersonIn struct {
	ID string `path:"id"`
}

type mcpPersonOut struct {
	Body struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
}

type mcpBiz struct{}

func mcpGetPerson(_ context.Context, in *mcpPersonIn, _ mcpBiz) (*mcpPersonOut, error) {
	if in.ID == "ko" {
		return nil, ManageBusinessError(core.BusinessError().WithCode("PERSON-KO").WithMessage("persona non valida"))
	}
	out := &mcpPersonOut{}
	out.Body.ID = in.ID
	out.Body.Name = "Mario"
	return out, nil
}

// newMcpRouter costruisce un router con MCP acceso e tre operazioni: una tool, una solo REST e una
// tool Hidden.
func newMcpRouter(t *testing.T, cfg *Config) *chi.Mux {
	t.Helper()
	mux := chi.NewRouter()
	r := newRouter(mux, cfg)

	RegisterWithBusiness(r, mcpBiz{}, Tool(Operation{
		OperationID: "GetPerson", Method: http.MethodGet, Path: "/person/{id}", Summary: "legge una persona",
	}), mcpGetPerson)
	RegisterWithBusiness(r, mcpBiz{}, Operation{
		OperationID: "GetPersonRest", Method: http.MethodGet, Path: "/rest/person/{id}",
	}, mcpGetPerson)
	RegisterWithBusiness(r, mcpBiz{}, Tool(Operation{
		OperationID: "GetPersonHidden", Method: http.MethodGet, Path: "/hidden/person/{id}", Hidden: true,
	}, ToolName("leggi_persona_nascosta")), mcpGetPerson)
	return mux
}

func rpc(t *testing.T, mux http.Handler, method string, params any) map[string]any {
	t.Helper()
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	require.NoError(t, err)
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)
	require.Equal(t, http.StatusOK, rr.Code, rr.Body.String())

	var resp map[string]any
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	require.Nil(t, resp["error"], rr.Body.String())
	return resp["result"].(map[string]any)
}

func toolNames(result map[string]any) []string {
	var names []string
	for _, tl := range result["tools"].([]any) {
		names = append(names, tl.(map[string]any)["name"].(string))
	}
	return names
}

func TestMCP_SpentoSenzaConfig(t *testing.T) {
	mux := chi.NewRouter()
	r := newRouter(mux, &Config{})
	RegisterWithBusiness(r, mcpBiz{}, Tool(Operation{
		OperationID: "GetPerson", Method: http.MethodGet, Path: "/person/{id}",
	}), mcpGetPerson)

	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{}`))
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)
	assert.Equal(t, http.StatusNotFound, rr.Code)

	// La marcatura non cambia nulla per il REST.
	req = httptest.NewRequest(http.MethodGet, "/person/42", nil)
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, req)
	assert.Equal(t, http.StatusOK, rr.Code)
}

func TestMCP_SoloLeOperazioniMarcateSonoTool(t *testing.T) {
	mux := newMcpRouter(t, &Config{Mcp: &McpConfig{}})

	names := toolNames(rpc(t, mux, "tools/list", map[string]any{}))
	assert.ElementsMatch(t, []string{"GetPerson", "leggi_persona_nascosta"}, names)
}

func TestMCP_NomeDelServerEAppName(t *testing.T) {
	prev := core.AppName
	core.AppName = "app-di-prova"
	t.Cleanup(func() { core.AppName = prev })

	mux := newMcpRouter(t, &Config{Mcp: &McpConfig{}})
	res := rpc(t, mux, "initialize", map[string]any{
		"protocolVersion": "2025-06-18", "capabilities": map[string]any{},
		"clientInfo": map[string]any{"name": "test", "version": "0"},
	})
	assert.Equal(t, "app-di-prova", res["serverInfo"].(map[string]any)["name"])
}

// TestMCP_StessaRispostaDelREST è la prova della dualità: il tool e la rotta sono la stessa
// operazione, quindi rispondono lo stesso body.
func TestMCP_StessaRispostaDelREST(t *testing.T) {
	mux := newMcpRouter(t, &Config{Mcp: &McpConfig{}})

	req := httptest.NewRequest(http.MethodGet, "/person/42", nil)
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)
	require.Equal(t, http.StatusOK, rr.Code)

	res := rpc(t, mux, "tools/call", map[string]any{"name": "GetPerson", "arguments": map[string]any{"id": "42"}})
	assert.NotEqual(t, true, res["isError"])
	text := res["content"].([]any)[0].(map[string]any)["text"].(string)
	assert.JSONEq(t, rr.Body.String(), text)
}

func TestMCP_ErroreApplicativoInFormaDefaultError(t *testing.T) {
	mux := newMcpRouter(t, &Config{Mcp: &McpConfig{}})

	res := rpc(t, mux, "tools/call", map[string]any{"name": "GetPerson", "arguments": map[string]any{"id": "ko"}})
	assert.Equal(t, true, res["isError"])

	var body map[string]any
	text := res["content"].([]any)[0].(map[string]any)["text"].(string)
	require.NoError(t, json.Unmarshal([]byte(text), &body))
	assert.Equal(t, "PERSON-KO", body["code"])
	assert.Equal(t, "persona non valida", body["message"])
}

func TestMCP_HiddenEToolMaNonInOpenAPI(t *testing.T) {
	mux := chi.NewRouter()
	r := newRouter(mux, &Config{Mcp: &McpConfig{}})
	RegisterWithBusiness(r, mcpBiz{}, Tool(Operation{
		OperationID: "GetPersonHidden", Method: http.MethodGet, Path: "/hidden/person/{id}", Hidden: true,
	}), mcpGetPerson)

	_, documented := r.Api.OpenAPI().Paths["/hidden/person/{id}"]
	assert.False(t, documented)
	assert.Contains(t, toolNames(rpc(t, mux, "tools/list", map[string]any{})), "GetPersonHidden")
}
