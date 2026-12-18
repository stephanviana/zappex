package mcp

import (
	"context"
	"net/url"

	"flow-batch-automator/desktop/internal/flowexec"
)

func connectedNativeWorker(ctx context.Context, api *AgentClient, runtime *flowexec.Runtime) (flowexec.WorkerStatus, error) {
	local := runtime.WorkerStatus()
	if local.Running {
		return local, nil
	}
	clientID, err := runtime.PairedClientID()
	if err != nil {
		return local, err
	}
	if clientID == "" {
		return local, nil
	}
	var snapshot struct {
		Executors []struct {
			Connected bool `json:"connected"`
		} `json:"executors"`
	}
	if err = api.GetJSON(ctx, "/manage/executor?clientId="+url.QueryEscape(clientID), &snapshot); err != nil {
		return local, err
	}
	for _, executor := range snapshot.Executors {
		if executor.Connected {
			return flowexec.WorkerStatus{ClientID: clientID, Running: true}, nil
		}
	}
	local.ClientID = clientID
	return local, nil
}
