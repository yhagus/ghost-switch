package feature

import (
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestTransfers(t *testing.T) {
	b, h := install(t)
	remote := endpoint(t, h)
	for _, args := range [][]string{{"allow", "--yes", "--as", "db", "target"}, {"config", "set", "response-bytes", "8"}} {
		if out, e := exec.Command(b, args...).CombinedOutput(); e != nil {
			t.Fatal(e, string(out))
		}
	}
	c := mcpClient(t, b)
	path := "user's data"
	for _, want := range []string{"hello world", "\x00\xff\x01abc\x00\xfe"} {
		for i, part := range []string{want[:4], want[4:]} {
			data := base64.StdEncoding.EncodeToString([]byte(part))
			if _, ok := toolCall(t, c, "upload", map[string]any{"host": "db", "path": path, "data": data, "append": i > 0}); !ok {
				t.Fatal("upload")
			}
		}
		if p, e := os.ReadFile(filepath.Join(remote, path)); e != nil || string(p) != want {
			t.Fatal(p, e)
		}
		var got string
		for i := 0; i < 2; i++ {
			page, ok := toolCall(t, c, "download", map[string]any{"host": "db", "path": path, "offset": len(got)})
			if !ok || page["more"] != (i == 0) {
				t.Fatal(page)
			}
			data := page["data"].(string)
			p, e := base64.StdEncoding.DecodeString(data)
			if len(data) > 8 || e != nil {
				t.Fatal(data, e)
			}
			got += string(p)
		}
		if got != want {
			t.Fatalf("%q", got)
		}
	}
	sentinel := filepath.Join(h, "local")
	if e := os.WriteFile(sentinel, []byte("private"), 0600); e != nil {
		t.Fatal(e)
	}
	for _, name := range []string{"upload", "download"} {
		args := map[string]any{"host": "db", "path": path, "local_path": sentinel}
		if name == "upload" {
			args["data"] = "YWJj"
		}
		res, e := c.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
		if e == nil && !res.IsError {
			t.Fatal(res)
		}
	}
	if p, e := os.ReadFile(sentinel); e != nil || string(p) != "private" {
		t.Fatal(p, e)
	}
}
