// SPEC: _spec/internal/sbx/isolated-browser-profiles.puml
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/gorilla/websocket"
)

func openTab(ctx context.Context, endpoint, page string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"/json/version", nil)
	if err != nil {
		return err
	}
	client := http.Client{Transport: &http.Transport{}}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("CDP discovery returned HTTP %d", res.StatusCode)
	}
	var discovery struct {
		Endpoint string `json:"webSocketDebuggerUrl"`
	}
	if err := json.NewDecoder(res.Body).Decode(&discovery); err != nil {
		return err
	}
	conn, _, err := (&websocket.Dialer{}).DialContext(ctx, discovery.Endpoint, nil)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	defer context.AfterFunc(ctx, func() { _ = conn.Close() })()
	if err := conn.WriteJSON(map[string]any{
		"id": 1, "method": "Target.createTarget", "params": map[string]string{"url": page},
	}); err != nil {
		return err
	}
	for {
		var reply struct {
			ID     int
			Error  *struct{ Message string }
			Result struct{ TargetID string }
		}
		if err := conn.ReadJSON(&reply); err != nil {
			return err
		}
		if reply.ID != 1 {
			continue
		}
		if reply.Error != nil {
			return errors.New(reply.Error.Message)
		}
		if reply.Result.TargetID == "" {
			return errors.New("CDP returned no target ID")
		}
		return nil
	}
}

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: browserprobe CDP_URL PAGE_URL")
		os.Exit(2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := openTab(ctx, os.Args[1], os.Args[2]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
