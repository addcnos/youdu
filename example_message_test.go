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

func ExampleSend() {
	server, aesKey := mockMessageServer()
	defer server.Close()

	client, err := youdu.NewClient(server.URL, 123, "example", aesKey)
	if err != nil {
		panic(err)
	}

	ctx := context.Background()
	to := youdu.ToUser("10001")
	result, err := youdu.Send(ctx, client, to, youdu.FromFile("logo.png").AsImage())
	if err != nil {
		// A nonempty result.MediaID can be reused. Verify delivery before resending.
		panic(err)
	}
	fmt.Println(result.MediaType, result.MediaID)
	// Output: image media-1
}

// mockMessageServer stands in for the application's Youdu server.
func mockMessageServer() (*httptest.Server, string) {
	const accessToken = "example"
	key := messageKey()
	codec, err := crypto.New(key, "example")
	if err != nil {
		panic(err)
	}
	token, err := codec.Encrypt([]byte(`{"accessToken":"` + accessToken + `","expireIn":7200}`))
	if err != nil {
		panic(err)
	}
	user, err := codec.Encrypt([]byte(`{"userId":"10001","name":"示例用户"}`))
	if err != nil {
		panic(err)
	}
	members, err := codec.Encrypt([]byte(`{"userList":[{"userId":"10001","dept":[7]},{"userId":"00002","dept":[9]}]}`))
	if err != nil {
		panic(err)
	}
	uploaded, err := codec.Encrypt([]byte(mediaResult))
	if err != nil {
		panic(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /cgi/gettoken", func(w http.ResponseWriter, _ *http.Request) {
		writeMessageToken(w, token)
	})
	mux.HandleFunc("GET /cgi/user/get", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("accessToken") != accessToken || r.URL.Query().Get("userId") != account {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = fmt.Fprintf(w, `{"errcode":0,"encrypt":%q}`, user)
	})
	mux.HandleFunc("GET /cgi/dept/user/listall", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("accessToken") != accessToken || r.URL.Query().Get("deptId") != "7" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = fmt.Fprintf(w, `{"errcode":0,"encrypt":%q}`, members)
	})
	mux.HandleFunc("POST /cgi/media/upload", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("accessToken") != accessToken {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = io.Copy(io.Discard, r.Body)
		_, _ = fmt.Fprintf(w, `{"errcode":0,"encrypt":%q}`, uploaded)
	})
	mux.HandleFunc("POST /cgi/msg/send", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("accessToken") != accessToken {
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
