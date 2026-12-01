package coreapi

import (
	core "github.com/GPA-Gruppo-Progetti-Avanzati-SRL/go-core-app"
	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/mcp"
	"github.com/rs/zerolog/log"
)

// MCP (Model Context Protocol) espone le operazioni dell'API come tool per i client LLM, col
// package mcp di huma. Il tool NON è un secondo handler: una tools/call viene ricostruita come
// richiesta HTTP verso la rotta REST e rimandata dentro lo stesso chi.Mux, quindi handler,
// business, validazione, middleware, ManageBusinessError e DefaultResponses sono quelli della
// rotta. Per questo passare un'operazione da REST a REST+MCP — e tornare indietro — è una sola
// modifica nel register.go:
//
//	coreapi.RegisterWithBusiness(r, b, coreapi.Tool(getPersonOp), handler)   // REST + MCP
//	coreapi.RegisterWithBusiness(r, b, getPersonOp, handler)                 // solo REST
//
// Un'operazione raggiungibile SOLO via MCP non esiste, ed è voluto: il tool passa dalla rotta.
// Con op.Hidden = true l'operazione resta un tool ma sparisce dall'OpenAPI.
//
// L'opt-in è doppio: senza il blocco `mcp:` nella config non c'è alcun endpoint, e con il blocco
// diventano tool solo le operazioni marcate con Tool. Esporre un'API a un LLM non è qualcosa che
// si ottiene aggiornando la libreria.

// McpConfig è il blocco `mcp:` della Config. Assente (nil) = MCP spento. viper decodifica
// `mcp: {}` come assente: per accenderlo coi default si scrive almeno `path: /mcp`.
type McpConfig struct {
	// Path dell'endpoint Streamable HTTP. Vuoto = "/mcp".
	Path string `yaml:"path" mapstructure:"path" json:"path"`
	// PublicURL è l'URL esterno del servizio (es. "https://api.example.com"). Da valorizzare in
	// produzione: senza, huma lo deriva dall'header Host, che è scelto dal client.
	PublicURL string `yaml:"public-url" mapstructure:"public-url" json:"public-url"`
	// Instructions è la guida d'uso dei tool restituita al client all'initialize.
	Instructions string `yaml:"instructions" mapstructure:"instructions" json:"instructions"`
	// AllowedOrigins elenca gli Origin ammessi sul transport (difesa dal DNS rebinding); gli altri
	// ricevono 403, una richiesta senza Origin passa. Vuoto = qualsiasi.
	AllowedOrigins []string `yaml:"allowed-origins" mapstructure:"allowed-origins" json:"allowed-origins"`
}

// ToolOption personalizza l'esposizione di una singola operazione come tool (ToolName,
// ToolDescription). Alias del tipo huma, come gli altri di huma.go: l'app non importa huma.
type ToolOption = mcp.ToolOption

var (
	// ToolName sostituisce il nome del tool, che per default è l'OperationID.
	ToolName = mcp.WithName
	// ToolDescription sostituisce la descrizione del tool, che per default unisce Summary e
	// Description dell'operazione.
	ToolDescription = mcp.WithDescription
)

// Tool ritorna una copia di op marcata come tool MCP. Senza il blocco `mcp:` nella config la
// marcatura non ha effetto: l'operazione resta una rotta REST come le altre.
func Tool(op Operation, opts ...ToolOption) Operation {
	return mcp.WithTool(op, opts...)
}

// attachMCP aggancia il server MCP alla huma.API e ritorna la API su cui registrare le operazioni.
// Va chiamata prima di ogni registrazione: è il wrapper ritornato che vede anche le operazioni
// Hidden.
func attachMCP(api huma.API, cfg *McpConfig) huma.API {
	opts := mcp.Options{
		// Fuori da develop-mode il titolo OpenAPI è vuoto: l'identità del server è quella dell'app.
		Name:           core.AppName,
		Version:        core.BuildVersion,
		Path:           cfg.Path,
		PublicURL:      cfg.PublicURL,
		Instructions:   cfg.Instructions,
		AllowedOrigins: cfg.AllowedOrigins,
	}
	wrapped, _ := mcp.Attach(api, opts)

	path := cfg.Path
	if path == "" {
		path = "/mcp"
	}
	log.Info().Str("path", path).Msg("api: MCP attivo, sono tool le operazioni marcate con coreapi.Tool")
	if cfg.PublicURL == "" {
		log.Warn().Str("path", path).
			Msg("api: mcp.public-url non valorizzato, l'URL pubblico del server MCP è derivato dall'header Host scelto dal client")
	}
	return wrapped
}
