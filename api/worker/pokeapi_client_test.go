package worker

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPokeAPIHTTPClientRetries429AndDecodesResponse(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if requests.Add(1) == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"count":1,"results":[{"name":"pikachu","url":"https://pokeapi.co/api/v2/pokemon/25/"}]}`))
	}))
	defer server.Close()

	client := NewPokeAPIHTTPClient()
	client.BaseURL = server.URL
	client.Client = server.Client()
	client.Limiter = nil
	client.MaxRetries = 1
	resource, err := client.Resource("pokemon", 0, 10)
	require.NoError(t, err)
	require.Equal(t, 1, resource.Count)
	require.Equal(t, "pikachu", resource.Results[0].Name)
	require.EqualValues(t, 2, requests.Load())
}

func TestPokeAPIHTTPClientTreatsNotFoundAsPermanent(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	defer server.Close()

	client := NewPokeAPIHTTPClient()
	client.BaseURL = server.URL
	client.Client = server.Client()
	client.Limiter = nil
	_, err := client.Type("missing")
	require.Error(t, err)
	require.True(t, IsPermanent(err))
}
