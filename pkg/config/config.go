package config

import (
	"fmt"
	"os"
	"reflect"
	"strings"

	"github.com/spf13/viper"
)

// Every field of a config struct is required: loading fails when one is left at
// its zero value, so a missing variable stops the service at startup instead of
// running with an empty address or key. A field that may legitimately be empty
// is tagged `config:"optional"`.

// LoadConfig reads app.env from path; environment variables override it.
func LoadConfig(path string, cfg interface{}) error {
	viper.AddConfigPath(path)
	viper.SetConfigName("app")
	viper.SetConfigType("env")
	viper.AutomaticEnv()

	if err := viper.ReadInConfig(); err != nil {
		return err
	}
	if err := viper.Unmarshal(cfg); err != nil {
		return err
	}
	return checkRequired(cfg)
}

func IsContainer() bool {
	switch os.Getenv("ENVIRONMENT") {
	case "docker", "k8s":
		return true
	}
	return false
}

func LoadEnv(cfg interface{}) error {
	v := viper.New()
	for _, key := range configKeys(cfg) {
		v.Set(key, os.Getenv(key))
	}
	if err := v.Unmarshal(cfg); err != nil {
		return err
	}
	return checkRequired(cfg)
}

func checkRequired(cfg interface{}) error {
	val := reflect.ValueOf(cfg)
	if val.Kind() == reflect.Pointer {
		val = val.Elem()
	}
	if val.Kind() != reflect.Struct {
		return nil
	}

	var missing []string
	t := val.Type()
	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)
		if field.Tag.Get("config") == "optional" || !val.Field(i).IsZero() {
			continue
		}
		key := field.Tag.Get("mapstructure")
		if key == "" {
			key = field.Name
		}
		missing = append(missing, key)
	}
	if len(missing) > 0 {
		return fmt.Errorf("missing required config: %s", strings.Join(missing, ", "))
	}
	return nil
}

func configKeys(cfg interface{}) []string {
	val := reflect.ValueOf(cfg)
	if val.Kind() == reflect.Pointer {
		val = val.Elem()
	}
	if val.Kind() != reflect.Struct {
		return nil
	}

	t := val.Type()
	keys := make([]string, 0, t.NumField())
	for i := 0; i < t.NumField(); i++ {
		tag := t.Field(i).Tag.Get("mapstructure")
		if tag == "" {
			tag = t.Field(i).Name
		}
		keys = append(keys, tag)
	}
	return keys
}

func Load(path string, cfg interface{}) error {
	if IsContainer() {
		return LoadEnv(cfg)
	}
	return LoadConfig(path, cfg)
}
