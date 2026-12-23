package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"debug/buildinfo"
	"debug/elf"
	"debug/macho"
	"debug/pe"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const toolchain = "go1.27.4"
const mygoVersion = "v0.9.0"

func main() {
	root := flag.String("root", "", "完整插件暂存目录")
	output := flag.String("output", "", "输出 zip；为空时只验证目录")
	unpack := flag.String("unpack", "", "归档复核的独立解包目录")
	platform := flag.String("platform", "", "GOOS/GOARCH")
	module := flag.String("module", "", "helper 独立 Go module")
	probeCode := flag.String("probe-code", "", "仅验证 stdin 中的 bad-request error 结果")
	flag.Parse()
	var err error
	if *probeCode != "" {
		err = validateProbe(os.Stdin, *probeCode)
	} else {
		err = run(*root, *output, *unpack, *platform, *module)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "package rejected:", err)
		os.Exit(1)
	}
}

func executable(platform string) (string, error) {
	switch platform {
	case "darwin/arm64", "darwin/amd64":
		return "bin/browser-session.app/Contents/MacOS/browser-session", nil
	case "linux/arm64", "linux/amd64":
		return "bin/browser-session", nil
	case "windows/arm64", "windows/amd64":
		return "bin/browser-session.exe", nil
	}
	return "", fmt.Errorf("unsupported platform %q", platform)
}

func validateBinary(path, platform, module string) error {
	info, err := buildinfo.ReadFile(path)
	if err != nil {
		return fmt.Errorf("not a Go production helper: %w", err)
	}
	if info.Path != module+"/cmd/browser-session" || info.GoVersion != toolchain {
		return fmt.Errorf("helper provenance mismatch: package=%q toolchain=%q", info.Path, info.GoVersion)
	}
	foundMygo := false
	for _, dep := range info.Deps {
		if dep.Path == "github.com/egoist/mygo" {
			foundMygo = dep.Version == mygoVersion && dep.Replace == nil
		}
	}
	if !foundMygo {
		return errors.New("helper must contain un-replaced MyGo v0.9.0")
	}
	settings := make(map[string]string, len(info.Settings))
	for _, setting := range info.Settings {
		settings[setting.Key] = setting.Value
	}
	goos, goarch, _ := strings.Cut(platform, "/")
	if settings["GOOS"] != goos || settings["GOARCH"] != goarch || settings["CGO_ENABLED"] != "0" {
		return errors.New("helper GOOS/GOARCH/CGO provenance does not match requested platform")
	}
	switch goos {
	case "darwin":
		f, err := macho.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		want := macho.CpuArm64
		if goarch == "amd64" {
			want = macho.CpuAmd64
		}
		if f.Cpu != want || f.Type != macho.TypeExec {
			return errors.New("Mach-O architecture/type mismatch")
		}
	case "linux":
		f, err := elf.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		want := elf.EM_AARCH64
		if goarch == "amd64" {
			want = elf.EM_X86_64
		}
		if f.Machine != want || f.Class != elf.ELFCLASS64 || (f.Type != elf.ET_EXEC && f.Type != elf.ET_DYN) {
			return errors.New("ELF architecture/type mismatch")
		}
	case "windows":
		f, err := pe.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		want := uint16(pe.IMAGE_FILE_MACHINE_ARM64)
		if goarch == "amd64" {
			want = pe.IMAGE_FILE_MACHINE_AMD64
		}
		if f.Machine != want || f.Characteristics&pe.IMAGE_FILE_EXECUTABLE_IMAGE == 0 {
			return errors.New("PE architecture/type mismatch")
		}
	}
	return nil
}

func inventory(root, platform, module string) ([]string, error) {
	exe, err := executable(platform)
	if err != nil {
		return nil, err
	}
	var manifest struct {
		ID string `json:"id"`
		Main string `json:"main"`
	}
	data, err := os.ReadFile(filepath.Join(root, "plugin.json"))
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, err
	}
	if manifest.ID != "ytm-go" || manifest.Main != "index.js" {
		return nil, errors.New("unexpected plugin ID/main")
	}
	for _, name := range []string{"index.js", "locales/zh-CN.json", "licenses/mygo.txt", "licenses/sweetcookie.txt", exe} {
		info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil {
			return nil, fmt.Errorf("missing required payload %s: %w", name, err)
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("required payload is not a regular file: %s", name)
		}
		if name == exe && !strings.HasPrefix(platform, "windows/") && info.Mode().Perm()&0o111 == 0 {
			return nil, errors.New("helper executable bit missing")
		}
	}
	if err := validateBinary(filepath.Join(root, filepath.FromSlash(exe)), platform, module); err != nil {
		return nil, err
	}
	if strings.HasPrefix(platform, "darwin/") {
		if _, err := os.Stat(filepath.Join(root, "bin/browser-session.app/Contents/Info.plist")); err != nil {
			return nil, errors.New("macOS package is missing complete app bundle metadata")
		}
	}
	var files []string
	err = filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("symlink forbidden in plugin package: %s", path)
		}
		if entry.IsDir() {
			if path != root {
				files = append(files, path)
			}
			return nil
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("non-regular package payload: %s", path)
		}
		files = append(files, path)
		return nil
	})
	return files, err
}

func run(root, output, unpack, platform, module string) error {
	if root == "" || module == "" {
		return errors.New("-root and -module are required")
	}
	files, err := inventory(root, platform, module)
	if err != nil {
		return err
	}
	if output == "" {
		fmt.Printf("validated production payload: %s (%d files)\n", platform, len(files))
		return nil
	}
	if unpack == "" {
		return errors.New("-unpack is required when writing an archive")
	}
	if _, err := os.Lstat(unpack); !os.IsNotExist(err) {
		return errors.New("unpack destination must not already exist")
	}
	if err := os.MkdirAll(filepath.Dir(output), 0o755); err != nil {
		return err
	}
	archive, err := os.CreateTemp(filepath.Dir(output), ".plugin-*.zip.part")
	if err != nil {
		return err
	}
	defer os.Remove(archive.Name())
	writer := zip.NewWriter(archive)
	for _, path := range files {
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		header, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		header.Name = filepath.ToSlash(rel)
		header.Method = zip.Deflate
		if info.IsDir() {
			header.Name += "/"
			header.Method = zip.Store
		}
		if strings.HasSuffix(strings.ToLower(header.Name), ".exe") {
			header.SetMode(0o755)
		}
		out, err := writer.CreateHeader(header)
		if err != nil {
			return err
		}
		if info.IsDir() {
			continue
		}
		if err := copyFileTo(path, out); err != nil {
			return err
		}
	}
	if err := writer.Close(); err != nil {
		return err
	}
	if err := archive.Close(); err != nil {
		return err
	}
	if err := verifyArchive(archive.Name(), root, unpack, len(files)); err != nil {
		return err
	}
	if _, err := inventory(unpack, platform, module); err != nil {
		return fmt.Errorf("unpacked archive rejected: %w", err)
	}
	if err := os.Rename(archive.Name(), output); err != nil {
		return err
	}
	fmt.Printf("archive content/provenance/modes verified: %s\n", output)
	return nil
}

func copyFileTo(path string, out io.Writer) error {
	in, err := os.Open(path)
	if err != nil {
		return err
	}
	defer in.Close()
	_, err = io.Copy(out, in)
	return err
}

func verifyArchive(archive, source, unpack string, count int) error {
	reader, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer reader.Close()
	if len(reader.File) != count {
		return errors.New("archive inventory mismatch")
	}
	seen := make(map[string]bool, count)
	for _, file := range reader.File {
		name := filepath.Clean(filepath.FromSlash(file.Name))
		if !filepath.IsLocal(name) || seen[name] || (!file.Mode().IsRegular() && !file.Mode().IsDir()) {
			return fmt.Errorf("invalid archive entry: %s", file.Name)
		}
		seen[name] = true
		original := filepath.Join(source, name)
		originalInfo, err := os.Stat(original)
		if err != nil {
			return err
		}
		if originalInfo.Mode().Perm()&0o111 != 0 && file.Mode().Perm()&0o111 == 0 {
			return fmt.Errorf("archive lost executable mode: %s", name)
		}
		target := filepath.Join(unpack, name)
		if file.Mode().IsDir() {
			if !originalInfo.IsDir() {
				return fmt.Errorf("archive directory type mismatch: %s", name)
			}
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		in, err := file.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, file.Mode().Perm())
		if err != nil {
			in.Close()
			return err
		}
		hash := sha256.New()
		_, copyErr := io.Copy(io.MultiWriter(out, hash), in)
		closeInErr, closeOutErr := in.Close(), out.Close()
		if err := errors.Join(copyErr, closeInErr, closeOutErr); err != nil {
			return err
		}
		originalHash := sha256.New()
		if err := copyFileTo(original, originalHash); err != nil {
			return err
		}
		if !bytes.Equal(hash.Sum(nil), originalHash.Sum(nil)) {
			return fmt.Errorf("archive byte mismatch: %s", name)
		}
	}
	return nil
}

func validateProbe(input io.Reader, code string) error {
	if code != "invalidRequest" && code != "unsupportedProtocol" {
		return errors.New("unexpected bad-request probe code")
	}
	raw, err := io.ReadAll(io.LimitReader(input, 65537))
	if err != nil {
		return err
	}
	if len(raw) > 65536 || !utf8.Valid(raw) || bytes.Count(raw, []byte{'\n'}) != 1 || !bytes.HasSuffix(raw, []byte{'\n'}) {
		return errors.New("probe stdout must be exactly one UTF-8 JSON line, at most 64KiB")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return errors.New("probe result must be an object")
	}
	values := make(map[string]any, 4)
	for decoder.More() {
		token, err := decoder.Token()
		key, ok := token.(string)
		if err != nil || !ok {
			return errors.New("invalid probe key")
		}
		if _, exists := values[key]; exists {
			return errors.New("duplicate probe key")
		}
		switch key {
		case "protocol", "status", "code", "message":
		default:
			return errors.New("unexpected probe result field")
		}
		value, err := decoder.Token()
		if err != nil {
			return err
		}
		values[key] = value
	}
	if _, err := decoder.Token(); err != nil {
		return err
	}
	if _, err := decoder.Token(); err != io.EOF {
		return errors.New("extra output after probe result")
	}
	message, ok := values["message"].(string)
	if len(values) != 4 || values["protocol"] != json.Number("2") || values["status"] != "error" || values["code"] != code || !ok || message == "" || len(message) > 512 {
		return errors.New("bad-request probe result contract mismatch")
	}
	fmt.Println("bad-request result validated:", code)
	return nil
}
