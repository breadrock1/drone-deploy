package main

import (
	"log/slog"
	"os"

	"drone-deploy/cmd/config"

	"github.com/joho/godotenv"
	"github.com/spf13/cobra"
)

var serviceConfig *config.Config

// launchServer launches the deploy-server HTTP API.
var launchServer = &cobra.Command{
	Use:   "deploy-server",
	Short: "Launch deploy-server HTTP API.",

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
	},
}

func Execute() *config.Config {
	err := launchServer.Execute()
	if err != nil {
		os.Exit(1)
	}

	return serviceConfig
}

func init() {
	flags := launchServer.Flags()
	flags.BoolP("dotenv", "d", false, "load environment from .env file")
}
