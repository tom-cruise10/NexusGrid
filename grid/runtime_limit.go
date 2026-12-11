package main

import (
	"encoding/json"
	"errors"
	"log"
	"os"
	"time"
)

func readLimit(path string) (int, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	var settings struct {
		Limit *int `json:"limit"`
	}
	if err := json.Unmarshal(data, &settings); err != nil {
		return 0, err
	}
	if settings.Limit == nil || *settings.Limit < 0 {
		return 0, errors.New("limit must be a nonnegative integer")
	}
	return *settings.Limit, nil
}

func applyLimit(path string) {
	requested, err := readLimit(path)
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	if err != nil {
		log.Printf("[-] [LIMIT_RELOAD] [%v]", err)
		return
	}
	queue.SetLimit(requested)
	log.Printf("[-] [LIMIT_RELOAD] [Limit set to %d]", requested)
}

func watchLimit(path string) {
	var previous os.FileInfo
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for range ticker.C {
		current, err := os.Stat(path)
		if err != nil {
			previous = nil
			continue
		}
		if previous != nil && os.SameFile(previous, current) &&
			previous.ModTime().Equal(current.ModTime()) && previous.Size() == current.Size() {
			continue
		}
		previous = current
		applyLimit(path)
	}
}
