package control

import (
	"os"

	"github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/yukimochi/Activity-Relay/models"
	"github.com/yukimochi/machinery-v1/v1"
)

var (
	GlobalConfig *models.RelayConfig

	InitProxy  = initializeProxy
	InitProxyE = initializeProxyE

	// RelayActor : Relay's Actor
	RelayActor models.Actor

	MachineryServer *machinery.Server
	RelayState      *models.RelayState
)

func BuildCommand(command *cobra.Command) {
	command.AddCommand(configCmdInit())
	command.AddCommand(domainCmdInit())
	command.AddCommand(followCmdInit())
}

func initializeProxy(function func(cmd *cobra.Command, args []string), cmd *cobra.Command, args []string) {
	initConfig(cmd)
	function(cmd, args)
}

func initializeProxyE(function func(cmd *cobra.Command, args []string) error, cmd *cobra.Command, args []string) error {
	initConfig(cmd)
	return function(cmd, args)
}

func initConfig(cmd *cobra.Command) error {
	var err error

	configPath := cmd.Flag("config").Value.String()
	file, err := os.Open(configPath)
	defer file.Close()

	if err == nil {
		viper.SetConfigType("yaml")
		viper.ReadConfig(file)
	} else {
		logrus.Warn("Config file not found. Using environment variables.")

		viper.BindEnv("ACTOR_PEM")
		viper.BindEnv("REDIS_URL")
		viper.BindEnv("RELAY_BIND")
		viper.BindEnv("RELAY_DOMAIN")
		viper.BindEnv("RELAY_SERVICENAME")
		viper.BindEnv("JOB_CONCURRENCY")
		viper.BindEnv("RELAY_SUMMARY")
		viper.BindEnv("RELAY_ICON")
		viper.BindEnv("RELAY_IMAGE")
		viper.BindEnv("ADMIN_PASSWORD")
		viper.BindEnv("ADMIN_PATH")
		viper.BindEnv("ADMIN_ALLOWED_CIDRS")
		viper.BindEnv("ADMIN_TRUST_PROXY")
		viper.BindEnv("ADMIN_MAX_ATTEMPTS")
		viper.BindEnv("ADMIN_BAN_DURATION")
		viper.BindEnv("MANUALLY_ACCEPT")
		viper.BindEnv("UNREACHABLE_THRESHOLD")
		viper.BindEnv("HEALTH_CHECK_INTERVAL")
	}

	GlobalConfig, err = models.NewRelayConfig()
	if err != nil {
		logrus.Fatal(err)
	}

	initialize()

	return nil
}

func initialize() error {
	var err error

	redisClient := GlobalConfig.RedisClient()
	RelayState = models.NewState(redisClient, true)
	RelayState.ListenNotify(nil)

	MachineryServer, err = models.NewMachineryServer(GlobalConfig)
	if err != nil {
		return err
	}

	RelayActor = models.NewActivityPubActorFromRelayConfig(GlobalConfig)

	return nil
}
