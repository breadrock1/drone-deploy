package main

import (
	"log/slog"
	"os"

	"drone-deploy/cmd/config"

	"github.com/joho/godotenv"
	"github.com/spf13/cobra"
)

var serviceConfig *config.Config

// launchServer launches the Drone CI deploy plugin.
var launchServer = &cobra.Command{
	Use:   "drone-deploy",
	Short: "Simple Drone CI plugin to deploy new docker image release to compose project",
	Long:  `This Drone CI plugin provides abilities to deploy and rollback new docker image release to compose project`,
	Run: func(cmd *cobra.Command, _ []string) {
		var parseErr error

		dotEnvEnabled, err := cmd.Flags().GetBool("dotenv")
		if err == nil && dotEnvEnabled {
			err = godotenv.Load(".env")
			if err != nil {
				slog.Warn("failed to load .env file")
			}
		}

		serviceConfig, parseErr = config.InitConfig()
		if parseErr != nil {
			slog.Error("application launching failed", slog.String("err", parseErr.Error()))
			os.Exit(1)
		}

		// CLI flag takes priority over the deploy.instance_id from config/env.
		if instanceID, err := cmd.Flags().GetString("instance-id"); err == nil && instanceID != "" {
			serviceConfig.Deploy.InstanceID = instanceID
		}
	},
}

// Execute adds all child commands to the root command and sets flags appropriately.
// This is called by main.main(). It only needs to happen once to the launchServer.
func Execute() *config.Config {
	err := launchServer.Execute()
	if err != nil {
		os.Exit(1)
	}
	return serviceConfig
}

func init() {
	flags := launchServer.Flags()
	flags.BoolP("dotenv", "d", false, "load environment vars using dotenv")
	flags.StringP("instance-id", "i", "", "docker instance id to use for the deploy (overrides deploy.instance_id from config/env)")
}
