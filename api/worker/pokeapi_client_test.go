package worker

import (
	"net/http"
	"net/http/httptest"
	"strings"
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

// junkBody is what PokeAPI's CDN served for /pokemon/seadra for days.
const junkBody = `{"status":200,"message":"OK"}`

// newRecordingClient returns a client for handler and the request URIs it sent.
func newRecordingClient(t *testing.T, handler http.HandlerFunc) (*PokeAPIHTTPClient, *[]string) {
	t.Helper()
	var uris []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		uris = append(uris, r.RequestURI)
		handler(w, r)
	}))
	t.Cleanup(server.Close)

	client := NewPokeAPIHTTPClient()
	client.BaseURL = server.URL
	client.Client = server.Client()
	client.Limiter = nil
	return client, &uris
}

func TestPokeAPIHTTPClientFallsBackToTrailingSlashOnJunkResponse(t *testing.T) {
	client, uris := newRecordingClient(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/") {
			_, _ = w.Write([]byte(`{"id":117,"name":"seadra"}`))
			return
		}
		_, _ = w.Write([]byte(junkBody))
	})
	pokemon, err := client.Pokemon("seadra")
	require.NoError(t, err)
	require.Equal(t, 117, pokemon.ID)
	require.Equal(t, []string{"/pokemon/seadra", "/pokemon/seadra/"}, *uris)
}

func TestPokeAPIHTTPClientReturnsRetryableErrorWhenFallbackIsJunk(t *testing.T) {
	for name, body := range map[string]string{"json": junkBody, "html": "<html>oops</html>"} {
		t.Run(name, func(t *testing.T) {
			client, uris := newRecordingClient(t, func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(body))
			})
			_, err := client.Pokemon("seadra")
			require.ErrorContains(t, err, "unexpected PokeAPI response pokemon/seadra")
			require.False(t, IsPermanent(err))
			require.Len(t, *uris, 2)
		})
	}
}

func TestPokeAPIHTTPClientFallbackKeepsQuery(t *testing.T) {
	client, uris := newRecordingClient(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/") {
			_, _ = w.Write([]byte(`{"count":0,"results":[]}`))
			return
		}
		_, _ = w.Write([]byte(junkBody))
	})
	_, err := client.Resource("pokemon", 0, 10)
	require.NoError(t, err)
	require.Equal(t, []string{"/pokemon?limit=10&offset=0", "/pokemon/?limit=10&offset=0"}, *uris)
}

func TestPokeAPIHTTPClientAcceptsEmptyListWithoutFallback(t *testing.T) {
	client, uris := newRecordingClient(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"count":0,"results":[]}`))
	})
	_, err := client.Resource("pokemon", 0, 10)
	require.NoError(t, err)
	require.Len(t, *uris, 1)
}
