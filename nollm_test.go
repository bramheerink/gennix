package main

import (
	"os"
	"strings"
	"testing"
)

// TestNoAIInGennix: gennix itself never calls an AI service. Labelling the
// software catalogue is a maintainer step (tools/catalog, its own module, run
// with the maintainer's key); users only download the resulting data. This
// fails if the gennix module ever depends on an AI SDK.
func TestNoAIInGennix(t *testing.T) {
	b, err := os.ReadFile("go.mod")
	if err != nil {
		t.Fatal(err)
	}
	for _, sdk := range []string{"anthropic-sdk-go", "openai", "generative-ai-go", "ollama"} {
		if strings.Contains(string(b), sdk) {
			t.Errorf("go.mod depends on %s: gennix must not call AI services (labelling belongs in tools/catalog)", sdk)
		}
	}
}
