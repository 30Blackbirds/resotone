package app

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// The reference deployment mounts a named volume on RESONANS_STORAGE_DIR. A
// fresh named volume takes its owner from the image's directory at that path,
// and has root as its owner when the image has none, which the server (running
// as nonroot, uid 65532) cannot write to. So the image must ship that exact
// directory, owned by 65532.
func TestTheImageShipsTheAssetDirectoryComposeMounts(t *testing.T) {
	compose, err := os.ReadFile("../../compose.yml")
	if err != nil {
		t.Fatal(err)
	}
	docker, err := os.ReadFile("../../Dockerfile")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^\s*RESONANS_STORAGE_DIR:\s*(\S+)\s*$`).FindSubmatch(compose)
	if m == nil {
		t.Fatal("compose.yml sets no RESONANS_STORAGE_DIR")
	}
	dir := string(m[1])
	if !strings.Contains(string(compose), "- assets_data:"+dir+"\n") {
		t.Errorf("compose.yml mounts no assets_data volume on %s", dir)
	}
	want := "COPY --from=build --chown=65532:65532 /out/assets " + dir + "\n"
	if !strings.Contains(string(docker), want) {
		t.Errorf("the Dockerfile does not create %s owned by nonroot; want the line\n%s", dir, want)
	}
	if !strings.Contains(string(docker), "RUN mkdir -p /out/assets\n") {
		t.Error("the Dockerfile's build stage does not make /out/assets")
	}
	if !strings.Contains(string(docker), "USER nonroot:nonroot\n") {
		t.Error("the Dockerfile no longer runs as nonroot; the owner 65532 above assumes it does")
	}
}
