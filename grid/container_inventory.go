package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/aerokube/selenoid/service"
	"github.com/aerokube/selenoid/session"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/filters"
)

type gridContainer struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Image     string    `json:"image"`
	Kind      string    `json:"kind"`
	State     string    `json:"state"`
	Created   time.Time `json:"created"`
	SessionID string    `json:"sessionId,omitempty"`
}

func containerInventory(w http.ResponseWriter, r *http.Request) {
	if gridInstance == "" || cli == nil {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	items, err := cli.ContainerList(ctx, container.ListOptions{
		All:     true,
		Filters: filters.NewArgs(filters.Arg("label", service.GridInstanceLabel+"="+gridInstance)),
	})
	if err != nil {
		log.Printf("[-] [CONTAINER_INVENTORY] [%v]", err)
		http.Error(w, "Container inventory unavailable", http.StatusServiceUnavailable)
		return
	}

	tracked := map[string]string{}
	sessions.Each(func(id string, active *session.Session) {
		if active.Container != nil {
			tracked[active.Container.ID] = id
			if active.Container.RecorderID != "" {
				tracked[active.Container.RecorderID] = id
			}
		}
	})
	report := make([]gridContainer, 0, len(items))
	for _, item := range items {
		kind := item.Labels[service.GridContainerKindLabel]
		if item.Labels[service.GridInstanceLabel] != gridInstance || (kind != "browser" && kind != "recorder") {
			continue
		}
		var name string
		if len(item.Names) > 0 {
			name = strings.TrimPrefix(item.Names[0], "/")
		}
		report = append(report, gridContainer{
			ID: item.ID, Name: name, Image: item.Image, Kind: kind, State: item.State,
			Created: time.Unix(item.Created, 0).UTC(), SessionID: tracked[item.ID],
		})
	}
	sort.Slice(report, func(i, j int) bool {
		if report[i].Created.Equal(report[j].Created) {
			return report[i].ID < report[j].ID
		}
		return report[i].Created.After(report[j].Created)
	})
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(report)
}
