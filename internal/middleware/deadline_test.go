package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
)

// Una tools/call MCP gira su un httptest.ResponseRecorder, che non supporta le deadline: togliere
// una deadline che non c'è non è un errore, e non deve finire nel log come tale.
func TestClearReadDeadline_WriterSenzaDeadlineNonEUnErrore(t *testing.T) {
	ctx := humachi.NewContext(&huma.Operation{}, httptest.NewRequest(http.MethodPost, "/x", nil), httptest.NewRecorder())
	if err := clearReadDeadline(ctx); err != nil {
		t.Fatalf("atteso nil su un writer senza deadline, ottenuto %v", err)
	}
}

// Su una connessione vera la deadline si toglie davvero, senza errori.
func TestClearReadDeadline_ConnessioneVera(t *testing.T) {
	var got error
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = clearReadDeadline(humachi.NewContext(&huma.Operation{}, r, w))
	}))
	defer srv.Close()

	resp, err := http.Post(srv.URL, "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if got != nil {
		t.Fatalf("su una connessione vera: %v", got)
	}
}
