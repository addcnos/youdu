package youdu_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/addcnos/youdu/v3"
)

func sendGreeting(ctx context.Context, baseURL string, buin int, appID, aesKey, account string) error {
	client, err := youdu.NewClient(baseURL, buin, appID, aesKey)
	if err != nil {
		return err
	}
	user, err := client.Users.Get(ctx, account)
	if err != nil {
		return err
	}
	return client.Messages.Send(ctx, youdu.ToUser(user.ID), youdu.Text("你好"))
}

func TestMigrationExample(t *testing.T) {
	t.Run("look up then send", func(t *testing.T) {
		server, key := mockMessageServer()
		t.Cleanup(server.Close)
		require.NoError(t, sendGreeting(t.Context(), server.URL, 123, "example", key, account))
	})

	t.Run("README quick start", func(t *testing.T) {
		// Keep the first Go example in sync with the function exercised above.
		_, rest, ok := strings.Cut(migrationFile(t, "README.md"), "```go\n")
		require.True(t, ok)
		example, _, ok := strings.Cut(rest, "\n```")
		require.True(t, ok)
		require.Contains(t, example, `"github.com/addcnos/youdu/v3"`)
		_, source, ok := strings.Cut(migrationFile(t, "example_migration_test.go"), "\nfunc sendGreeting(")
		require.True(t, ok)
		body, _, ok := strings.Cut(source, "\n}")
		require.True(t, ok)
		require.Contains(t, example, "func sendGreeting("+body+"\n}")
	})

	t.Run("documented endpoints", testDocumentedEndpoints)
}

func migrationFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	return strings.ReplaceAll(string(data), "\r\n", "\n")
}

type documentedEndpoint struct {
	method   string
	services string
	tests    string
}

func testDocumentedEndpoints(t *testing.T) {
	const count = 46
	want := make(map[string]documentedEndpoint)
	for line := range strings.Lines(migrationFile(t, "internal/testdata/v3-endpoints.txt")) {
		fields := strings.Fields(line)
		require.Len(t, fields, 4, "invalid endpoint %q", line)
		method, path, services, tests := fields[0], fields[1], fields[2], fields[3]
		require.Contains(t, []string{"GET", "POST"}, method)
		require.True(t, strings.HasPrefix(path, "/cgi/"), "invalid path %q", path)
		require.NotContains(t, want, path, "duplicate endpoint %s", path)
		want[path] = documentedEndpoint{method, services, tests}
	}
	require.Len(t, want, count)

	got := make(map[string]documentedEndpoint)
	for line := range strings.Lines(migrationFile(t, "feature.md")) {
		if !strings.HasPrefix(line, "|") || !strings.Contains(line, "/cgi/") {
			continue
		}
		// Columns are method, path, linked example, service methods and tests.
		cells := strings.Split(strings.Trim(strings.TrimSpace(line), "|"), "|")
		require.Len(t, cells, 5, "invalid endpoint row %q", line)
		for i := range cells {
			cells[i] = strings.Trim(strings.TrimSpace(cells[i]), "`")
			cells[i] = strings.ReplaceAll(cells[i], "`、`", ",")
		}
		path := cells[1]
		require.NotContains(t, got, path, "duplicate feature %s", path)
		require.Contains(t, cells[2], "](", "missing example for %s", path)
		got[path] = documentedEndpoint{cells[0], cells[3], cells[4]}
	}
	require.Len(t, got, count)
	require.Equal(t, want, got)
}
