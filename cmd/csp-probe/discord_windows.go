package main

import (
	"fmt"

	"github.com/Xeliia/csp-discord-presence/internal/discord"
)

func testDiscordPresence(appID string) (func(), error) {
	pipe, err := discord.OpenPipe()
	if err != nil {
		return nil, err
	}
	if appID == "" {
		defer pipe.Close()
		fmt.Printf("[Discord] opened %s (activity test skipped)\n", pipe.Name())
		return nil, nil
	}
	client, err := discord.Publish(pipe, appID, discord.Activity{Details: "Phase 0 Probe", State: "Testing Discord IPC"})
	if err != nil {
		return nil, err
	}
	fmt.Printf("[Discord] READY on %s | SET_ACTIVITY acknowledged\n", pipe.Name())
	return func() {
		if err := client.Close(); err != nil {
			fmt.Printf("[Discord] clear failed: %v\n", err)
			return
		}
		fmt.Println("[Discord] clear acknowledged")
	}, nil
}
