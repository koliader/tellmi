package config

import (
	sdkconfig "github.com/koliader/tellmi-sdk/config"
)

type Config struct {
	DBSource      string `mapstructure:"DB_SOURCE"`
	ServerAddress string `mapstructure:"SERVER_ADDRESS"`
	TokenKey      string `mapstructure:"TOKEN_KEY"`
	Environment   string `mapstructure:"ENVIRONMENT"`
	RbmUrl        string `mapstructure:"RBM_URL"`
	HealthAddress string `mapstructure:"HEALTH_ADDRESS" config:"optional"`
	RedisUrl      string `mapstructure:"REDIS_URL"`
	RedisDBNumber int    `mapstructure:"REDIS_DB_NUMBER" config:"optional"`
}

func LoadConfig(path string) (Config, error) {
	var cfg Config
	err := sdkconfig.Load(path, &cfg)
	return cfg, err
}
