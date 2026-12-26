package notes

import (
	"strings"
	"testing"
)

func TestWriteScript(t *testing.T) {
	g := &fakeGenerator{answer: "```\n# Docker\n\n\n\nBir **image**, [link](https://a.b) `container` için şablondur.\n- 5-6 dakika\n```\n"}
	got, _, err := WriteScript(t.Context(), g, video, "tr", "# T\n## Özet\nx")
	if want := "Docker\n\nBir image, link container için şablondur.\n5-6 dakika"; err != nil || got != want {
		t.Errorf("got %q, %v", got, err)
	}
	for _, part := range []string{"## Özet\nx", "script in Turkish. Keep technical terms"} {
		if !strings.Contains(g.req.Prompt, part) {
			t.Errorf("prompt does not contain %q:\n%s", part, g.req.Prompt)
		}
	}
	g.answer = "```\n```"
	if _, _, err := WriteScript(t.Context(), g, video, "tr", "# T\n## Özet\nx"); err == nil {
		t.Error("expected an error for an empty script")
	}
}
