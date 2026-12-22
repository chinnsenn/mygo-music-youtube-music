package browsersession

import (
	"os"
	"path/filepath"
)

// profileAvatarPath 只接受 Chrome 明确缓存的固定 GAIA PNG；不探测其他文件或读取图像。
func profileAvatarPath(root, profileDir, filename string) string {
	const gaiaPictureFileName = "Google Profile Picture.png"
	if filename != gaiaPictureFileName {
		return ""
	}
	path := filepath.Join(profileDir, filename)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || !within(root, path) || !within(profileDir, path) {
		return ""
	}
	return path
}
