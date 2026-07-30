package handler

import (
	"errors"
	"fmt"
	"gin_study/internal/utils"
	"path/filepath"
	"strings"
)

func (h *Handler) imagePath(name string) (string, error) {
	cleanName := filepath.Clean(strings.TrimLeft(name, `/\`))
	if cleanName == "." || cleanName == "" || filepath.IsAbs(cleanName) {
		return "", errors.New("invalid image name")
	}
	root, err := filepath.Abs(h.imageUploadDir)
	if err != nil {
		return "", err
	}
	target, err := filepath.Abs(filepath.Join(root, cleanName))
	if err != nil {
		return "", err
	}
	relative, err := filepath.Rel(root, target)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", errors.New("invalid image name")
	}
	return target, nil
}

func createImageName(originalName string) (string, error) {
	id, err := utils.RandomUUID()
	if err != nil {
		return "", err
	}
	hash := javaStringHash(id)
	d1 := hash & 0xF
	d2 := (hash >> 4) & 0xF
	extension := filepath.Ext(originalName)
	return fmt.Sprintf("/blogs/%d/%d/%s%s", d1, d2, id, extension), nil
}
