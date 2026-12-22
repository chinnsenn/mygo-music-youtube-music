package browsersession

import (
	"encoding/xml"
	"errors"
	"io"
	"path/filepath"
	"strings"
)

const arcPackageFamily = "TheBrowserCompany.Arc_ttt1ap7aakyb4"

func arcManifestExecutable(root string, input io.Reader) (string, error) {
	unreadable := errors.New("Arc installation metadata is unreadable")
	const max = 1 << 20
	raw, err := io.ReadAll(io.LimitReader(input, max+1))
	if err != nil || len(raw) > max || !filepath.IsAbs(root) {
		return "", unreadable
	}
	var manifest struct {
		XMLName      xml.Name `xml:"Package"`
		Applications []struct {
			Executable string `xml:"Executable,attr"`
		} `xml:"Applications>Application"`
	}
	if xml.Unmarshal(raw, &manifest) != nil {
		return "", unreadable
	}
	var selected string
	for _, application := range manifest.Applications {
		exe := strings.ReplaceAll(application.Executable, "\\", "/")
		if exe == "" {
			continue
		}
		if len(exe) > 256 || strings.ContainsAny(exe, `<>:"|?*`) || strings.HasPrefix(exe, "/") || !strings.HasSuffix(strings.ToLower(exe), ".exe") {
			return "", unreadable
		}
		path := filepath.Join(root, filepath.FromSlash(exe))
		if !within(root, path) || !regularFile(path) {
			return "", unreadable
		}
		if selected != "" && selected != path {
			return "", unreadable
		}
		selected = path
	}
	if selected == "" {
		return "", unreadable
	}
	return selected, nil
}
