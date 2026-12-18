package youdu_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"

	"github.com/addcnos/youdu/v3"
	"github.com/addcnos/youdu/v3/internal/crypto"
)

func ExampleClient_sendText() {
	server, aesKey := mockMessageServer()
	defer server.Close()

	client, err := youdu.NewClient(server.URL, 123, "example", aesKey)
	if err != nil {
		panic(err)
	}

	ctx := context.Background()
	err = client.Messages.Send(ctx, youdu.ToUser("10001"), youdu.Text("你好"))
	if err != nil {
		panic(err)
	}
	fmt.Println("sent")
	// Output: sent
}

// mockMessageServer stands in for the application's Youdu server.
func mockMessageServer() (*httptest.Server, string) {
	key := messageKey()
	codec, err := crypto.New(key, "example")
	if err != nil {
		panic(err)
	}
	token, err := codec.Encrypt([]byte(`{"accessToken":"example","expireIn":7200}`))
	if err != nil {
		panic(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /cgi/gettoken", func(w http.ResponseWriter, _ *http.Request) {
		writeMessageToken(w, token)
	})
	mux.HandleFunc("POST /cgi/msg/send", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("accessToken") != "example" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = io.WriteString(w, messageOK)
	})
	return httptest.NewServer(mux), key
}

func writeMessageToken(w http.ResponseWriter, token string) {
	_ = json.NewEncoder(w).Encode(map[string]any{"errcode": 0, "encrypt": token})
}
