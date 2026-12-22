package feature

import (
	"strings"
	"testing"
)

func TestSSHGuidance(t *testing.T) {
	binary, _ := install(t)
	client := mcpClient(t, binary)
	instructions := client.InitializeResult().Instructions
	for _, phrase := range []string{
		"Ghost Switch by default", "call list_hosts", "public alias", "connectivity only when requested",
		"review grants", "Never grant yourself access", "Do not fall back", "~/.ssh/config", "explicitly requests",
	} {
		if !strings.Contains(instructions, phrase) {
			t.Errorf("server instructions missing %q: %s", phrase, instructions)
		}
	}

	list, err := client.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range list.Tools {
		if !strings.Contains(tool.Description, "SSH") {
			t.Errorf("%s description does not mention SSH: %s", tool.Name, tool.Description)
		}
		if tool.Name == "list_hosts" {
			for _, phrase := range []string{"servers", "public aliases", "without testing connectivity"} {
				if !strings.Contains(tool.Description, phrase) {
					t.Errorf("list_hosts description missing %q: %s", phrase, tool.Description)
				}
			}
		}
	}
}
