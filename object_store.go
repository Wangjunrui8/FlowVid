package main

import (
	"errors"
	"os"
	"path/filepath"
)

type ObjectStore struct {
	baseDir string
}

func NewObjectStore(baseDir string) (*ObjectStore, error) {
	if baseDir == "" {
		return nil, errors.New("baseDir is required")
	}
	if err := os.MkdirAll(baseDir, 0o755); err != nil {
		return nil, err
	}
	return &ObjectStore{baseDir: baseDir}, nil
}

func (s *ObjectStore) Save(projectID, assetID, ext string, content []byte) (string, string, error) {
	if projectID == "" || assetID == "" {
		return "", "", errors.New("projectID and assetID are required")
	}
	if ext != "" && ext[0] != '.' {
		ext = "." + ext
	}
	dir := filepath.Join(s.baseDir, projectID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", "", err
	}
	relativePath := filepath.Join(projectID, assetID+ext)
	fullPath := filepath.Join(s.baseDir, relativePath)
	if err := os.WriteFile(fullPath, content, 0o644); err != nil {
		return "", "", err
	}
	url := "/assets/" + assetID + "/file"
	return relativePath, url, nil
}

func (s *ObjectStore) Open(relativePath string) (*os.File, error) {
	if relativePath == "" {
		return nil, errors.New("storage path is empty")
	}
	fullPath := filepath.Join(s.baseDir, relativePath)
	return os.Open(fullPath)
}
