package config

import sdkconfig "github.com/koliader/tellmi-sdk/config"

type Config struct {
	DBSource            string `mapstructure:"DB_SOURCE"`
	UsersServiceAddress string `mapstructure:"USERS_SERVICE_ADDRESS"`
	PostsServiceAddress string `mapstructure:"POSTS_SERVICE_ADDRESS"`
	TokenKey            string `mapstructure:"TOKEN_KEY"`
	Environment         string `mapstructure:"ENVIRONMENT"`
}

func LoadConfig(path string) (config Config, err error) {
	err = sdkconfig.LoadConfig(path, &config)
	return
}
